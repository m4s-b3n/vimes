---
number: 9
title: Include self-monitoring
status: accepted
date: 2026-12-14
---

# Include self-monitoring

## Context and Problem Statement

A running dashboard can display stale or incomplete GitHub data. Operators need
visibility into Vimes itself and its supported dependencies.

## Decision Drivers

- Detect collection failure rather than present stale green dashboards.
- Reuse standard instrumentation and the adopter's monitoring infrastructure.
- Keep diagnostics available when a dependency or telemetry pipeline fails.

## Considered Options

- Built-in instrumentation, provisioned dashboards/alerts, optional backend profile.
- Process health probes only.
- An always-required complete bundled monitoring stack.

## Decision Outcome

Chosen option: self-monitoring is a first-class product capability. Ship health/
readiness semantics, OTel instrumentation, Prometheus scrape compatibility,
structured logs, and declarative self-monitoring dashboards/alert rules.
Cover collection freshness/coverage, quotas, work backlog, policy/config failures,
runtime/HTTP behavior, database access, and telemetry export failures.

Support both product-deployed and adopter-provided telemetry components under
[ADR-0010](0010-support-bundled-and-external-standard-components.md). Emitting
diagnostics must not require a metrics database or Collector to be installed.

### Consequences

- Good: collectors and dashboards can be assessed independently of GitHub posture.
- Bad: metric/alert contracts and failure injection need maintenance and tests.
- Neutral: external dead-man/black-box checks are needed to detect total outages;
  a failed product cannot reliably alert about itself.

### Confirmation

Inject GitHub denial, stale collection, DB outage, queue backlog, invalid config,
and telemetry-backend failure. Validate signals and alert delivery without
unbounded cardinality. See [self-monitoring](../self-monitoring.md).
