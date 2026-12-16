# Architecture

Status: accepted core design. The OPA evaluator and a read-only GitHub
inventory/snapshot CLI are early prototypes; the service components below are
not yet implemented.

The CLI can collect installed-repository inventory, teams, runners and runner
group access, repository rulesets/effective rules/legacy protection, repository
Actions permissions, and bounded recent workflow/job metadata. It emits
endpoint-level availability and completeness in JSON. The `inventory` command
can persist normalized repository facts to PostgreSQL; the broader raw snapshot
is not persisted. Neither command evaluates compliance policies, fetches job
logs, or serves dashboards. See the [storage boundary](storage.md).

## Small starting topology

```mermaid
flowchart LR
    GH[GitHub APIs] -->|bounded reconciliation| V[Vimes Go service]
    WH[GitHub webhooks] -->|optional HTTPS ingress| V
    C[Versioned config + secret references] --> V
    V -->|evidence, history, work queue| DB[(PostgreSQL)]
    DB -->|restricted reporting views| G[Grafana OSS]
    V -->|OTLP / scrape / structured stdout| O[Optional adopter telemetry pipeline]
    O --> B[Existing metrics, logs, traces backends]
```

Default deployment: one Go service, one PostgreSQL database, and optional bundled
Grafana. Reuse an adopter's Grafana/DB where suitable. No Kafka, Redis, service
mesh, operator, object store, or Collector is required for the first slice.
Deploy with Helm on Kubernetes; use k3d locally. Every supported standard
component has bundled/external modes. See [deployment](deployment.md).
Expose self-monitoring without depending solely on the reporting database;
see [self-monitoring](self-monitoring.md).

## In-process modules

| Module                      | Responsibility                                                                                                                                                 |
| --------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Configuration               | Strict versioned decoding, validation, policy compilation, config digest                                                                                       |
| GitHub client               | App tokens and pagination; conditional requests and durable quota/retry control remain future work                                                             |
| Scheduler + webhook ingress | Durable work creation, bounded payloads, signature checks                                                                                                      |
| Collection + normalization  | Capability-aware facts, source identity, observation timestamps                                                                                                |
| Policy evaluator            | Selection, evidence prerequisites, bounded evaluation, finding explanations; embedded OPA ([ADR-0011](adr/0011-select-a-policy-engine-for-github-evidence.md)) |
| Query interface             | Versioned read API, pagination, stable reporting views                                                                                                         |
| Telemetry                   | Freshness, queue age, request budget, errors, cardinality limits                                                                                               |

Use maintained Go libraries for GitHub, PostgreSQL, OTel, and policy evaluation rather than
custom cryptography, protocol clients, or a policy language. Pin and assess
dependencies with every implementation. Embedded OPA/Rego replaced the original
CEL-Go design; no second default engine.

## Reliable ingestion

1. Initial reconciliation discovers **accessible** selected resources.
2. Follow pagination links; never mark a partial sweep complete.
3. Webhooks trigger targeted refreshes; they do not prove global current state.
4. Verify HMAC over the bounded raw body before decoding; durably insert delivery
   and work before acknowledging. Deduplicate per source/install/delivery.
5. Workers claim durable jobs with leases and transactional updates. Recover
   expired leases, bound retries, and expose terminal failures.
6. Periodic reconciliation repairs missed events. GitHub does not automatically
   retry failed deliveries. Optional delivery-repair uses App-management
   credentials in a separate restricted path.

Start with serialized API requests per installation and fair scheduling between
installations. Respect retry/reset headers and secondary limits; do not "scale"
by creating credentials to evade quotas. Separate polling cadences by resource.

Delayed job events must not regress terminal state within the same attempt.
Reruns are separate attempts. Conflicting/tied timestamps require reconciliation,
not a blanket "latest arrival wins." The POC's simple phase ordering is not the
production state machine.

## Data contracts

Keep four concepts distinct:

- **Current inventory:** resource IDs, relationships, selected scope, latest facts.
- **Evidence/history:** observed/source time, source endpoint, permission/capability,
  completeness, normalized version, digest, and relevant sanitized evidence.
- **Findings:** policy/version, config digest, resource/ref, status, reason,
  evidence references, evaluation time, exception disposition.
- **Telemetry:** aggregate operational signals; not the authoritative database.

Key identity by provider host, installation/account, and immutable GitHub IDs;
names are display values. Preserve attempt IDs for Actions data. Model repository,
organization, team, runner/group/access relationship, and later service explicitly.
A GitHub Project is not automatically a deployed service.

Deletion is not inferred from an error, a partial page, or reduced permissions.
Distinguish confirmed removal, loss of access, and absence from a completed
authorized sweep. Revoke serving access promptly on uninstall; apply configured
purge policy. Historical records must not leak removed private resources.

## Query and evolution boundaries

Use versioned, read-only reporting views for Grafana and a documented REST API
with OpenAPI, pagination, evidence links, and structured errors. Grafana receives
only restricted reporting credentials, never App credentials or migration access.
No arbitrary SQL endpoint is exposed by Vimes.

One operator trust boundary initially. A source/installation key is provenance,
**not** proof of SaaS tenant isolation. Before shared SaaS, add enforced tenant
authorization, scoped credentials, database/query isolation, fairness/quotas,
deletion/export, and cross-tenant tests. Reassess direct SQL dashboards then.

Schema migrations must be versioned. Multi-replica execution requires tested
leases, idempotency, and migration coordination; adding replicas alone is unsafe.
