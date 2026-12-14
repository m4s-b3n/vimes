---
number: 1
title: Observe GitHub and start with the community
status: accepted
date: 2026-12-14
---

# Observe GitHub and start with the community

## Context and Problem Statement

Maintainers and platform teams need cross-repository visibility and explainable
configuration checks. GitHub already provides enforcement and runner operation.
Vimes should help open-source adopters before introducing enterprise/SaaS concerns.

## Decision Drivers

- Useful community functionality without paid dependencies.
- Minimal permissions and no unexpected changes to monitored resources.
- A path to enterprise capabilities without premature implementation.

## Considered Options

- Build a read-only GitHub.com monitoring product first.
- Combine monitoring with automatic remediation and runner management.
- Start with a multi-tenant SaaS control plane.

## Decision Outcome

Chosen option: read-only GitHub.com monitoring for community adoption first.
Vimes will not change settings, register runners, or execute workflows.
Enterprise Cloud/Server and SaaS remain future extensions.

### Consequences

- Good: smaller permission and operational surface; native enforcement remains
  the source of truth.
- Good: findings can link to GitHub and existing configuration-as-code tools.
- Bad: adopters must remediate findings separately.
- Neutral: a policy result is evidence of configured posture, not certification.

### Confirmation

The live pilot must demonstrate that monitored settings are unchanged and counts
reflect the installed repository selection. See [product scope](../product.md).
