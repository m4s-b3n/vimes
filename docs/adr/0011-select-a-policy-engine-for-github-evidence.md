---
number: 11
title: Select a policy engine for GitHub evidence
status: proposed
date: 2026-12-14
---

# Select a policy engine for GitHub evidence

## Context and Problem Statement

After accepting the initial CEL-Go direction, the maintainer requested evaluation
of established policy engines, particularly Kyverno and OPA, including community
background and what is native to this use case.

## Decision Drivers

- Reuse mature general-purpose policy tooling instead of building its lifecycle.
- Evaluate normalized GitHub JSON, not just Kubernetes admission resources.
- Preserve explicit evidence availability, errors, and configuration-as-code.
- Remain embeddable in Go without mandating an extra controller/service.

## Considered Options

- OPA with Rego, embedded through its Go API.
- Kyverno ValidatingPolicy/CEL in JSON mode, via SDK or a separate service.
- Continue with CEL-Go and implement policy lifecycle/reporting in Vimes.

## Decision Outcome

Proposed option: embedded OPA/Rego for GitHub evidence. OPA is domain-agnostic,
provides a public Go integration and policy testing/tooling, and has the longer
CNCF-graduated history. Kyverno is the more Kubernetes-native option and its
current JSON/CEL support is viable; running Vimes in a cluster does not make
GitHub configuration into Kubernetes admission data.

This is a recommendation, not an accepted replacement. On approval, supersede
[ADR-0005](0005-evaluate-policies-with-bounded-cel.md) using the documented tool
workflow and revise the draft policy schema/examples. Do not ship dual engines
by default. See [comparison and synthetic evidence](../policy-engines.md).

### Consequences

- Good: established policy authoring/test tools and no mandatory sidecar.
- Bad: Rego replaces CEL for product policy authors; input/output contracts,
  safety restrictions, and evidence normalization still belong to Vimes.
- Neutral: neither engine's project popularity proves workload suitability.
  Existing cluster admission tooling can remain independent.

### Confirmation

Both released CLIs evaluated six synthetic fixtures locally. Before accepting
the implementation, validate Go embedding, compile/error/undefined handling,
deadlines and input limits, disabled network-capable built-ins, and resource
footprint. No runtime engine integration has been implemented.
