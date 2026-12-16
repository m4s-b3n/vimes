---
number: 2
title: Keep all durable configuration as code
status: accepted
date: 2026-12-14
---

# Keep all durable configuration as code

## Context and Problem Statement

Adopters need interactive exploration without creating production environments
that can only be recreated through undocumented clicks.

## Decision Drivers

- Reproducible deployment, reviewable changes, and automation.
- One configuration model for developers, operators, and future UI consumers.
- Secret custody outside version control.

## Considered Options

- One versioned declarative configuration model with UI export.
- UI/database configuration with partial exports.
- Separate configuration models for local and production use.

## Decision Outcome

Chosen option: one versioned declarative model. Product policies, filters,
ownership mappings, retention, dashboards, alerts, identity, component modes,
and infrastructure must be reproducible as code. Secrets remain references.
Interactive exploration is allowed; durable UI-authored changes must export the
same canonical model used by validation and deployment.

### Consequences

- Good: changes can be reviewed and reproduced without a hidden configuration DB.
- Bad: every configuration interface needs validation and round-trip/export tests.
- Neutral: App approval/installation and secret bootstrap still require authority.

### Confirmation

Recreate a deployment from reviewed definitions, compare its active bundle digest,
and verify exports contain no secret values. See [configuration](../configuration.md).
