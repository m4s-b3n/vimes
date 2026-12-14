---
number: 6
title: Deploy on Kubernetes with Helm and k3d
status: accepted
date: 2026-12-14
---

# Deploy on Kubernetes with Helm and k3d

## Context and Problem Statement

The maintainer prefers Kubernetes for the target platform-team audience and
alignment with existing cloud-native operations. Local adoption still needs a
lightweight path. Go, PostgreSQL, and CEL do not technically require a cluster.

## Decision Drivers

- One deployment model for local development and existing clusters.
- Helm/GitOps integration and on-prem/cloud portability.
- Low entry cost without an automatically provisioned managed cluster.

## Considered Options

- Kubernetes-first, Helm, and k3d for local development.
- Compose-first with a separate Kubernetes deployment later.
- Cloud-specific managed-container deployment first.

## Decision Outcome

Chosen option: Kubernetes-first, with Helm as the deployment interface and a
versioned k3d configuration for local development. Support adopter-owned Argo CD
or Flux without installing either. This replaces the earlier **unaccepted**
Compose-first proposal during migration of ADR-006.

GitHub ARC is an optional monitored environment, never a Vimes prerequisite.
Do not install ARC, cluster policy controllers, or a database operator merely
because Vimes runs on Kubernetes. Azure remains the first cloud evaluation
candidate; no cloud resources are provisioned by this decision.

### Consequences

- Good: reuse cluster operations and test the same chart locally.
- Bad: adopters without a cluster need Docker/k3d and its resource overhead.
- Neutral: k3d is a development/test option, not an HA production reference.
  Kubernetes alone does not provide database recovery or application HA.

### Confirmation

Deliver and test the local k3d profile and Helm chart in milestone 1.
Document resource requirements and external-component modes. Compare dedicated
cluster cost before creating one. See [deployment](../deployment.md).
