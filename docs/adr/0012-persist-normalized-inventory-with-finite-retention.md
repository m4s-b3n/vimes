---
number: 12
title: Persist normalized inventory with finite retention
status: proposed
date: 2026-12-15
---

# Persist normalized inventory with finite retention

## Context and Problem Statement

The GitHub CLI currently collects useful inventory but has no durable history.
Persisting full API payloads would add privacy, access-control, and storage costs
before Vimes has a product data contract or purge service.

## Decision Drivers

- Start with a useful count/history slice while minimizing persisted data.
- Preserve partial-collection state; incomplete scans must not imply deletion.
- Keep retention finite and visible.
- Use PostgreSQL and versioned SQL migrations from the accepted architecture.

## Considered Options

- Store full API snapshots, including workflow and runner metadata.
- Store normalized repository inventory only, with observation completeness.
- Keep all data ephemeral until a full service and data contract exist.

## Decision Outcome

Proposed for the CLI prototype: persist normalized repository inventory facts
only (organization name, observation time, completeness, page/count metadata,
repository ID/name/full name, visibility, archive state, and default branch).
Do not persist raw GitHub API responses, runner or workflow metadata, job output,
credentials, or logs. Store incomplete inventory observations as incomplete;
do not infer repository removal from them.

Use a 30-day default retention, configurable for each inventory write. Expire
old observations transactionally when new inventory is persisted. This is
best-effort cleanup, not a maximum-retention guarantee while collection is
stopped. Use embedded Goose SQL migrations, invoked explicitly by a `migrate`
command, with pgx through `database/sql`. Require TLS hostname verification for
non-loopback database connections.

This decision is not approval for production retention or database role design.
Production use still requires explicit data lifecycle, backup, access-control,
and deletion behavior.

### Consequences

- Good: useful organization/repository history without retaining raw API payloads.
- Good: incomplete scans remain distinguishable from complete inventory.
- Bad: settings, runner, workflow, compliance, and DORA history are not stored.
- Bad: cleanup is only triggered by a successful inventory write.
- Neutral: historical data contains private organization and repository names and
  must be protected as private GitHub data.

### Confirmation

The migrations, inventory persistence, partial-scan marker, retention behavior,
and reporting-view queries passed a disposable PostgreSQL 17.12 integration
test; see [POC experiment 5](../poc.md#experiment-5-normalized-inventory-history-and-dashboard-queries).
Before production, define operator-configurable retention, scheduled purge,
backup expiry, access roles, and removal/uninstall behavior.
