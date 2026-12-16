# Operations and sizing

Status: operational requirements and planning models, not tested runbooks for a
released product. See [roadmap](roadmap.md) for release gates.

## Deployment profiles

| Profile                      | Components                                                 | Intended use / limitation                                                                |
| ---------------------------- | ---------------------------------------------------------- | ---------------------------------------------------------------------------------------- |
| Local development/test       | k3d + Vimes Helm chart; small bundled dependencies         | Reproducible local path; not a production HA reference                                   |
| Self-hosted Kubernetes       | Vimes chart + bundled/external standard components         | Existing cluster or explicitly operated lightweight Kubernetes; backups required         |
| Existing enterprise platform | Vimes chart + external DB/Grafana/telemetry                | Reuse adopter ingress, secrets, and GitOps; no duplicate services                        |
| Cloud, future                | Same chart on an existing or deliberately selected cluster | Region/workload quote required; no dedicated Azure Kubernetes Service cluster by default |
| Shared SaaS, later           | Tenant-aware control/data plane                            | Blocked on authorization, isolation, quotas, recovery, and legal gates                   |

Do not install Argo CD/Flux, a database operator, or a whole monitoring stack just
to run Vimes. Do not scale a polling scheduler to zero without another wake-up
mechanism. One durable work queue initially lives in PostgreSQL.
See [deployment](deployment.md) for ownership, external-mode validation,
uninstall/data preservation, and both-mode release tests.

## Security boundaries

- Use GitHub Apps with minimal enabled-module permissions and short-lived tokens.
  Keep the private key in mounted secret storage; never put it in config exports.
- Separate DB migration, runtime, and Grafana reporting roles. Grafana gets
  `SELECT` on explicit reporting views only, not base evidence, secrets, or DDL.
  A datasource is accessible to its authorized users beyond the visible panels.
- Keep query/admin routes and dashboards authenticated and private. Use existing
  OIDC/SSO infrastructure where available; no custom identity provider.
  Follow the [reporting access profile](reporting-access.md) and review the
  [pilot threat model](threat-model.md).
- Treat all collected data as private unless deliberately published. The
  deployment audience can see the entire configured scope; GitHub per-user ACL
  inheritance is not implemented.
- Separate webhook ingress; verify HMAC, bound bodies/rates, deduplicate, and
  persist work before a 2xx. Do not log request bodies by default.
- Validate outbound destinations/redirects, use TLS verification, bound response
  size and time, and never leak tokens through log-download redirects.
- Use non-root containers, read-only root filesystems where possible, dropped
  capabilities, resource limits, and least-privilege network access.
- No telemetry phone-home or hosted AI by default. Private payloads must not be
  used in fixtures, issue attachments, external research, or model prompts.
- Before release: automated dependency review, Go vulnerability checks, secret
  scanning, pinned CI/image dependencies, SBOM, and signed/provenanced artifacts.

These are design controls to implement and test, not a completed security audit.

## Log sources and defaults

| Data                        | Proposed default                           | Optional extension                                                                   |
| --------------------------- | ------------------------------------------ | ------------------------------------------------------------------------------------ |
| Vimes operational logs      | Structured stdout, bounded/redacted fields | Existing OTel Collector/agent routes to operator backend                             |
| Actions job output          | Metadata + GitHub deep links               | Explicit allowlist, byte/download budget, short retention, controlled search/archive |
| Runner host/diagnostic logs | Not collected by GitHub API integration    | Operator-managed host agent/ARC integration                                          |
| GitHub audit events         | Not in first release                       | Dedicated plan/permission-aware ingestion module                                     |

Job output can contain credentials and personal information despite upstream
masking. Redaction reduces risk; it is not a guarantee. Never archive output
silently. Define access, region, encryption, lifecycle, deletion, and cost caps
before enabling it. S3/Blob archive and Loki/Log Analytics search are different
needs; avoid storing every log in multiple paid backends.

## Capacity and API budget

There is no evidence for a universal "typical organization size." Use explicit
scenarios until pilots establish a workload.

Illustration: four requests per repository per sweep, every 15 minutes, all
returning changed data and excluding pagination/details/job APIs:

| Repositories | Requests/hour | Policy series if exported per repository x 10 policies x 5 statuses |
| ------------ | ------------- | ------------------------------------------------------------------- |
| 100          | 1,600         | 5,000                                                               |
| 1,000        | 16,000        | 50,000                                                              |
| 10,000       | 160,000       | 500,000                                                             |

These are arithmetic models, **not benchmarks or a complete request estimate**.
A GitHub App installation starts at 5,000 requests/hour; eligible Enterprise
Cloud installations get 15,000; other eligible installations scale up to 12,500.
Actual response headers are authoritative. Secondary limits still apply.

Budget per module:

```text
requests/hour = sum(pages and detail requests per sweep * sweeps/hour)
              + event-triggered refreshes + job/log requests + bounded retries
```

Use conditional requests where supported: authenticated unchanged `304` responses
do not count against the primary limit, but do not assume unlimited polling.
Use event-assisted refresh, longer settings cadences, jitter, cached stable
relationships, and quota headroom. Degrade freshness visibly instead of hiding
errors or claiming real-time data.

Keep per-repository and per-finding history in SQL. Operational metric dimensions
should be bounded (module, outcome, status class). Never use commit SHA, job ID,
URL, message, or arbitrary runner labels as default metric labels. Opt-in
organization/repository dimensions need series budgets. Loki high-cardinality
attributes belong in structured metadata, not index labels.

## Cost model

```text
monthly cost = compute + database/storage/IO + backup retention
             + log/trace ingestion and retention + object operations + egress
             + managed dashboards/monitoring + operational effort
```

Example lower-bound log model: 1,000 jobs/day x 1 MiB/job x 30 days is about
29.3 GiB/month of uncompressed payload before indices, retries, or replicas.
That is an assumption, not measured customer usage.

Azure prices depend on region, currency, SKU, HA, retention, and negotiated
rates; [pricing](sources.md#deployment-and-storage) is not a workload quote.
Do not claim a dollar/month figure yet. First benchmark compute/storage growth,
then compare an existing cluster, lightweight Kubernetes on a small host, and
managed Kubernetes/database services in one selected region. Require explicit
budget approval before creating resources.

## Health, recovery, and upgrades

Publish queue age/depth, failed work, per-module last-success age, coverage,
quota remaining/reset, config digest/error, DB connectivity, and retention
failures. Liveness is process health; readiness depends on serving safely.
A healthy HTTP process does not imply fresh GitHub data.
The [self-monitoring contract](self-monitoring.md) includes standard
instrumentation, bundled/external integration, alert rules as code, exporter
failure behavior, and an external availability/dead-man check.

| Situation                 | Required operator behavior                                                                 |
| ------------------------- | ------------------------------------------------------------------------------------------ |
| Denied/expired credential | Visible capability/auth failure; explain missing access; rotate/re-authorize               |
| Rate limited              | Respect reset/retry headers; pause affected work; show stale age                           |
| Webhook outage            | Inspect durable backlog/delivery failures; reconcile; identify unrecoverable upstream gaps |
| Database full/unavailable | Stop acknowledging undurable work; alert; recover space/service                            |
| Bad configuration         | Reject atomically; retain last valid version with explicit error/drift indication          |
| Upgrade failure           | Versioned migrations, tested backup/restore, documented compatibility/rollback boundary    |

### PostgreSQL recovery

Back up before upgrading. Keep declarative config, the previous image/chart
references, and recoverable secret references separately from the database
archive. Repeat the restore drill on a disposable database before upgrading
the live instance.

Using PostgreSQL client connection services with verified TLS and credentials
provided separately, take a logical backup and restore it into an **empty**
database. Run from a private directory on encrypted storage:

```sh
umask 077
pg_dump --dbname=service=vimes-primary --format=custom \
  --exclude-table-data=public.github_response_cache --file=vimes.dump
pg_restore --dbname=service=vimes-recovery --exit-on-error --single-transaction \
  --no-owner --no-acl vimes.dump
vimes migrate --config recovery.yaml
```

The conditional response cache can be rebuilt; the first scan may make more
billable API requests. Use the same image as the backup before testing a
newer migration. Reapply [reporting-role.sql](../deploy/postgres/reporting-role.sql),
verify the latest scan and findings, and confirm Grafana can read the reporting
views but not base tables. Point Vimes and Grafana at the recovered database
only after these checks pass. Pause collection before taking a cutover backup
to avoid losing observations written after the snapshot.

If a migration fails, preserve logs and the original database. Do not rely on
Helm rollback to reverse schema changes. Recover into a fresh database and
switch to it with a compatible image; keep the original until recovery is
verified. No cross-version downgrade is supported by this runbook.

**Drill (2026-12-15):** restored a synthetic collection on PostgreSQL 17 in an
isolated container. The collection remained `partial` in the reporting view,
and Goose recognized schema version 6 with nothing to rerun. This was not a
production failover, reporting-role, or recovery-time test.

Collection retention does not affect backups or exports. Give those copies
their own access controls and expiration. Choose recovery and freshness
targets with the adopter; none is promised today. See the PostgreSQL
[backup](https://www.postgresql.org/docs/17/app-pgdump.html) and
[restore](https://www.postgresql.org/docs/17/app-pgrestore.html) references.

### Retention job

Monitor the `purge-expired` CronJob separately from collection. A failed Job
leaves the deletion transaction uncommitted. Check its pod logs, restore
database connectivity or apply pending migrations, and let the next run
catch up. To run it sooner, after checking the namespace, organization, and
configured retention:

```sh
kubectl -n vimes create job vimes-purge-manual --from=cronjob/purge-expired
kubectl -n vimes wait --for=condition=complete job/vimes-purge-manual --timeout=120s
kubectl -n vimes logs job/vimes-purge-manual
```

The command deletes expired rows; it is not a dry run. See the
[retention limits](storage.md#retention-and-limits) before changing the cutoff.
