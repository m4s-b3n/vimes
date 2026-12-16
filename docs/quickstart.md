# Quick start

## Open the dashboards locally

Use the [k3d example](../examples/k3d/README.md) to start PostgreSQL and Grafana,
collect GitHub evidence with your App, and port-forward the dashboards. The
**Overview** dashboard opens first and shows the key numbers at a glance.
It is a disposable local example, not a production deployment.

## Run the collector without Kubernetes

Copy [vimes.yaml](../examples/configuration/vimes.yaml), set your organization,
App ID, and secret file paths, then:

```sh
go run ./cmd/vimes validate --config vimes.yaml   # offline; no secrets read
go run ./cmd/vimes migrate  --config vimes.yaml
go run ./cmd/vimes collect  --config vimes.yaml   # one scan, JSON log summary
```

Schedule `collect` (the k3d example uses a CronJob). Options are in the
[configuration contract](configuration.md).

## Explore with the prototype CLI

This repository contains an accepted architectural baseline, an
[OPA evaluator](poc.md#experiment-4-embedded-go-opa-integration), and an early
read-only GitHub inventory/snapshot CLI. Inventory history can be written to
PostgreSQL using an explicit migration command. There is no production
chart or cloud module to install yet.
The development ADR CLI is separate; see its [setup](adr/README.md#setup).

1. Read [scope](product.md) and [technology choices](evaluation.md).
2. Review [draft configuration examples](configuration.md).
3. For an authorized development App, set `GITHUB_APP_ID` and
   `GITHUB_APP_KEY_PATH` in a private environment file, then load it without
   printing its values:

   ```sh
   set -a
   . .local/app.env
   set +a
   go run ./cmd/vimes inventory --org example-org
   ```

   The command outputs repository metadata as JSON. Treat the output as
   private GitHub data and send it only to an approved location.

4. To collect the broader prototype snapshot, use
   `go run ./cmd/vimes snapshot --org example-org`. It writes JSON to stdout;
   a partial snapshot is written before the command exits non-zero. Inspect
   each endpoint's `status`, `complete`, and `error`; a 404 is not proof of
   missing protection. Workflow history is bounded to 20 runs per repository and job
   details to five runs per repository. Job logs are not fetched.
5. To persist normalized inventory (not the broader snapshot), point the CLI
   at a database URL file held in an approved secret location:

   ```sh
   export VIMES_DATABASE_URL_FILE=/run/secrets/vimes-database-url
   go run ./cmd/vimes migrate
   go run ./cmd/vimes inventory --org example-org
   ```

   External PostgreSQL connections require `sslmode=verify-full`; plaintext
   `sslmode=disable` is accepted only for loopback development. The migration
   command is an explicit one-off; do not run migrations concurrently from
   multiple replicas. Inventory writes retain normalized repository facts and
   expire older observations using a 720-hour default. See the
   [prototype storage limits](storage.md).

6. Pick one candidate organization and the questions its first dashboard must
   answer. Do not share tokens or private keys in issues.
7. Follow [milestone 1](roadmap.md#milestone-1-first-live-vertical-slice)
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
[self-monitoring](self-monitoring.md).
