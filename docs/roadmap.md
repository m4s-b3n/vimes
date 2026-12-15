# Roadmap and release gates

Milestones are ordered learning goals, not dates or customer commitments.
Use GitHub Issues/milestones for execution; do not duplicate ticket state here.

## Milestone 0: review the foundation

- Core [ADRs](adr/index.md) are accepted, including Kubernetes-first deployment,
  self-monitoring, and bundled/external standard-service modes.
- [ADR-0011](adr/0011-select-a-policy-engine-for-github-evidence.md) selects
  embedded OPA/Rego. Verify the Go embedding, output/error handling, safety bounds, and
  dependency footprint before implementing policies.
- Confirm what would justify Vimes versus existing exporter/DevLake deployments.
- Preserve AGPL; resolve contribution/licensing direction before dual-license work.
- Convert accepted work into small GitHub issues with measurable outcomes.

Exit: resolved engine decision and a bounded live pilot scope.

## Milestone 1: first live vertical slice

Prerequisites: maintainer-approved organization name and repository selection,
an authorized GitHub App installation, secure credentials, and a private report
channel. Never ask for secrets in chat or commit them.

- The Go 1.27.5 toolchain is pinned and CI runs tests, vet, and build. Rebuild
  the devcontainer after tooling changes and verify the same toolchain there.
- Implement strict configuration schema, offline validation, and safe secret
  references. Add real build/test commands and CI at this point.
- Prototype implemented: a read-only GitHub App CLI collects paginated
  installation inventory, teams, organization/repository runners and runner
  group access, repository rulesets/effective rules/legacy protection, Actions
  permissions, and bounded recent workflow/job metadata. Endpoint status,
  partial results, and available rate-limit metadata are explicit.
- Still required: standalone configuration validation, resumable collection,
  and conditional requests. The prototype is not a production collector.
- Prototype implemented: explicit PostgreSQL migrations and optional inventory
  persistence for normalized repository facts, with incomplete-sweep markers
  and a configurable 30-day default retention. Raw snapshots are not stored.
  The local k3d example provisions and runs four Grafana dashboards.
- Implemented: versioned-in-code default-branch protection baseline using
  inherited active rules, legacy protection, and explicit unknown findings.
- Implemented: typed reporting facts for runners and groups, sampled job
  outcomes and timing, and links to GitHub logs without copying them.
- Implemented: schema-validated Helm values and initial/scheduled collection
  with a per-scan request budget and retry/backoff. A separate monitoring stack
  is not required for the health dashboard. The standalone configuration
  bundle and resumable/conditional collection remain open.
- Bundled PostgreSQL/Grafana verified live; adopter-managed chart modes
  render without creating the disabled services. End-to-end external and
  mixed-mode validation remains open.
- Implemented: structured scan logs, request counts, collection health,
  endpoint coverage, and a Grafana stale-scan rule. Exercise failure
  scenarios and confirm alert delivery before closing the milestone.

Exit evidence:

- Live k3d run, 2026-12-15: 13 observed repositories; 8 passed the
  protection-presence check, 1 was confirmed unprotected, and 4 were archived.
  One repeat scan made 144 GitHub requests and captured 126 sampled jobs.
  All 11 new panels executed through Grafana; the reporting role could not
  select the underlying observation table. The stale-scan rule evaluated
  successfully with fresh data.
- The launcher enables a local PostgreSQL PVC on fresh installs. A disposable
  k3d namespace retained a test row across PostgreSQL pod replacement.
- A Job cloned from the CronJob with a two-request cap stopped at two GitHub
  requests and recorded a failed attempt without replacing published findings.
- Counts agree with the installed selection; denied/partial access is visible.
- Evaluate-only protection cannot pass active-enforcement checks.
- Restart preserves state; duplicate/late events and attempts are covered by tests.
- No monitored settings changed; no secret is present in output/history.
- Measure API calls, collection lag, CPU/RSS, DB growth, and onboarding steps.
  Set supported scale/freshness/budget from these results, not guesswork.

Outbound polling is acceptable first. Near-real-time claims wait for webhook
validation. The synthetic planning POC used no credentials; a later read-only
live App probe is recorded in [the POC report](poc.md#live-github-app-prototype).

## Milestone 2: reusable policy and reliable operations

Depends on milestone 1 evidence.

- Typed fact contract, versioned baseline, selectors, bounded custom policies
  in the approved engine,
  explain/preview/export, and auditable expiring exceptions.
- Explore/export workflow for non-code-first adopters. Evaluate a minimal UI or
  existing tooling before adding a frontend stack; discuss any language expansion.
- Optional signed webhook ingress, durable acknowledgments, reconciliation, and
  replay/failure repair with separately scoped App-management access.
- Retention/purge, backup/restore drill, schema upgrade/recovery contract,
  private authenticated endpoints, OIDC integration profile, and threat model.
- Harden Helm upgrades, security contexts/resource limits, external-secret
  integration, and examples for existing Argo CD or Flux.
- SDK telemetry and scrape/OTLP paths validated against one open backend, in
  bundled and external modes; exercise self-monitoring alert delivery.
- Focused CI checks, dependency updates, vulnerability/secret scanning, SBOM,
  signed image/provenance, release notes, and tested support matrix.

Exit: documented and tested failure/recovery behavior, private reporting channel,
defined support boundaries, and measured initial operating envelope. "Enterprise
ready" is not an acceptable replacement for this evidence.

## Milestone 3: optional logs and delivery analytics

- Select one log pipeline/backend from pilot demand. Validate access control,
  retention, signed redirect handling, redaction limitations, and byte/cost caps.
- Investigate ephemeral/ARC runner observability and host-log integrations.
- Compare pinned DevLake against current five-metric DORA definitions and
  declarative setup; prefer integration over duplicated computation.
- Add service/production/incident mappings as code and explicit data coverage.
- Evaluate Azure deployment/IaC in an approved region with a priced workload.
  Do not default to AKS or managed log ingestion without a cost comparison.

Exit: optional modules do not increase the base deployment's privileges or cost
when disabled; metric definitions and evidence are inspectable.

## Milestone 4: enterprise and SaaS, only with demand

- GHES/version compatibility and enterprise-account capability matrix.
- Per-user repository authorization where needed; tenant isolation and
  cross-tenant tests before shared hosting.
- HA, worker fairness/quotas, disaster recovery, audit, customer data lifecycle,
  residency, and abuse protection with explicit service objectives.
- Reviewed enterprise licensing/contribution rights, support model, and billing.
- Runtime AI only as opt-in, provider-neutral features with data-boundary approval.
- MCP only for a concrete consumer need, reusing the authorized read API.
  Add reusable agent skills only after workflows are stable and verified.

Do not paywall baseline security, safe configuration, or data export merely to
manufacture an enterprise tier.
