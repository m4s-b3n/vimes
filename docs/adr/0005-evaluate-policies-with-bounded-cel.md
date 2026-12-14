---
number: 5
title: Evaluate policies with bounded CEL
status: accepted
date: 2026-12-14
---

# Evaluate policies with bounded CEL

## Context and Problem Statement

Administrators need custom checks over normalized GitHub evidence. A handwritten
expression language or an unrestricted scripting runtime would add risk.

## Decision Drivers

- Declarative predicates with bounded evaluation.
- Go integration and no mandatory policy sidecar.
- Explicit unavailable evidence and evaluation failures.

## Considered Options

- Embed CEL-Go over normalized typed facts.
- Adopt a complete policy engine.
- Invent a rule DSL or execute general-purpose scripts.

## Decision Outcome

Chosen original option: embed `cel.dev/cel-go`, compile policies before activation,
and cap input, expression size, evaluation cost, and duration. Do not expose
network, filesystem, shell, or arbitrary Go functions to policy authors.
Evaluate evidence prerequisites before a compliance verdict.

This records the accepted initial design, not an irreversible engine choice.
The maintainer subsequently requested comparison of Kyverno and OPA.
[ADR-0011](0011-select-a-policy-engine-for-github-evidence.md) proposes a
replacement; it does not supersede this record until approved.

### Consequences

- Good: an established expression language can be embedded without a new service.
- Bad: CEL-Go is an evaluator, not complete policy lifecycle/reporting tooling;
  Vimes would own those missing capabilities.
- Neutral: the [POC](../poc.md) used maps; strict typed bindings remain unimplemented.

### Confirmation

The original POC demonstrated compilation, error visibility, and a cost limit.
Before implementing the policy adapter, resolve ADR-0011 and validate the selected
engine's embedding, input contract, and failure semantics.
