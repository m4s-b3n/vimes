# Configuration contract

Status: **draft design examples, not executable configuration**. There is no
Vimes parser, schema, CLI, or policy-fact adapter yet.

## One reproducible model

Use versioned YAML validated by a shipped JSON Schema. Reject unknown fields,
duplicate keys, invalid durations/selectors, duplicate IDs, unsafe endpoints,
and invalid policy types. Schema/type/reference validation must happen before
network access or activation.

Load one explicit configuration bundle; avoid hidden precedence across UI, DB,
flags, and files. Environment variables provide secret references/bootstrap
paths, not an undocumented second policy store. Record the canonical bundle
digest on findings.

### Example deployment configuration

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

### Example custom policy

This is the original CEL-shaped draft, retained while
[ADR-0011](adr/0011-select-a-policy-engine-for-github-evidence.md) proposes
OPA/Rego. It is not a committed multi-engine schema. Resolve the engine decision
and update this contract before product implementation.

```yaml
apiVersion: vimes.dev/v1alpha1
kind: PolicySet
metadata:
  name: community-baseline
spec:
  policies:
    - id: default-branch-review
      description: Require active review protection for ordinary writes
      severity: high
      select: "!repository.archived"
      requires: [default_branch_protection]
      assert: "protection.enforced && protection.approvals >= 2"
      message: Default branch needs active protection with two approvals
```

The example assumes a **future normalized contract**, not raw GitHub JSON:
`protection.enforced` must be defined in terms of ref applicability, active
enforcement, and policy actor scope. Bypasses must be visible separately. This
predicate alone is not proof that administrators or Apps cannot bypass protection.
Typed inputs and their documented semantics must ship before this policy can run.

Policy selection is separate from evidence evaluation. Exclusions and exceptions
must be visible and versioned, with reason, owner, and expiry for waivers.
Do not silently remove excluded repositories from coverage totals.

## Evaluation results

| Status           | Meaning                                                      |
| ---------------- | ------------------------------------------------------------ |
| `pass`           | Selected, fresh sufficient evidence satisfies the check      |
| `fail`           | Selected, sufficient evidence contradicts the check          |
| `unknown`        | Evidence missing, stale, incomplete, forbidden, or ambiguous |
| `not_applicable` | Explicit selection/applicability rule excludes this check    |
| `error`          | Invalid check or evaluation/processing failure               |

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

Future CLI acceptance contract: validate offline, preview with evidence, explain
findings, export without secrets, and activate atomically. A failed reload keeps
the last known valid bundle **and** raises an explicit config-error condition.
There are no such commands to run yet.
