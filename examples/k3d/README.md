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

## Open the dashboard

Run the two commands printed by the launcher. The first reveals the generated
Grafana password in your terminal; the second opens a localhost port-forward.
Sign in as `admin`. The dashboards have a **Vimes dashboards** menu:

| Dashboard | What to demo |
| --- | --- |
| [Default branch protection](http://localhost:3000/d/vimes-compliance) | Pass, fail, unknown, and archived; findings with reasons, visible rulesets, and Actions settings |
| [Actions and runners](http://localhost:3000/d/vimes-actions) | Runner status and group access, sampled workflow job wait and duration, links to failed jobs on GitHub |
| [Collection health](http://localhost:3000/d/vimes-health) | Scan freshness, GitHub request usage, and evidence gaps |
| [GitHub inventory](http://localhost:3000/d/vimes-github-inventory) | App-visible repository population and history |

Choose **Last 30 days** on Actions if the organization runs workflows infrequently.
Jobs come from at most five recent runs per repository per scan, including
returned rerun attempts. These are sample timings, not fleet-wide SLOs.
No logs are copied. The branch check establishes protection presence, not
required reviews, check quality, or absence of bypass exemptions.
Grafana also provisions a stale-scan rule (75 minutes without a published
scan at the default cadence). The local example does not configure a
notification destination.

If running in a remote VS Code devcontainer, forward port `3000` to your
machine from the **Ports** panel and use the local port shown there.

If startup fails, check the Job's pod using the same kubeconfig:

```sh
kubectl --kubeconfig .local/vimes-k3d/kubeconfig -n vimes get pods
kubectl --kubeconfig .local/vimes-k3d/kubeconfig -n vimes describe job/collect-initial-1
kubectl --kubeconfig .local/vimes-k3d/kubeconfig -n vimes logs job/collect-initial-1 -c migrate
kubectl --kubeconfig .local/vimes-k3d/kubeconfig -n vimes logs job/collect-initial-1 -c inventory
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

| Value | What to provide before installing |
| --- | --- |
| `bundledPostgres: false` | Run `vimes migrate --database-url-file FILE` against your database. Supply the `inventory-database` Secret (`url`) with a verified TLS writer URL and `postgres-ca` ConfigMap (`ca.crt`). If using bundled Grafana, set `reporting.host`, `reporting.database`, and `reporting.user`, supply its `grafana-reporting` Secret (`password`), and grant that role `SELECT` on the reporting views only. |
| `bundledGrafana: false` | Install the repository's [Grafana provisioning](../../deploy/grafana/provisioning) and [dashboard JSON](../../deploy/grafana/dashboards) in your Grafana. Use a reporting role and a verified TLS connection that can reach PostgreSQL. |

Both modes still need a `github-app` Secret (`id`, `key.pem`). Bundled Grafana
also needs `grafana-login` (`password`). For bundled PostgreSQL, see the Secret
and ConfigMap creation commands in [up.sh](up.sh).

## Remove or start again

This deletes the example's database, Grafana state, and Kubernetes Secrets.
The original App key file is not changed. The launcher will not reuse an
existing cluster of the same name or overwrite an existing kubeconfig.

```sh
k3d cluster delete vimes-local
rm -f -- .local/vimes-k3d/kubeconfig
```

Sources checked 2026-12-15: [active branch rules](https://docs.github.com/en/rest/repos/rules),
[workflow job attempts](https://docs.github.com/en/rest/actions/workflow-jobs),
[k3d image import](https://k3d.io/stable/usage/commands/k3d_image_import/),
and [Grafana PostgreSQL provisioning](https://grafana.com/docs/grafana/latest/datasources/postgres/configure/).
