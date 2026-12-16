# Deployment and infrastructure ownership

Status: accepted design, **no production chart or supported infrastructure
matrix yet**. Try the disposable [k3d example](../examples/k3d/README.md).
See [ADR-0006](adr/0006-deploy-on-kubernetes-with-helm-and-k3d.md)
and [ADR-0010](adr/0010-support-bundled-and-external-standard-components.md).

## Kubernetes-first

Use Helm on an existing conformant Kubernetes cluster. Provide a versioned k3d
configuration for local development/test and use the same chart there.
Integrate with an adopter's Argo CD or Flux; neither is mandatory.
For an existing Argo CD installation, see the
[GitOps pilot profile](../examples/gitops/argocd/README.md).

Go/PostgreSQL/policy evaluation do not technically require Kubernetes. This is
an explicit product deployment choice, not a language requirement or a claim that
most teams already run clusters. Kubernetes improves alignment with the target
platform audience but adds entry cost for others.

k3d runs k3s in Docker; it is not the production HA reference. Do not create a
dedicated Azure Kubernetes Service cluster, install ARC, or add an operator
automatically.
Vimes can monitor runners that are not hosted on Kubernetes.

## Per-component modes

| Component                  | Vimes-deployed (`bundled`)                                                    | Adopter-provided (`external`)                                         |
| -------------------------- | ----------------------------------------------------------------------------- | --------------------------------------------------------------------- |
| PostgreSQL, required       | Maintained upstream deployment; persistent data and explicit backup ownership | Compatible endpoint, database, TLS, and secret references             |
| Grafana                    | Provision an OSS instance and versioned dashboards/datasources                | Provision/export into an existing authorized instance                 |
| Metrics backend, optional  | Supported small self-monitoring profile                                       | Existing Prometheus-compatible scraping/query path                    |
| OTel Collector, optional   | Supported Collector configuration/deployment                                  | Existing compatible OTLP receiver and routing                         |
| Log backend/archive, later | One supported deployable backend/profile at a time                            | Tested backend endpoints, credentials, lifecycle, and export settings |

This is a release contract, not a promise that all rows are available now.
Choose maintained upstream packaging/providers in the implementation PR; do not
reimplement their operators/charts. Every released standard-service integration
must have both modes. Optional components may also be `disabled` where valid.

Vimes' embedded policy library is not a separate service needing a bundled/external
mode. If a standalone policy service is later supported, it must follow this
same ownership contract. Do not offer remote evaluation just to add a mode.

## Configuration and validation

Draft Helm-values shape, **not a usable chart schema**:

```yaml
postgresql:
  mode: external
  external:
    host: postgres.example.internal
    port: 5432
    database: vimes
    tls:
      mode: verify-full
      caSecretRef:
        name: postgres-ca
        key: ca.crt
    credentialsSecretRef:
      name: vimes-postgresql
grafana:
  mode: external
monitoring:
  metricsBackend:
    mode: external
  collector:
    mode: disabled
```

Required fields/Secret key names and external provisioning methods must be
specified by the released schema. Reject contradictory modes, incomplete
endpoints, embedded credentials, and unsupported versions before activation.
External Grafana does not imply a username or token may be stored in Git.

## Operational ownership

- External mode creates no duplicate service, storage, CRD, or provider account.
  Do not auto-discover and take ownership of an existing installation.
- Use separate Vimes runtime, migration, and dashboard DB privileges. Connecting
  to an external DB does not grant infrastructure administration rights.
- Bundle-mode data is persistent; uninstall must not silently delete it.
- Document which party manages upgrades, backups, restore, credentials, TLS,
  retention, provisioning, and availability per component.
- Switching modes is a deliberate data/provisioning migration, not a Helm toggle
  that silently moves data or deletes old storage.
- External endpoints must retain private networking and least-privilege access.
  Test Grafana/reporting authorization for the whole deployment audience.

## Acceptance tests

See the [pilot compatibility matrix](release.md#pilot-builds-and-compatibility)
for tested versions. Render both modes and assert external mode produces no component workload,
Service, PVC, or operator. Test mixed modes (external DB + bundled Grafana),
restart/upgrade, failed external connectivity, credential rotation, data
preservation, and identical dashboard/config contracts. Publish a tested version
matrix; do not claim universal managed-provider compatibility.
