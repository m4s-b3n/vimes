# Local k3d example

Run one read-only GitHub inventory scan and view it in Grafana. The example
creates a disposable k3d cluster with PostgreSQL, a one-shot Vimes Job, and
Grafana. It uses Helm directly; Flux is not required to test the current
checkout. There is no scheduled collection or production deployment here.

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
local PostgreSQL certificate. Grafana connects over verified TLS using a
dedicated reporting role that can read the two inventory views.

## Open the dashboard

Run the two commands printed by the launcher. The first reveals the generated
Grafana password in your terminal; the second opens a localhost port-forward.
Open [Vimes GitHub inventory](http://localhost:3000/d/vimes-github-inventory),
sign in as `admin`, and select your organization. The repository count covers
only repositories accessible to the App installation. Runner, settings,
compliance, and DORA dashboards are not included.

If running in a remote VS Code devcontainer, forward port `3000` to your
machine from the **Ports** panel and use the local port shown there.

If startup fails, check the Job's pod using the same kubeconfig:

```sh
kubectl --kubeconfig .local/vimes-k3d/kubeconfig -n vimes get pods
kubectl --kubeconfig .local/vimes-k3d/kubeconfig -n vimes describe job/inventory
kubectl --kubeconfig .local/vimes-k3d/kubeconfig -n vimes logs job/inventory -c migrate
kubectl --kubeconfig .local/vimes-k3d/kubeconfig -n vimes logs job/inventory -c inventory
```

Treat inventory logs as private: they contain repository metadata. This example
is for a trusted local machine, not a shared Kubernetes cluster.

## Remove or start again

This deletes the example's database, Grafana state, and Kubernetes Secrets.
The original App key file is not changed. The launcher will not reuse an
existing cluster of the same name or overwrite an existing kubeconfig.

```sh
k3d cluster delete vimes-local
rm -f -- .local/vimes-k3d/kubeconfig
```

The launcher and dashboard were tested end to end on a fresh k3d cluster with
a live GitHub App installation. All five panels returned data through Grafana,
and the reporting role could read the views but not the underlying tables.
See [k3d image import](https://k3d.io/stable/usage/commands/k3d_image_import/)
and [Grafana PostgreSQL provisioning](https://grafana.com/docs/grafana/latest/datasources/postgres/configure/)
for the upstream interfaces (checked 2026-12-15).
