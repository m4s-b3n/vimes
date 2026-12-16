# Pilot threat model

Scope: one Vimes deployment for one trusted reporting audience. GitHub App
polling, PostgreSQL, Grafana, the operator network, and optional OTLP are in
scope. Webhook ingress, SaaS multi-tenancy, and repository-level user
authorization are not implemented.

```mermaid
flowchart LR
    GH[GitHub API] <-->|App token over HTTPS| V[Vimes collector]
    S[Secret store] -->|App key and DB URL| V
    V -->|Evidence and optional response cache| DB[(PostgreSQL)]
    DB -->|Reporting views only| G[Private Grafana]
    U[Authorized viewer] -->|Grafana authentication| G
    V -->|Aggregate metrics| M[Private monitoring]
```

| Boundary                       | Risk                                                                       | Controls and remaining work                                                                                                                                                                                                                          |
| ------------------------------ | -------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| App key and installation token | Leaked credentials give access to private GitHub data                      | Mount the key and scope installation permissions; reuse short-lived tokens only in memory. Give the production App read-only access. Recreate pods after rotation and verify freshness before revocation.                                            |
| GitHub API to evidence         | Incomplete, unavailable, or stale data is mistaken for compliance          | Bound requests and deadlines; distinguish unknown, deferred, and confirmed results. Review apparent failures with their evidence and age. Report only App-visible resources.                                                                         |
| Collector to PostgreSQL        | Database credential exposes writable evidence and cached payloads          | Require verified TLS and a dedicated DB. Use [separate roles](storage.md#separate-postgresql-roles) with adopter-provided PostgreSQL. The local bundle uses a shared role and is for trusted labs only. Keep backups off the cluster and time-bound. |
| Grafana to PostgreSQL          | A viewer queries beyond provisioned panels                                 | Grant reporting views only; use a private [reporting audience](reporting-access.md). No tenant isolation; never use the same deployment for mutually untrusted viewers.                                                                              |
| Config and image delivery      | Untrusted changes alter policy or introduce code into the collector        | Review Git changes, pin image digests, protect deployment credentials, and restrict reconciliation scope. A reviewed policy bundle is trusted configuration, not a sandbox for hostile tenants.                                                      |
| Collector to monitoring        | An exposed scrape receiver or untrusted destination leaks operational data | Keep services private and authorize scrapers; use TLS and header references for remote OTLP. Do not put organization or repository names in default labels. Use an independent health check for exporter failure or loss.                            |

**Operator trust:** anyone who can edit pods, read Secrets, administer the
database, or change Grafana provisioning can affect confidentiality or
integrity. Apply namespace and DB privileges, Pod Security and network
policy according to local standards. Plain `ClusterIP` is not network
authorization. Treat policy overrides and Grafana alert destinations as
privileged changes.

**Data lifecycle:** conditional response caching is optional and its table
is private. The purge job bounds observation retention on a best-effort
basis, not backup, export, or per-fact lineage. Rotate compromised credentials
and revoke access at the relevant identity provider; App uninstall does not
erase previously stored data. See [retention limits](storage.md#retention-and-limits)
and [recovery](operations.md#postgresql-recovery).
