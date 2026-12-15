# Local k3d example

Demo read-only GitHub insights in Grafana. The example creates a disposable
k3d cluster with PostgreSQL, Grafana, an initial scan, and a Kubernetes
CronJob (every 30 minutes by default). It uses Helm directly; Flux is not
required to test the current checkout. This is not a production deployment.

## Run

Prerequisites: Bash, Docker, k3d, kubectl, Helm, OpenSSL, the repository's Go
toolchain, and a GitHub App installed on the organization to monitor. See
[GitHub permissions](../../docs/github-capabilities.md).

From the repository root, pass the organization, numeric App ID, private-key
**file path**, and an unused kubeconfig path. For example, with your existing
private environment file:

```sh
. .local/app.env
bash examples/k3d/up.sh \
  --org YOUR_ORG \
  --app-id "$GITHUB_APP_ID" \
  --key-file "$GITHUB_APP_KEY_PATH" \
  --kubeconfig .local/vimes-k3d/kubeconfig
```

The script does not read an environment file itself or switch your default
Kubernetes context. It puts the App key in a Secret in the local cluster,
not in the image or Helm values. It generates unique passwords and a seven-day
local PostgreSQL certificate. Grafana connects over verified TLS with a
dedicated role that can read reporting views, not base tables.
Add `--read-branch-metadata` only if the App has **Contents: read**.
It lets Vimes confirm an unprotected branch without interpreting a GitHub
404 as proof that protection is absent.

To try the long-running collector instead of the default CronJob, add
`--collector-mode serve --conditional-requests`. This creates a single-replica
Deployment that scans immediately and then follows `collection.interval`
(default 30m; use `--interval 1m` for a disposable local check). Enable
`conditionalRequests: true` in its configuration to reuse ETags with the
in-memory installation token between scans. The Deployment exposes only
private cluster health probes (`/livez`, `/readyz`, `/healthz`).

Both modes run a separate `purge-expired` CronJob hourly to apply
`storage.retention` (30 days by default). It needs PostgreSQL, not the
GitHub App key. See [retention and limits](../../docs/storage.md#retention-and-limits).

The Deployment also serves private Prometheus-format OTel metrics at `/metrics`.
To export metrics to an OTLP/HTTP receiver, add
`--otlp-endpoint https://collector.example:4318/v1/metrics`. For a receiver
requiring headers, put `Header-Name=value` lines in a local file and pass
`--otlp-headers-file FILE`; the launcher creates a Kubernetes Secret and mounts
it read-only. Do not put credentials in the endpoint or command history.

## Open the dashboard

Run the two commands printed by the launcher. The first reveals the generated
Grafana password in your terminal; the second opens a localhost port-forward.
Sign in as `admin`. The home page is the **Overview**: colored tiles for the
most important numbers, then charts. Click a tile to open its dashboard.
Every dashboard has an **Organization** selector and a **Vimes dashboards** menu.

| Dashboard                                                             | What to demo                                                                                              |
| --------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------- |
| [Overview](http://localhost:3000/d/vimes-overview)                    | One look: active repos, % confirmed protected, unknown, offline runners, job failure rate, scan age       |
| [Default branch protection](http://localhost:3000/d/vimes-compliance) | Pass, fail, unknown, and archived; findings with reasons, visible rulesets, and Actions settings          |
| [Actions and runners](http://localhost:3000/d/vimes-actions)          | Runner status and group access, sampled workflow job wait and duration, links to failed jobs on GitHub    |
| [Collection health](http://localhost:3000/d/vimes-health)             | Scan state and freshness, GitHub requests, rate limit, collector CPU/memory, database size, evidence gaps |
| [GitHub inventory](http://localhost:3000/d/vimes-github-inventory)    | App-visible repository population and history                                                             |

Choose **Last 30 days** on Actions if the organization runs workflows infrequently.
Jobs come from at most five recent runs per repository per scan, including
returned rerun attempts. These are sample timings, not fleet-wide SLOs.
No logs are copied. The branch check establishes protection presence, not
required reviews, check quality, or absence of bypass exemptions.
Colors mean the same everywhere: green is good, orange needs a look
(unknown, carried forward, sampled), red is a confirmed problem. A scan is
usually **Partial** because job history is a bounded sample; the evidence-gaps
table on Collection health says why.

Grafana also provisions a stale-scan rule (75 minutes without a published
scan at the default cadence). To deliver it, put a webhook URL in a private
file and pass `--alert-webhook-url-file FILE`. The URL is stored only in the
`alert-webhook` Secret.

## Update a running example

After changing code, dashboards, or flags, upgrade in place. The launcher
rebuilds the image, keeps the data, and runs a new initial scan.

```sh
bash examples/k3d/up.sh --upgrade --collector-mode serve \
  --org YOUR_ORG --app-id "$GITHUB_APP_ID" --key-file "$GITHUB_APP_KEY_PATH" \
  --kubeconfig .local/vimes-k3d/kubeconfig
```

If running in a remote VS Code devcontainer, forward port `3000` to your
machine from the **Ports** panel and use the local port shown there.

If CronJob startup fails, check the Job's pod using the same kubeconfig:

```sh
kubectl --kubeconfig .local/vimes-k3d/kubeconfig -n vimes get pods
kubectl --kubeconfig .local/vimes-k3d/kubeconfig -n vimes describe job/collect-initial-1
kubectl --kubeconfig .local/vimes-k3d/kubeconfig -n vimes logs job/collect-initial-1 -c migrate
kubectl --kubeconfig .local/vimes-k3d/kubeconfig -n vimes logs job/collect-initial-1 -c collect
```

In `serve` mode, inspect the Deployment and its init/collector logs:

```sh
kubectl --kubeconfig .local/vimes-k3d/kubeconfig -n vimes get pods
kubectl --kubeconfig .local/vimes-k3d/kubeconfig -n vimes logs deployment/collector -c collector
```

Treat the dashboards and any diagnostic logs as private. This example is for
a trusted local machine, not a shared Kubernetes cluster. Fresh launcher
installs use a local 1 GiB PostgreSQL PVC that survives pod replacement,
but not cluster deletion. Existing installations initialized on ephemeral
storage must not enable `persistPostgres` in place without migrating their data.

## Bring your own PostgreSQL or Grafana

These are Helm values, not options for the bundled launcher. Install into
a separate namespace; don't switch a running bundled installation
in place, because Helm would remove the bundled workloads and their data.

| Value                    | What to provide before installing                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| ------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `bundledPostgres: false` | A database owned by a non-superuser role. Supply the `inventory-database` Secret (`url`, verified TLS) and `postgres-ca` ConfigMap (`ca.crt`). CronJob mode runs `migrate` on every scan; serve mode runs it in the Deployment init container. After the first scan, run [reporting-role.sql](../../deploy/postgres/reporting-role.sql) as the owner role, which needs `CREATEROLE` (usage is in the file header). Set `reporting.host` (and `database`, `user`) and the `grafana-reporting` Secret (`password`). |
| `bundledGrafana: false`  | The chart publishes ConfigMaps for the [Grafana chart](https://github.com/grafana-community/helm-charts/tree/main/charts/grafana) sidecars: `grafana_datasource`, `grafana_alert`, and `grafana_dashboard` (folder annotation `grafana_folder: Vimes`). See the values below.                                                                                                                                                                                                                                     |

Both modes still need the `github-app` Secret (`key.pem`). Bundled Grafana
also needs `grafana-login` (`password`). For bundled PostgreSQL, see the Secret
and ConfigMap creation commands in [up.sh](up.sh).
For adopter-provided PostgreSQL, use
[separate migration and collector logins](../../docs/storage.md#separate-postgresql-roles).

Values for the community Grafana chart, verified with chart 15.0.0 and
Grafana 12.3.8 in the same namespace as bundled PostgreSQL:

```yaml
env:
  VIMES_GRAFANA_DB_HOST: postgres:5432
  VIMES_GRAFANA_DB_NAME: vimes
  VIMES_GRAFANA_DB_USER: vimes_grafana
  VIMES_GRAFANA_DB_CA_FILE: /ca/ca.crt
envValueFrom:
  VIMES_GRAFANA_DB_PASSWORD:
    secretKeyRef: { name: grafana-reporting, key: password }
extraConfigmapMounts:
  - {
      name: postgres-ca,
      configMap: postgres-ca,
      mountPath: /ca,
      readOnly: true,
    }
sidecar:
  dashboards:
    enabled: true
    folderAnnotation: grafana_folder
    provider: { foldersFromFilesStructure: true }
  datasources: { enabled: true }
  alerts: { enabled: true }
```

```sh
helm install grafana oci://ghcr.io/grafana-community/helm-charts/grafana \
  --version 15.0.0 --namespace vimes -f grafana-values.yaml
```

## Remove or start again

This deletes the example's database, Grafana state, and Kubernetes Secrets.
The original App key file is not changed. The launcher will not reuse an
existing cluster of the same name or overwrite an existing kubeconfig.

```sh
k3d cluster delete vimes-local
rm -f -- .local/vimes-k3d/kubeconfig
```

Sources checked 2026-12-15: [Grafana community Helm charts](https://grafana-community.github.io/helm-charts/),
[active branch rules](https://docs.github.com/en/rest/repos/rules),
[workflow job attempts](https://docs.github.com/en/rest/actions/workflow-jobs),
[k3d image import](https://k3d.io/stable/usage/commands/k3d_image_import/),
and [Grafana PostgreSQL provisioning](https://grafana.com/docs/grafana/latest/datasources/postgres/configure/).
