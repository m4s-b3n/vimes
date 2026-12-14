---
number: 3
title: Use one Go service and PostgreSQL
status: accepted
date: 2026-12-14
---

# Use one Go service and PostgreSQL

## Context and Problem Statement

Inventory relationships, historical evidence, findings, and durable work need
transactional storage. The initial product should remain small and inexpensive
to operate while allowing future concurrency.

## Decision Drivers

- Go product code and a small dependency/runtime set.
- Relational history, idempotency, and durable ingestion.
- Avoid supporting multiple storage dialects before demand is known.

## Considered Options

- One Go modular monolith with PostgreSQL.
- Embedded SQLite, with a possible later server-database migration.
- Microservices, an external broker, and specialized analytical storage.

## Decision Outcome

Chosen option: one Go service with in-process modules/workers and PostgreSQL for
state, history, and durable work. Do not initially add Kafka, Redis, dual database
support, or custom time-series storage. PostgreSQL may be Vimes-deployed or
external under [ADR-0010](0010-support-bundled-and-external-standard-components.md).

### Consequences

- Good: transactions and relationships without a separate queue service.
- Bad: PostgreSQL adds baseline cost and backup/upgrade responsibilities.
- Neutral: this stack does not itself require Kubernetes; that is the separate
  choice in [ADR-0006](0006-deploy-on-kubernetes-with-helm-and-k3d.md).

### Confirmation

The [synthetic POC](../poc.md) validated narrow SQL primitives, not capacity.
Measure queue contention, history growth, and operator cost in the live pilot.
Revisit SQLite or a separate queue only if measured adoption/operating needs
justify the additional implementation.
