# Quick start

## Available today

This repository contains an accepted architectural baseline and a
[synthetic POC report](poc.md), not a runnable monitoring service.
There is no product image, chart, CLI, or cloud module to install.
The development ADR CLI is separate; see its [setup](adr/README.md#setup).

1. Read [scope](product.md) and [technology choices](evaluation.md).
2. Review [draft configuration examples](configuration.md).
3. Pick one candidate organization and the questions its first dashboard must
   answer. Do not share tokens or private keys in issues.
4. Follow [milestone 1](roadmap.md#milestone-1-first-live-vertical-slice)
   before attempting a live deployment.

The following is a **planned onboarding journey**, not working commands.

## Planned community onboarding

```mermaid
flowchart LR
    A[Choose scope and private access boundary] --> B[Create GitHub App from manifest]
    B --> C[Admin approves installation]
    C --> D[Mount secret references]
    D --> E[Deploy versioned configuration]
    E --> F[Verify coverage and freshness]
    F --> G[Explore provisioned Grafana dashboards]
```

| Step             | Automation target                                                      | Unavoidable input                                                        |
| ---------------- | ---------------------------------------------------------------------- | ------------------------------------------------------------------------ |
| App registration | Generate a minimal module-specific GitHub App manifest                 | An authorized owner approves/name-registers the App                      |
| Installation     | Link to the installation and detect its selection                      | Admin selects organizations/repos and grants permissions                 |
| Secrets          | Write directly to approved secret storage, never Git/logs              | Operator chooses custody/location and rotation policy                    |
| Deployment       | Versioned Helm values; local k3d configuration or existing cluster     | Cluster access, secrets, storage, and bundled/external component choices |
| Validation       | Startup capability report and first-sync progress                      | Review unsupported/denied scope                                          |
| Exploration      | Inventory, runner/Actions, compliance, and collector health dashboards | Choose organization, repository, and time range                          |

The manifest flow reduces clicks but does not bypass GitHub consent. Production
must use the same reviewed configuration model, not a separate click-only setup.

## Two connectivity profiles

**Private/outbound-only:** start without an inbound endpoint. Poll APIs on bounded
schedules. Display polling freshness and limitations prominently. This is the
simplest initial pilot.

**Webhook-assisted:** add public HTTPS ingress for the webhook route only, with
signature validation and durable processing. Keep dashboards/query/admin routes
private. Continue reconciliation for missed events and uncovered settings.

No tunnel or relay SaaS is mandatory. GitHub cannot deliver to a private-only
address by itself.

## Example exploration

An organization operator should be able to:

1. See connected organization and accessible/selected repository counts.
2. Filter to active, non-archived repositories.
3. Inspect "review protection: unknown" and see the missing permission/evidence.
4. Inspect a runner group and its repository access, then follow a failed job to
   GitHub output without importing logs by default.
5. Preview a stricter review policy, export configuration, review it in a PR, and
   deploy it with an identifiable digest.

Step 5 requires the future preview/export interface; Grafana filters do not
implement policy authoring.

## Completion checks for the future installer

- Counts match the authorized selection; partial coverage is visible.
- At least one finding includes source, age, reason, and policy version.
- No monitored GitHub settings changed.
- Restart preserves history; secrets never appear in dashboard/export output.
- Removing the installation stops access and applies the configured purge policy.
- Data sources/dashboards can be recreated without clicking production settings.
- Both bundled and external component modes work without duplicate infrastructure.
- Self-monitoring exposes collection lag/failures even when reporting is degraded.

See [deployment profiles and ownership](deployment.md) and
[self-monitoring](self-monitoring.md). No k3d/Helm install commands are published
until the chart and its local profile actually exist.
