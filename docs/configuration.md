# Configuration contract

Status: the collector configuration and the policy baseline below are
**implemented** (`v1alpha1`). The larger target model further down is a design draft.

## Implemented: collector configuration `v1alpha1`

One YAML file, checked by [the JSON Schema](../schemas/configuration.v1alpha1.schema.json)
and by the same Go validation the collector uses. Unknown fields fail.
Secrets are file paths, never values. Full example:
[vimes.yaml](../examples/configuration/vimes.yaml).

```yaml
apiVersion: vimes.dev/v1alpha1
kind: Configuration
github:
  organization: my-org
  app:
    id: 123456 # numeric App ID, not a secret
    privateKeyFile: /var/run/secrets/vimes/github-app/key.pem
collection:
  requestBudget: 400 # hard cap on GitHub requests per scan
  timeout: 3m
  interval: 30m # vimes serve only; used by the Deployment scheduling loop
  readBranchMetadata: false # true only with Contents: read
  conditionalRequests: false # see note below
storage:
  databaseURLFile: /var/run/secrets/vimes/database/url
  retention: 720h
telemetry:
  otlp:
    endpoint: https://otel-collector.example:4318/v1/metrics
    headersFile: /var/run/secrets/vimes/otlp/headers # optional
```

Validate offline before deploying (no network, no secret files read):

```sh
$ go run ./cmd/vimes validate --config examples/configuration/vimes.yaml
{"valid":true,"digest":"sha256:…"}
```

An invalid bundle prints `{"valid":false,"error":"…"}` and exits 1.
`migrate` and `collect` take the same `--config` file. Every scan records the
bundle digest, shown on the Collection health dashboard.

When the request budget runs out, the scan is still published as `partial`.
Repositories it did not reach keep their previous evidence, marked
**carried forward** with its age. The next scan visits the stalest
repositories first.

`conditionalRequests` caches ETags and sends `If-None-Match`. GitHub ETags
vary by access token (`Vary: Authorization`). Each scheduled scan mints a new
installation token in CronJob mode, so cross-scan `304 Not Modified` answers
do not happen there. `vimes serve` reuses one GitHub client and its
short-lived installation token in memory across scans; set `conditionalRequests`
to `true` in that mode. Tokens are never persisted. Checked live 2026-12-15:
the same token got 304; a new token got 200 with a different ETag.
See [GitHub conditional requests](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api#use-conditional-requests).

### Long-running collector mode

The local chart defaults to a CronJob. Select `collectorMode: serve` to run a
single-replica Deployment with an internal schedule. The process collects
immediately on startup, then repeats using `collection.interval` (default
`30m`). It retains the GitHub App installation token only in process memory;
restarts mint a new token. `--listen` defaults to `:8080` and serves:

| Endpoint   | Meaning                                                            |
| ---------- | ------------------------------------------------------------------ |
| `/livez`   | Process is alive; does not depend on GitHub or PostgreSQL          |
| `/readyz`  | At least one successful scan has completed and PostgreSQL responds |
| `/healthz` | Last successful scan time and whether the last attempt failed      |

These are operational endpoints, not an authenticated user API. Keep the
Service private to the cluster; do not expose it through public ingress.
Readiness deliberately remains true after later failed attempts if an earlier
scan succeeded. The health payload exposes only timestamps and a failure bit;
details go to structured logs and stored collection state.

```sh
bash examples/k3d/up.sh --collector-mode serve \
  --org YOUR_ORG --app-id "$GITHUB_APP_ID" --key-file "$GITHUB_APP_KEY_PATH" \
  --kubeconfig .local/vimes-k3d/kubeconfig
```

In serve mode, the Deployment applies migrations and provisions the bundled
read-only Grafana role before starting collection. The chart keeps one replica
to avoid duplicate polling; leader election is not implemented.

The private `/metrics` endpoint exposes Prometheus-format OTel metrics.
Optionally configure OTLP/HTTP metric export with the `telemetry.otlp` fields
shown above. `endpoint` is the complete metrics URL; `headersFile` is an
optional mounted file with one `Header-Name=value` per line (empty lines and
lines beginning with `#` are ignored). Keep credentials in the referenced
file, not in the configuration bundle. OTLP export is best-effort at runtime;
export errors are reported by OTel diagnostics and do not stop collection.
Metrics use bounded dimensions and aggregate compliance and sampled job data;
PostgreSQL remains the source of evidence.

In the local Helm chart, set `telemetry.otlpEndpoint` and optionally
`telemetry.headersSecret`. The Secret must contain a `headers` key. The
`examples/k3d/up.sh` wrapper accepts `--otlp-endpoint URL` and
`--otlp-headers-file FILE`; the file is stored in the `otlp-headers` Kubernetes
Secret and mounted read-only only in serve mode. No OTLP exporter is configured
for CronJob mode.

## Implemented: policy baseline

Every scan evaluates the **Vimes baseline** (`vimes.dev/baseline/v1alpha1`) in
embedded OPA/Rego ([ADR-0011](adr/0011-select-a-policy-engine-for-github-evidence.md)).
No `policy` section means the defaults below.

```mermaid
flowchart LR
    G[GitHub evidence] --> F[Typed facts<br/>vimes.dev/facts/v1alpha1]
    F --> P[Baseline + custom Rego]
    C[policy: in the bundle] --> P
    P --> R[Findings per repo × control]
    R --> D[Dashboards / vimes findings]
```

| Control                        | Severity | Default | Checks                                    |
| ------------------------------ | -------- | ------- | ----------------------------------------- |
| `default-branch-protected`     | high     | on      | a ruleset rule or branch protection       |
| `pull-request-required`        | high     | on      | changes go through a pull request         |
| `approvals-required`           | medium   | on      | at least `minApprovals` (default 1, 0–10) |
| `status-checks-required`       | medium   | on      | required status checks                    |
| `force-push-blocked`           | high     | on      | force pushes blocked                      |
| `deletion-blocked`             | high     | on      | branch deletion blocked                   |
| `actions-allowed-restricted`   | medium   | on      | Actions not set to "allow all actions"    |
| `actions-sha-pinning-required` | medium   | on      | Actions must be pinned to a full SHA      |
| `code-owner-review-required`   | low      | off     | code owner review                         |
| `stale-reviews-dismissed`      | low      | off     | new pushes dismiss approvals              |
| `signed-commits-required`      | low      | off     | signed commits                            |
| `linear-history-required`      | low      | off     | linear history                            |

Facts combine active rulesets (`GET /repos/{owner}/{repo}/rules/branches/{branch}`)
with legacy branch protection: a setting is `true` if either source enforces
it, `false` only if both are readable and neither does, otherwise unknown.
Bypass actors and admin enforcement are not assessed yet.

Tune it in the bundle ([full example](../examples/configuration/vimes.yaml)):

```yaml
policy:
  controls:
    approvals-required:
      parameters: { minApprovals: 2 }
    signed-commits-required:
      enabled: true
      repositories: { visibility: [public] } # also include/exclude globs, includeArchived
  custom: # max 50; package vimes.main, result := {status, reason}
    - id: no-public-archives
      title: Archived repositories are private
      severity: low
      repositories: { includeArchived: true }
      rego: |
        package vimes.main
        result := {"status": "fail", "reason": "Archived repository is still public"} if {
          input.repository.archived
          input.repository.visibility == "public"
        } else := {"status": "pass", "reason": "ok"}
  exceptions: # max 1000
    - control: status-checks-required
      repository: legacy-app # short name
      reason: No CI yet; migration tracked in the platform backlog
      expires: 2027-03-31 # required; valid through this day (UTC)
      reference: https://github.com/my-org/platform/issues/42
```

Custom Rego gets `input.repository` (the facts) and `input.parameters`. It has
no network access (`http.send` is denied), a 1 s timeout, and size limits.
`vimes validate` compiles it offline.

An active exception turns `fail` or `unknown` into `excepted`; it never hides
the finding, and an expired one stops applying automatically. Archived
repositories are `not_applicable` unless the selector sets `includeArchived`.

Explain and preview:

```sh
# Latest published findings with the facts behind them (reads the database)
$ vimes findings --config vimes.yaml --repository my-repo > findings.json
# Preview a policy change against those facts; no GitHub or database access
$ vimes evaluate --config candidate.yaml --facts findings.json
```

Both print a `vimes.dev/findings/v1alpha1` JSON document. The Compliance
dashboard shows pass rate per control, a repository × control matrix, and
exceptions.

Observed 2026-12-15: for a readable but unprotected branch, the legacy
protection endpoint returns `404` with message `Branch not protected`. Vimes
treats that message as "no legacy protection" (complete evidence); any other
404 stays `not_found_or_hidden` (unknown). This message is not a documented
contract.

## Target model

The rest of this page describes where the contract is going. It is not
executable yet.

Use versioned YAML validated by a shipped JSON Schema. Reject unknown fields,
duplicate keys, invalid durations/selectors, duplicate IDs, unsafe endpoints,
and invalid policy types. Schema/type/reference validation must happen before
network access or activation.

Load one explicit configuration bundle; avoid hidden precedence across UI, DB,
flags, and files. Environment variables provide secret references/bootstrap
paths, not an undocumented second policy store. Record the canonical bundle
digest on findings.

### Example target deployment configuration

```yaml
apiVersion: vimes.dev/v1alpha1
kind: Configuration
metadata:
  name: community
spec:
  github:
    apiURL: https://api.github.com
    app:
      id: "12345"
      privateKeyFile: /run/secrets/github-app.pem
      installationIDs: ["67890"]
    collection:
      mode: polling
      inventoryInterval: 1h
      settingsInterval: 6h
      runnersInterval: 5m
  selection:
    organizations: [example-org]
    repositories:
      include: ["example-org/*"]
      exclude: ["example-org/sandbox-*"]
  policies:
    files: [./policies.yaml]
  storage:
    databaseURLFile: /run/secrets/database-url
  retention:
    observations: 30d
    findings: 90d
  logs:
    jobOutput:
      enabled: false
```

Names and IDs above are placeholders. Cadences and retention are hypotheses, not
capacity promises. Selection never expands App installation access. Credentials
and deployment identity must never be inferred from these example values.

### Policies

Implemented as the [policy baseline](#implemented-policy-baseline). The earlier
CEL-shaped draft was superseded by
[ADR-0011](adr/0011-select-a-policy-engine-for-github-evidence.md).

## Evaluation results

| Status           | Meaning                                                      |
| ---------------- | ------------------------------------------------------------ |
| `pass`           | Selected, fresh sufficient evidence satisfies the check      |
| `fail`           | Selected, sufficient evidence contradicts the check          |
| `unknown`        | Evidence missing, stale, incomplete, forbidden, or ambiguous |
| `not_applicable` | Explicit selection/applicability rule excludes this check    |
| `error`          | Invalid check or evaluation/processing failure               |
| `excepted`       | `fail` or `unknown` covered by an active, expiring exception |

Report exclusions and waived findings separately from successful checks.
Do not make unknown checks green or compute a score that hides missing coverage.
Store endpoint/provenance, observation time, policy version, and explanation.
Fail validation on invalid bundles; runtime errors must remain visible.

## Baseline and extensibility

Start with a small **Vimes baseline inspired by OpenSSF Scorecard**, not a
regulatory framework or a reproduction of all Scorecard checks:

- Default branch has active review and required-status-check protection.
- Force pushes and deletion are restricted for the configured actor scope.
- Bypass actors and administrator exceptions are explicitly assessed.
- Ruleset scope/enforcement is effective, not merely configured.
- Optional: Actions default token permissions and allowed-action policy.

Each check needs ID/version, source reference, applicability, required evidence,
failure/unknown fixtures, severity, and remediation link. Use the approved
embedded engine for custom policies; cap input size, policy size, evaluation
resources, and duration.
Never expose HTTP/file/shell functions to policy authors.

Infrastructure modes and external endpoint/secret validation are part of the
[deployment contract](deployment.md). Self-monitoring dashboards, alert rules,
and export routes follow this same configuration-as-code model.

## Explore, export, review, apply

```mermaid
flowchart LR
    E[Explore in dashboards or future editor] --> X[Export canonical config]
    X --> PR[Review and validation in Git]
    PR --> D[Deploy immutable bundle]
    D --> V[Show active config digest and drift]
```

Provision Grafana datasources, dashboards, and alerts from supported declarative
definitions. Dashboard filters are temporary query inputs, not saved policy.
Sandbox edits must export before promotion. Reject direct durable production UI
edits; any future authoring UI uses the same validation/export model.

Future CLI acceptance contract: validate offline (`vimes validate`), preview
with evidence (`vimes evaluate`), explain findings (`vimes findings`), export
without secrets, and activate atomically. A failed reload keeps the last known valid
bundle **and** raises an explicit config-error condition.
