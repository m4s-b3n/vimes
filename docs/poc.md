# Local feasibility report

Date: 2026-12-14. Synthetic data only. No GitHub organization, credential,
subscription, or cloud resource was used.

## Environment and reproducibility boundary

Docker was available; host Go was absent and GitHub CLI was unauthenticated.
Disposable containers avoided host installation and devcontainer/lockfile edits.
POC source and module lockfiles are session-local, not checked into this product.
This report records the method and outcomes; it is not a shipped benchmark suite.
The later [OPA/Kyverno comparison](policy-engines.md#synthetic-comparison)
records a separate six-fixture CLI experiment. The documentation counts below
describe the original foundation check, not the expanded ADR migration.

| Component        | Observed version / immutable image                                                 |
| ---------------- | ---------------------------------------------------------------------------------- |
| Go               | `go1.27.5 linux/amd64`                                                             |
| Go image         | `golang@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb`   |
| CEL              | `cel.dev/cel-go v0.32.0`, transitive versions resolved in session-local `go.sum`   |
| PostgreSQL       | `17.12`, Alpine, linux/amd64                                                       |
| PostgreSQL image | `postgres@sha256:69bacad2d537e24ac7f3e54cf875c3f0c2e8a985a40db3f63d27ab777748cd67` |

Resource caps: Go 2 CPUs/1 GiB; PostgreSQL 1 CPU/512 MiB with a 256 MiB data tmpfs
and no container network. These are execution limits, **not measured requirements**.
The database was intentionally ephemeral and is not a durability benchmark.
Both containers were removed after execution.

## Experiment 1: embedded policy evaluation

Method: compile CEL with a `protection` map input, require boolean output, limit
evaluation to 1,000 cost units, then evaluate
`protection.enforced && protection.approvals >= 2`.

| Fixture                                                | Observed outcome                                            |
| ------------------------------------------------------ | ----------------------------------------------------------- |
| Active normalized protection, two approvals            | `pass`                                                      |
| Not enforced / evaluate-only normalized evidence       | `fail`                                                      |
| One approval                                           | `fail`                                                      |
| Forbidden evidence                                     | Explicit error reason + `unknown`; expression not evaluated |
| Ambiguous not-found evidence                           | Explicit error reason + `unknown`; expression not evaluated |
| Missing required field                                 | Explicit CEL evaluation error                               |
| Malformed expression / integer or string output        | Rejected before evaluation                                  |
| `all` over 10,000 positive integers, 1,000 cost budget | Explicit `actual cost limit exceeded` error                 |

Four top-level Go tests passed, including six evidence subtests.
The initial legacy `github.com/google/cel-go@latest` resolution failed because
the tagged module declares `cel.dev/cel-go`. Upstream migration guidance confirmed
the canonical path; rerunning with it passed.

**Supports:** embedded CEL is feasible and failures/cost limits are observable.
**Does not prove:** raw GitHub-to-fact normalization, strict typed bindings,
selector semantics, full unknown propagation, safe production limits, or policy
correctness. The availability guard is prototype host logic, not a CEL feature.

## Experiment 2: PostgreSQL primitives

Method: run SQL with `ON_ERROR_STOP`, constraints, and assertion blocks:

- Unique `(installation_id, delivery_id)` accepts two installation-scoped events
  and ignores a repeated delivery in one installation.
- Composite `(installation_id, job_id, attempt)` preserves a terminal phase when
  an earlier phase arrives late, and retains a separate rerun attempt.
- Insert 100,000 synthetic observations: 10,000 repositories x 10 policies.
- Create an aggregate reporting view and a dedicated role with view-only read.
  Assert no base-table read/write privileges; query successfully as that role.

Observed: all assertions passed; view returned ten rows of 10,000 repositories.
Sample insertion took about 54 ms, aggregate query about 14 ms, and the synthetic
relation occupied 5,920 KiB. **Single local tmpfs sample, no indexes/history/WAL
durability/concurrent workload: not a performance or sizing claim.**

**Supports:** PostgreSQL supplies useful deduplication/state/view primitives
without an external queue or dashboard plugin.
**Does not prove:** transactional ingestion/acknowledgment, crash recovery,
concurrent worker leases, actual job event ordering, retention, tenant isolation,
or Grafana provisioning. No Grafana instance was run.

## Experiment 3: cost/cardinality arithmetic

Evaluated the model `repositories * 4 requests * 4 sweeps/hour` and
`repositories * 10 policies * 5 statuses` for 100/1,000/10,000 repositories.
Results are in [operations](operations.md#capacity-and-api-budget).

**Conclusion:** naive per-repo polling and metric dimensions need explicit
budgets. This is arithmetic, not measured exporter traffic or series count.

## Experiment 4: embedded Go OPA integration

Method: compile a small Rego module once with OPA 1.23.2, then evaluate
normalized synthetic JSON through the public
[`rego` Go API](https://pkg.go.dev/github.com/open-policy-agent/opa/v1/rego).
The implementation caps policy and input documents at 1 MiB and evaluation at
1 second. It removes `http.send` and `net.lookup_ip_addr` from compiler
capabilities, enables strict built-in errors, and validates the result
status/reason shape before returning it. Policy compilation is size-bounded;
the integration does not claim that a context deadline interrupts compilation.

Focused Go tests cover pass results, undefined and malformed outputs, both
disabled network built-ins, strict built-in errors, size limits, pre-canceled
compile contexts, and evaluation deadlines. `go test ./internal/policy` passed.
These limits are initial guardrails, not measured production settings.

**Supports:** the selected public Go API can compile and prepare policy once,
return explicit outcomes, and surface the tested failures.
**Does not prove:** a complete audit of OPA capabilities, adversarial-policy
containment, resource footprint, production limits, or suitability at any
repository scale. No live GitHub data was used.

## Experiment 5: normalized inventory history and dashboard queries

Method: run the optional storage integration test against a disposable local
PostgreSQL 17.12 container. The test applies both embedded migrations, persists
synthetic complete and incomplete inventory, executes all SQL queries from the
Grafana dashboard against the reporting views, and verifies that an expired
observation and its repository rows are removed transactionally.

Command:

```sh
VIMES_TEST_DATABASE_URL_FILE=/path/to/private-test-database-url \
  go test ./internal/storage -run '^TestPostgresInventoryPersistenceAndRetention$' -v
```

Result: passed. The two migrations applied; all dashboard SQL executed; the
partial observation remained marked incomplete; and retention removed only the
expired observation. The disposable container and test URL file were removed.
The dashboard JSON is syntax-checked, but it has not been loaded into a Grafana
instance, and provisioning/authentication behavior remains unverified.

## Live GitHub App prototype

Date: 2026-12-15. The read-only CLI used the authorized `infinite-automations`
App installation. Credentials were loaded from the ignored local environment;
no private-key or token values were printed or persisted by the command. The
installation token was explicitly restricted to read scopes. Only GET requests
were made to monitored GitHub resources.

Commands:

```sh
go test ./...
go vet ./...
go build ./...
set -a
. .local/app.env
set +a
go run ./cmd/vimes inventory --org infinite-automations
go run ./cmd/vimes snapshot --org infinite-automations
```

Local test, vet, and build commands passed. Inventory found 13 accessible
repositories: all public, four archived. The snapshot found one team, no
organization-level runners, and two runner groups; both groups' runner and
repository-access lists were available.

For all 13 repositories, repository runners, rulesets (including parents),
effective default-branch rules, repository Actions permissions, and recent
workflow runs were available. Legacy branch-protection evidence was available
for two repositories; 11 responses were `not_found_or_hidden` and were not
interpreted as unprotected. The collector obtained job metadata for 45 recent
workflow runs. It reads at most 20 workflow runs per repository and jobs for at
most five of those runs; seven repositories had additional workflow pages.
Therefore `collection_complete` was false, as intended. A partial CLI snapshot
was emitted as valid JSON and returned exit status 1. The output included
rate-limit metadata for 130 API responses.

The snapshot records endpoint status, completeness, errors, HTTP status, and
available rate-limit metadata. The `inventory` command now has an optional
PostgreSQL path for normalized repository facts only; the raw snapshot and its
runner, settings, and workflow evidence are not stored. The prototype does not
evaluate compliance, fetch job logs, compute DORA, or serve dashboards. These
live results validate only one Free-plan organization and one App installation;
they do not establish general API availability, scalability, production
readiness, or compliance.

## Next falsification tests

Test denied permissions, selected-repository installs, inherited and
evaluate-only rulesets, legacy protection, ephemeral runners, rate-limit
handling, and actual API budget. Do not use these results or synthetic samples
to claim 10,000-repository support.

## Original documentation validation

The original foundation check's session-local Go suite passed all five top-level
tests, including the two draft YAML examples parsed with `go.yaml.in/yaml/v3`;
`go vet ./...` passed.
YAML syntax validation does not validate an unimplemented product schema.

Local checks also passed for 17 Markdown files, 55 relative links/anchors,
balanced code fences, trailing whitespace, and 14 ignore-rule cases. Examples
and dependency lockfiles remain visible while local credentials, runtime data,
POCs, and infrastructure state are ignored. `git diff --check` passed.

## ADR and platform-design follow-up

- Migrated original decision IDs 1-7; added records 8-11. `adrs doctor` passed
  with warnings treated as errors.
- Exercised real CLI creation, proposed defaults, acceptance, and both
  supersession workflows in a scratch directory. Verified reciprocal metadata;
  `status --by` alone does not add the reverse link to an existing replacement.
- Parsed all three draft YAML examples and eleven ADR frontmatter blocks with
  the existing Go/YAML validator. Checked 33 Markdown files and 115 local
  links/anchors, balanced fences, whitespace, and reproducible generated index.
- Resolved the two missing devcontainer feature pins using devcontainer CLI
  0.92.0 against a minimal configuration; preserved all twelve existing pins.
  The full devcontainer has **not** been rebuilt; rebuild it to install `adrs`.

These are documentation/tooling checks, not a Helm installation, Go policy-engine
integration, or operational self-monitoring test.
