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

Status: **done** (2026-12-15). This is a working slice, not a production
release; Milestone 2 hardens it.

Delivered:

- Pinned Go toolchain; CI runs `go test`, `go vet`, `go build`, offline
  configuration validation, and `helm lint`.
- Strict configuration bundle (`v1alpha1`) with JSON Schema, offline
  `vimes validate`, file-based secret references, and a recorded bundle digest.
  See [configuration](configuration.md).
- Read-only GitHub App collector: installation inventory, teams, organization
  and repository runners, runner-group access, rulesets, effective rules,
  legacy protection, Actions permissions, and bounded workflow job samples.
- Resumable collection: a per-scan request budget; repositories not reached
  keep their previous evidence, marked carried forward with its age; the next
  scan visits the stalest first.
- Opt-in conditional requests (ETag cache). Off by default; see below.
- Versioned default-branch protection baseline in embedded OPA/Rego with
  explicit `unknown`.
- PostgreSQL migrations, retention, and reporting views. Grafana reads views
  only, through one shared [reporting-role.sql](../deploy/postgres/reporting-role.sql).
- Five provisioned dashboards (Overview home, Inventory, Compliance, Actions,
  Collection health), a stale-scan alert rule, and optional webhook delivery.
- Helm chart: bundled or adopter-provided PostgreSQL and Grafana, including
  sidecar ConfigMaps for the community Grafana chart.

Exit evidence (live k3d, org `infinite-automations`, 2026-12-15):

- A full scan published 13 repositories and 126 sampled jobs with 133 GitHub
  requests in about 50 s. Collector peak RSS about 32–40 MiB, CPU about 0.25 s
  per scan, database about 9.6 MiB.
- Compliance: 8 protected, 0 unprotected, 1 unknown (`.github`: no visible
  rules, and legacy protection is hidden without Contents read), 4 archived.
- All 60 dashboard panel queries ran through Grafana's query API without
  errors in three modes: bundled; bundled PostgreSQL with community Grafana
  chart 15.0.0 (sidecars); adopter PostgreSQL (non-superuser owner, manual
  `reporting-role.sql`) with bundled Grafana.
- The `vimes_grafana` role was denied `github_response_cache`, base tables,
  and temporary tables in bundled and adopter databases.
- A 40-request budget published `partial` with 10 repositories carried
  forward; a second such scan refreshed a different set (the stalest first).
- A Job capped at two requests recorded a failed attempt without replacing
  published findings. PostgreSQL data survived pod replacement on the PVC.
- The stale-scan rule fired for a fake stale organization and Grafana
  delivered firing and resolved notifications to an in-cluster webhook
  through the provisioned contact point.
- No monitored settings changed; no secret appeared in logs or history.

Findings that change plans:

- GitHub ETags vary by access token (`Vary: Authorization`); a new
  installation token gets `200` and a new ETag. Short-lived CronJob scans
  therefore get no cross-scan `304`s. Conditional requests stay opt-in until
  a long-running collector reuses its token (Milestone 2).
- Scans are usually `partial` because job history is a bounded sample. The
  dashboards show why instead of hiding it.

Outbound polling is acceptable first. Near-real-time claims wait for webhook
validation. The synthetic planning POC used no credentials; a later read-only
live App probe is recorded in [the POC report](poc.md#live-github-app-prototype).

## Milestone 2: reusable policy and reliable operations

Depends on milestone 1 evidence.

- [x] Typed fact contract, versioned baseline, selectors, bounded custom
      policies in the approved engine, explain/preview/export, and auditable
      expiring exceptions ([policy baseline](configuration.md#implemented-policy-baseline);
      verified on k3d 2026-12-15: 13 repositories, no unknown findings).
      Bypass actors and admin enforcement remain open.
- [x] PostgreSQL logical backup and restore drill with synthetic data,
      including migration verification ([recovery runbook](operations.md#postgresql-recovery)).
- [x] Hourly organization-scoped retention job, independent of GitHub collection.
      PostgreSQL 17 tests verified expiry across all three stores and repeat
      safety. A Job created from the CronJob on k3d deleted an expired synthetic
      scan and kept a recent scan and another organization's row (2026-12-15).
- [x] [Pilot threat model](threat-model.md) and [private reporting profile](reporting-access.md).
      k3d verified Grafana denial of anonymous queries and authorized dashboard
      access. An isolated Grafana and Keycloak test verified group-based access
      and explicit session revocation with synthetic data. Repeat those checks
      with each adopter's provider, reporting data, and user groups.
- [x] [Argo CD example](../examples/gitops/argocd/README.md) with an
      organization-scoped deployment and pre-existing infrastructure. Verified
      sync with Argo CD 3.6.7 and the App key mapping with External Secrets
      Operator 2.15.0's fake provider. Real provider rotation remains open.
- [x] [Separate migration and runtime credentials](storage.md#separate-postgresql-roles)
      for adopter-provided PostgreSQL. Verified the collector's storage
      operations and denial of schema changes using a non-owner role. An Argo CD
      sync verified only the migration init container mounted the owner secret.
- [x] Helm upgrade of the live k3d pilot to revision 15 preserved 24 prior scan
      records and published a new scan with 13 repositories and 126 sampled jobs.
      Collector and Grafana returned ready. No schema rollback was tested.
- [x] Long-running collector with health probes and in-memory installation token
      reuse. On k3d with the live pilot App (2026-12-15), the first sweep
      published 13 repositories with 132 GitHub requests and no `304`s; the
      next published 13 repositories with 120 `304`s out of 131 requests.
      Tokens are never persisted.
- [x] Put the organization in alert labels so notifications name it directly
      (one alert instance per organization; verified on k3d).
- [x] Verify the five dashboards in an authenticated Chromium walkthrough on
      the live k3d pilot. All 67 query responses returned without errors.
      The Overview separates unverified findings from confirmed failures and
      links to the four detail boards.
- [x] Export bounded collection, compliance, and sampled Actions aggregates as
      OTel metrics, with a private Prometheus scrape endpoint and optional OTLP/HTTP
      endpoint. The pilot scrape reported 13 repositories, and a unit test
      exercised export to a local OTLP receiver. PostgreSQL remains the evidence
      store ([self-monitoring](self-monitoring.md)).
- [x] Verify OTLP delivery to an open backend. Prometheus 3.17.0 received a
      synthetic Vimes report; Go tests verified failure and recovery through
      independent scraping, and `promtool` verified alert firing and resolution
      ([integration](self-monitoring.md#integrate-with-prometheus)).
- [x] [Optional Prometheus monitoring profile](self-monitoring.md#optional-bundled-monitoring)
      based on the upstream chart. Prometheus and Alertmanager delivered
      firing and resolved notifications to a private fixture in k3d.
      Validate an adopter's actual notification destination before relying on it.
- [x] [Pilot compatibility matrix and candidate workflow](release.md).
      Go binary scanning, an SPDX SBOM, and BuildKit provenance were tested
      locally. No image was pushed or signed by the hosted workflow.
- Get the full default Super-Linter suite passing and verify registry
  publication and digest attestation in the maintainer's release environment.

Deferred beyond the polling pilot:

- Explore/export UI for non-code-first adopters. Evaluate existing tooling
  before adding a frontend stack; discuss any language expansion.
- Optional signed webhook ingress, durable acknowledgments, reconciliation, and
  replay/failure repair with separately scoped App-management access.
- Optional `otelcol-contrib` example with the GitHub receiver for activity
  metrics and Actions webhook traces.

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
  Do not default to Azure Kubernetes Service or managed log ingestion without
  a cost comparison.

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
