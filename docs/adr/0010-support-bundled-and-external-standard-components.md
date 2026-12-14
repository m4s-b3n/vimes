---
number: 10
title: Support bundled and external standard components
status: accepted
date: 2026-12-14
---

# Support bundled and external standard components

## Context and Problem Statement

Small adopters need a complete installation path, while enterprises often already
operate PostgreSQL, Grafana, and monitoring services. Duplicating them adds cost
and administrative burden.

## Decision Drivers

- Each supported standard service can be Vimes-deployed or adopter-provided.
- No redundant infrastructure, vendor lock-in, or hidden auto-detection.
- Configuration-as-code and explicit operational ownership.

## Considered Options

- Explicit bundled/external modes per supported component.
- Always deploy every dependency.
- Require adopters to provision every dependency themselves.

## Decision Outcome

Chosen option: support `bundled` and `external` modes for each enabled standard
service. Optional services also support `disabled` where valid; required services
such as PostgreSQL must always resolve to a configured provider.

Use maintained upstream deployment mechanisms rather than implementing databases
or monitoring backends. Configure connection/authentication, compatibility, TLS,
secret references, provisioning, health, and ownership declaratively.
External mode must not deploy or take ownership of an existing service.

### Consequences

- Good: low-friction evaluation and reuse of enterprise infrastructure.
- Bad: each released integration needs a tested compatibility/mode matrix.
- Neutral: this does not promise support for every vendor or automatic migration
  of data between modes. Optional components are supported only when released.

### Confirmation

Chart/render/integration tests must prove external modes create no duplicate
services, both modes use the same product contract, and uninstall preserves
adopter-owned data. See [deployment](../deployment.md).
