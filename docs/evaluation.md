# Technology evaluation

Status: accepted core choices with implementation gates; researched 2026-12-14.
Policy-engine replacement remains proposed. Compare fit, operational cost,
maturity, portability, and licensing; recheck maintenance and advisories when
pinning a release. See the [decision index](adr/index.md).

## Build versus reuse

| Candidate                                                                   | Good fit                                 | Gap / decision                                                                                                                                                                        |
| --------------------------------------------------------------------------- | ---------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| GitHub native settings, Actions views, insights                             | Source of truth, zero extra ingestion    | Keep deep links. Not the proposed cross-organization historical policy view.                                                                                                          |
| [OTel GitHub receiver](sources.md#observability)                            | VCS metrics and Actions webhook traces   | Currently alpha for metrics/traces. Reuse optionally; not a durable inventory/policy database. Avoid duplicate polling.                                                               |
| [Apache DevLake](sources.md#engineering-analytics)                          | Existing data integration, DORA, Grafana | Serious DORA reuse candidate. Its documented GitHub metrics still list the older four-metric vocabulary. Test current release semantics and declarative onboarding before committing. |
| [GitHub Actions exporter](https://github.com/Labbs/github-actions-exporter) | Narrow Prometheus Actions visibility     | Useful alternative if Actions metrics alone solve an adopter's problem; does not establish the requested complete inventory/compliance product.                                       |
| [Safe Settings](https://github.com/github-community-projects/safe-settings) | GitHub configuration as code             | Separate enforcement tool, not Vimes' responsibility. Can coexist; do not copy its mutation loop.                                                                                     |
| [OpenSSF Scorecard](sources.md#policy)                                      | Established OSS security checks          | Reuse its baseline ideas and optionally ingest results later. Do not rename a subset of settings checks "Scorecard."                                                                  |

**Proposed new code:** a focused collector, normalized evidence/history,
capability reporting, policy evaluation, and query/configuration interface.
Do not rebuild Grafana, an OTel backend, or a DORA integration platform.
The live pilot must still demonstrate value beyond an existing exporter.

## Core stack

| Choice                                                        | Alternatives challenged                               | Reason / cost                                                                                                                                                                                                                                          |
| ------------------------------------------------------------- | ----------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Go modular monolith                                           | Microservices; multiple implementation languages      | One binary/image and in-process workers. Split only on measured isolation/throughput needs.                                                                                                                                                            |
| PostgreSQL                                                    | SQLite; time-series-only storage; ClickHouse          | Relational inventory, provenance, history, and durable queue in one backend. Adds a DB service, but avoids two storage implementations and an early SQLite-to-server migration. SQLite remains worth reconsidering if this entry cost blocks adopters. |
| Grafana OSS, built-in PostgreSQL datasource                   | Custom UI; mandatory commercial Grafana plugins       | Existing dashboards and SQL tables without a frontend toolchain or extra plugin. Use restricted views, not raw tables.                                                                                                                                 |
| Policy engine: accepted CEL-Go, proposed OPA/Rego replacement | Handwritten DSL; direct CEL-Go; Kyverno JSON/CEL; OPA | [Engine comparison](policy-engines.md) recommends embedded OPA for domain JSON and established policy tooling; Kyverno is more Kubernetes-native. Approval and Go embedding POC required before changing the contract.                                 |
| Versioned YAML + JSON Schema; OpenAPI                         | CRD-only config; handwritten prose contracts          | Usable outside Kubernetes; machine validation and generated API reference. Schemas ship with implementation, not as pretend-valid contracts today.                                                                                                     |

PostgreSQL is not a metrics backend or log search engine. Do not put unbounded job
output in it. The [POC](poc.md) tests narrow primitives, not the complete stack.

## Integration and delivery

| Choice                                           | Alternatives challenged                                  | Decision                                                                                                                                                                                                  |
| ------------------------------------------------ | -------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| OTel SDK + OTLP; Prometheus scrape compatibility | OTel Collector mandatory everywhere; proprietary agents  | Use standards at boundaries. Collector optional; stability assessed per signal/component.                                                                                                                 |
| Kubernetes-first Helm; local k3d                 | Compose first; bespoke installer                         | Maintainer-approved target and one deployment path. Go/SQL/CEL do not require Kubernetes. k3d lowers local cluster setup, not production HA cost.                                                         |
| GitOps-neutral Helm                              | Require Argo CD or Flux                                  | Support either adopter-owned reconciler; do not install a second control plane.                                                                                                                           |
| OpenTofu for future infrastructure examples      | Terraform, Bicep, Crossplane                             | Open-source HCL tool with provider ecosystem. Terraform licensing/compatibility requires review; Bicep is Azure-only and Crossplane adds a cluster/control plane. No infrastructure module is needed yet. |
| Existing cluster first; cloud comparison later   | Dedicated AKS by default; mandatory managed telemetry    | Reuse infrastructure. Price lightweight Kubernetes versus an existing/managed cluster once a workload and region exist; no default cloud purchase.                                                        |
| Bundled or external standard services            | Mandatory duplicate DB/Grafana/telemetry                 | [Per-component ownership contract](deployment.md), with optional components disableable and both enabled modes tested.                                                                                    |
| Self-monitoring in the first slice               | Product dashboards only; mandatory full monitoring stack | [Operational metrics, dashboards, and alerts](self-monitoring.md), using established instrumentation/exporters.                                                                                           |

Keep a polling worker running unless a separate wake-up mechanism is designed.
Managed database, storage, and telemetry costs remain even when a collector idles.

## Logs and storage

Start with job metadata and GitHub log links. Add opt-in bounded log ingestion
after authorization, redaction limits, retention, and cost are tested.

- Search: integrate an existing Loki/OTLP pipeline rather than build search.
- Archive: object storage, initially one tested backend. Evaluate Azure Blob and
  S3-compatible APIs separately; they are not interchangeable protocols.
- Azure Monitor/Log Analytics and Grafana Cloud: optional, explicitly tested
  export profiles. OTLP alone does not guarantee every vendor signal works.
- Prometheus stores metrics, not job-output logs. Object storage alone is not
  searchable log analytics.

No evidence establishes one universally required backend for future customers.
Select the first optional backend from pilot demand, not an invented market share.
See [sources](sources.md), [decisions](decisions.md), and [operations](operations.md).
