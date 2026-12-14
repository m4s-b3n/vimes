---
number: 4
title: Reuse Grafana and telemetry standards
status: accepted
date: 2026-12-14
---

# Reuse Grafana and telemetry standards

## Context and Problem Statement

Vimes needs dashboards and operational telemetry, not a new visualization engine
or a mandatory vendor observability stack.

## Decision Drivers

- Existing community tooling and declarative provisioning.
- Portable telemetry and bounded operating cost.
- Explicit access boundaries rather than dashboard-filter security.

## Considered Options

- Grafana OSS, restricted PostgreSQL views, and standard telemetry interfaces.
- A bespoke UI/dashboard engine.
- Mandatory managed Grafana or a full bundled monitoring stack.

## Decision Outcome

Chosen option: Grafana OSS with its built-in PostgreSQL datasource and restricted
reporting views. Instrument Vimes with OTel and expose OTLP/Prometheus-compatible
interfaces as appropriate. A Collector/backend is optional and may be external.
Provide product self-monitoring under [ADR-0009](0009-include-self-monitoring.md).

### Consequences

- Good: no product frontend toolchain or commercial datasource plugin is required.
- Bad: direct SQL dashboards initially assume one trusted deployment audience.
  Filters and folders do not enforce repository or tenant authorization.
- Neutral: OTel CI/CD conventions and the GitHub receiver have their own maturity
  and version boundaries; OTel core adoption does not make them stable.

### Confirmation

Provision dashboards/datasources as code, test reporting-role restrictions, and
validate telemetry against one open backend. Reassess direct SQL access before
shared SaaS. See [architecture](../architecture.md).
