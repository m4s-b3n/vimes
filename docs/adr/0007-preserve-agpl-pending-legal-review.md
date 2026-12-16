---
number: 7
title: Preserve AGPL pending legal review
status: accepted
date: 2026-12-14
---

# Preserve AGPL pending legal review

## Context and Problem Statement

Vimes should benefit the open-source community while leaving room for sustainable
commercial offerings. The existing license is AGPLv3; an OSI open-source license
cannot prohibit competing commercial use.

## Decision Drivers

- Do not silently change existing terms.
- Understand source obligations and contribution rights before commercialization.
- Avoid promises that a license protects a product idea from competition.

## Considered Options

- Preserve AGPL while obtaining legal/business advice.
- Immediately switch to permissive licensing.
- Introduce commercial restrictions or dual licensing now.

## Decision Outcome

Chosen option: preserve [LICENSE](../../LICENSE) unchanged. Long-term enterprise
licensing remains unresolved. Do not introduce a CLA, copyright assignment,
proprietary linking boundary, or relicensing promise without explicit approval
and qualified advice.

### Consequences

- Good: current community terms remain clear.
- Bad: commercial/dual-license design must wait for rights and compatibility review.
- Neutral: competitors can offer services while complying with applicable terms.
  Separate processes alone do not settle copyleft boundaries.

### Confirmation

Review contributions/dependencies and obtain legal advice before dual licensing
or distributing proprietary extensions. See [licensing](../licensing.md).
