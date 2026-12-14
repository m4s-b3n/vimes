# DORA without misleading numbers

Status: roadmap design. No DORA calculation is implemented.

[Current DORA guidance](https://dora.dev/guides/dora-metrics/) defines **five**
software delivery performance metrics, not just the historical four.

| Metric                          | Required evidence                                                                  |
| ------------------------------- | ---------------------------------------------------------------------------------- |
| Change lead time                | Change commit time, identity, and its actual production deployment                 |
| Deployment frequency            | Qualified production deployment events, deduplicated                               |
| Failed deployment recovery time | Failed deployment and the time recovery was achieved                               |
| Change fail rate                | Deployments requiring immediate intervention / qualified deployments               |
| Deployment rework rate          | Unplanned deployments resulting from a production incident / qualified deployments |

CI run success is not a deployment. CI failure is not a production incident.
PR merge time is not production lead time. Generic incident MTTR is not
automatically failed deployment recovery time.

## Onboarding with incomplete data

1. Configure a service/application and its repository ownership mappings as code.
2. Map production environments and deployment identity. GitHub Deployments can
   be the first adapter where adopters actually use it.
3. Correlate changes to deployments, including multiple repositories, squash/
   rebase behavior, rollbacks, reruns, and monorepo service paths.
4. Map failures, recovery, and rework explicitly from incident/deployment evidence.
5. Show which metrics are supported by the available sources. Missing events
   produce unknown/partial coverage, never a reassuring zero.

No customer-specific workflow is assumed. Later adapters may accept deployment
and incident events from existing CD/incident tools through a versioned,
authenticated contract. Evaluate compatibility with established event schemas
before inventing one.

## Aggregation contract

Compute per service/application first. A repository may contain many services,
and a service may span repositories. Teams and project/product groupings are
versioned ownership views, not interchangeable with GitHub Projects.

Expose definitions, observation window/time zone, sample counts, source coverage,
and exclusions. No deployments means a rate denominator is absent, not a 0%
failure rate. Do not average team percentages or medians naively. Group views
must preserve numerators/denominators and context rather than rank developers.

## Reuse gate

Evaluate [Apache DevLake](https://devlake.apache.org/docs/Overview/Introduction/)
before implementing a DORA engine. Compare a pinned release against the current
five definitions, configuration-as-code requirements, deployment/incident
correlation, licensing, and operating cost.

Options: documented integration with an adopter's DevLake, an optional packaged
profile, or a minimal Vimes adapter if a concrete unmet need remains.
Do not add DevLake's full stack to the first inventory/compliance deployment.

## Required fixtures before calling it DORA

Production versus staging; repeated deployment statuses; no deployments;
one commit deployed twice; multi-repo service; rollback; incident with no linked
deployment; delayed recovery evidence; rework with explicit incident causality.
Document unresolved attribution instead of manufacturing precision.
