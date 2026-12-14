# Product scope

Status: agreed requirements; implementation pending.

## Who it serves

Start with open-source maintainers and platform/DevOps teams who need a reliable
overview of GitHub. Start on GitHub.com and pilot with a maintainer-authorized
open-source organization. Enterprise Cloud/Server, paid features, and SaaS are
future extensions, not prerequisites.

## Questions dashboards should answer

| Area            | Examples                                                                                                               |
| --------------- | ---------------------------------------------------------------------------------------------------------------------- |
| Inventory       | How many connected organizations, selected/visible repositories, archived repositories, and teams exist? What changed? |
| Actions         | Which jobs are queued, slow, failing, or rerun? What data is missing?                                                  |
| Runners         | Which runners are online/busy/offline? Which groups and repositories can use them?                                     |
| Configuration   | Which selected repositories satisfy a policy? Is protection active, inherited, bypassable, or only being evaluated?    |
| Operations      | When was data last collected? Are credentials, permissions, quotas, or delivery failures limiting coverage?            |
| Delivery, later | How is a service's delivery performance changing, with explicit production and incident definitions?                   |

"Organizations" means connected accounts/installations, not every organization on
GitHub. Counts must show scope and completeness. Installation access limited to
selected repositories must never be presented as full organization inventory.

## Product-wide requirements

- All durable configuration as code, including UI-authored configuration.
- Kubernetes-first; local k3d without a cloud account, paid dashboards, or AI.
- Deploy every supported standard component or reuse adopter-owned infrastructure.
- First-class self-monitoring using standard operational signals and tooling.
- Go for product code; minimize runtime components and additional languages.
- Secure defaults, least privilege, explainable findings, and explicit failures.
- Low-cost entry with a measured path to higher scale.
- Concise docs for adopters, developers, and operators.
- Standard APIs and telemetry; no vendor-only data export.

Interactive filters and exploration should work in Grafana. Policy authoring may
later gain a UI, but must export the same versioned configuration used by CI and
production. No configuration may exist only in clicks.

## Initial boundaries

One operator trust boundary per deployment. Authorized dashboard users can see
all data collected by that deployment. There is no automatic inheritance of
each viewer's GitHub permissions. Keep access private; do not mix audiences with
different repository entitlements. Fine-grained authorization is a later release
gate, not something Grafana folders alone solve.

Initial vertical slice: inventory, freshness/coverage, one effective-protection
check, one Actions/runner overview, and provisioned dashboards.

## Non-goals

- Changing settings, enforcing rules on GitHub, provisioning runners, or CI execution.
- A custom dashboard engine, ticket tracker, or identity provider.
- Treating CI failures as production incidents or ranking individual developers.
- A SaaS control plane, billing, runtime AI, or MCP in the first release.
- Claiming regulatory compliance or full OpenSSF Scorecard equivalence.

See [roadmap](roadmap.md) for staged acceptance criteria.
