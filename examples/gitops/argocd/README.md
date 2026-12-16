# Vimes on an existing Argo CD installation

This pilot profile uses the same Helm chart as k3d, with existing PostgreSQL
and Grafana. It installs no GitOps controller, ingress, database, or dashboard
server. Use a separate namespace and a fresh database; don't take over a
running Helm release with this example.

Verified on a disposable k3d cluster with Argo CD 3.6.7: sync from a pinned Git
commit created the collector, retention job, and the five dashboard files,
without creating PostgreSQL, Grafana, or a volume. This was a manifest sync
test, not a second live GitHub App deployment.

1. Create namespace `vimes`. Apply [project.yaml](project.yaml) or use an
   existing project that permits the reviewed source repository and that
   destination only. The example project permits only the namespaced
   resources the profile creates.
2. Provide the migration and runtime database Secrets,
   `github-app` (`key.pem`), and `postgres-ca` (`ca.crt`) in that namespace.
   Use verified TLS for both database URLs. Follow the
   [role setup](../../../docs/storage.md#separate-postgresql-roles) and the
   [Grafana sidecar settings](../../k3d/README.md#bring-your-own-postgresql-or-grafana).
3. Build the image from the same commit using the [local example's build recipe](../../k3d/up.sh).
   Publish it to your trusted registry and record its digest. There is no
   published Vimes image yet. Supply image-pull credentials through your cluster
   if required.
4. Copy [application.yaml](application.yaml) to your GitOps repository. Set the
   project, namespace, Git revision, GitHub organization, numeric App ID, and
   image digest. The file parameters resolve inside the chart's Git checkout;
   they reuse the exact same dashboard files as the local example.
5. Apply the Application using your existing Argo CD workflow. Review the
   rendered manifests and sync without prune. Verify the `collector` Deployment
   is ready and the `purge-expired` CronJob exists. Sign in to Grafana and check
   **Collection health**.

Upgrades change the chart commit and image digest together. Back up PostgreSQL
and rehearse migrations first. Argo CD does not own the precreated database,
namespace, or secrets. Removing the Application without cascading does not
delete its resources; follow your cluster's decommissioning runbook to stop
collection. Do not expect a Git rollback to undo schema migrations.

## Optional: existing External Secrets Operator

Use [github-app-secret.yaml](github-app-secret.yaml) as an example alongside
the Application, not in place of its secret prerequisites. Supply an
authorized namespaced `SecretStore` and adjust the provider key. Wait for
`ExternalSecret/vimes-github-app` to be `Ready` before syncing the Application.
Use the same explicit-key mapping for the database and Grafana passwords if
needed. Never commit resolved Secret values or the GitHub App key.

After App key rotation, recreate the collector pod to load the new key; the
running collector retains the signing key in memory. Confirm a fresh scan
before revoking the old key. Kubernetes Jobs started after Secret sync use the
new file. The chart doesn't install or require External Secrets Operator.

The mapping was tested with External Secrets Operator 2.15.0's fake provider;
verify authentication and rotation with your actual secret store.
