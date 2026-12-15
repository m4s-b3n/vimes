# Working on Vimes

## Read first

Read [README.md](README.md), [decisions](docs/adr/index.md), and the documentation
relevant to the change. Vimes has a working first slice (see the
[roadmap](docs/roadmap.md)), not a production release. Do not invent working
commands, endpoints, benchmarks, or support claims.

## Invariants

- All durable configuration is code: product policies, filters, dashboards,
  alerts, identity mappings, retention, and infrastructure. Secrets are references.
- Observe GitHub; do not mutate monitored resources or execute workflows.
- Report unavailable, stale, and incomplete evidence explicitly. Unknown is
  neither compliant nor a confirmed violation.
- Prefer Go for product code and established declarative formats for integration.
  Propose changes to the language/toolchain boundary before adding another stack.
- Keep deployment portable; cloud, telemetry vendors, and AI must be optional.
- Target Kubernetes with Helm and local k3d. Every supported standard service
  must support Vimes-deployed and adopter-provided modes.
- Include self-monitoring from the first working slice; do not make a separate
  monitoring stack mandatory.
- Preserve the existing license pending an explicit maintainer decision.

## Patterns, structure, and process

Always follow established best practice for patterns, structure, and working
processes. Check primary community guidance when unsure; any deviation needs an
explicit decision (ADR) first.

- Go: [Effective Go](https://go.dev/doc/effective_go),
  [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments), and
  [module layout](https://go.dev/doc/modules/layout): binaries in `cmd/`,
  non-public packages in `internal/`. Code must pass `gofmt` and `go vet`.
- Tests: `*_test.go` sits next to the code it tests, as Go expects (the `go`
  tool finds tests by this suffix and leaves them out of builds). Use
  `package x_test` for black-box tests and `testdata/` for fixtures. Do not
  create a separate tree for unit tests.
- Process: Conventional Commits, small reviewable changes, MADR for decisions,
  and GitHub issues/projects for tracking.

## Implementation discipline

Reuse upstream capabilities before writing them. Link primary sources for
externally dependent behavior; record when they were checked. Distinguish a
proposal, a synthetic experiment, and verified product behavior.
Use the [MADR/adrs workflow](docs/adr/README.md) for architectural decisions.
Policy evaluation uses embedded OPA/Rego (ADR-0011, supersedes CEL ADR-0005).

Keep changes small. Add focused tests for changed behavior and document the
exact command and result. The root Go module contains the configuration
bundle, the OPA evaluator, the read-only GitHub App collector, and PostgreSQL
storage. Dashboards live in `deploy/grafana`; the k3d chart in `examples/k3d`.
Use `go test ./...`, `go vet ./...`, `go build ./...`, and
`go run ./cmd/vimes validate --config examples/configuration/vimes.yaml`.
Database tests run when `VIMES_TEST_DATABASE_URL_FILE` points to a disposable
PostgreSQL URL file. New reporting views must be granted in
`deploy/postgres/reporting-role.sql`; the dashboard test enforces it.

Keep POC scripts, downloads, credentials, API payloads, and machine-local outputs
outside the worktree or in ignored local directories. Never send repository or
customer data to an external model without explicit authorization.

## AI interfaces

Start with readable docs, versioned schemas, structured errors, and a documented
API. Do not add a runtime agent, custom skill pack, or MCP server just for branding.
Add a skill only for a repeated, verified workflow. A later MCP interface must
reuse API authorization and must not expose raw secrets, arbitrary SQL, or shell
execution. See [roadmap](docs/roadmap.md).
