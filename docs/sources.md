# Research sources

Checked 2026-12-15. These are primary upstream sources except where explicitly
noted. Live docs and default branches can change; pin versions/commits and recheck
permissions, support, licenses, and advisories at implementation time.

## GitHub

- [App installation repository API](https://docs.github.com/en/rest/apps/installations):
  accessible repository inventory and installation scope.
- [Teams API](https://docs.github.com/en/rest/teams/teams):
  visible organization teams, not a global team inventory.
- [REST rate limits](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api):
  installation budgets and secondary constraints.
- [REST best practices](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api):
  webhook preference, serialized requests, conditional requests, retry headers.
- [Webhook best practices](https://docs.github.com/en/webhooks/using-webhooks/best-practices-for-using-webhooks):
  HMAC secret, HTTPS, delivery identity, 10-second response limit.
- [Failed webhook deliveries](https://docs.github.com/en/webhooks/using-webhooks/handling-failed-webhook-deliveries):
  no automatic redelivery.
- [App manifest registration](https://docs.github.com/en/apps/sharing-github-apps/registering-a-github-app-from-a-manifest):
  registration flow, generated secrets, required user approval.
- [Permissions required for GitHub Apps](https://docs.github.com/en/rest/authentication/permissions-required-for-github-apps):
  endpoint-level accepted App permissions and alternatives.
- [Permissions required for fine-grained PATs](https://docs.github.com/en/rest/authentication/permissions-required-for-fine-grained-personal-access-tokens):
  PAT-specific permission mappings; do not assume they match App permission levels.
- [GitHub rulesets and plan availability](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/about-rulesets):
  repository and organization plan boundaries.
- [Repository rules API](https://docs.github.com/en/rest/repos/rules):
  inherited rulesets, enforcement, effective branch rules.
- [Organization rules API](https://docs.github.com/en/rest/orgs/rules):
  organization rulesets and conditions.
- [Organization ruleset management](https://docs.github.com/en/enterprise-cloud@latest/organizations/managing-organization-settings/managing-rulesets-for-repositories-in-your-organization):
  evaluate/active modes and bypass.
- [Legacy branch protection API](https://docs.github.com/en/rest/branches/branch-protection):
  separate protection surface, plan availability.
- [Self-hosted runners API](https://docs.github.com/en/rest/actions/self-hosted-runners):
  scope, status/busy, labels, metadata.
- [Runner groups API](https://docs.github.com/en/rest/actions/self-hosted-runner-groups):
  group access and permissions.
- [Workflow jobs API](https://docs.github.com/en/rest/actions/workflow-jobs):
  job metadata and short-lived log-download redirects.
- [Actions permissions API](https://docs.github.com/en/rest/actions/permissions):
  organization/repository Actions policy settings.
- [Runner monitoring](https://docs.github.com/en/actions/how-tos/manage-runners/self-hosted-runners/monitor-and-troubleshoot):
  GitHub runner status versus local diagnostics.
- [Self-hosted runner reference](https://docs.github.com/en/actions/reference/runners/self-hosted-runners):
  routing/queue behavior, ephemeral runners, and ARC.
- [go-github v93.0.0](https://github.com/google/go-github/tree/v93.0.0)
  and [ghinstallation v2.19.0](https://github.com/bradleyfalzon/ghinstallation/tree/v2.19.0):
  pinned Go REST client and GitHub App transport used by the prototype.
- [actions/checkout](https://github.com/actions/checkout/releases) and
  [actions/setup-go](https://github.com/actions/setup-go/releases): release
  references are pinned to immutable commit SHAs in the Go CI workflow.
- [GitHub artifact attestations](https://docs.github.com/en/actions/how-tos/secure-your-work/use-artifact-attestations/use-artifact-attestations)
  and [Docker BuildKit attestations](https://docs.docker.com/build/metadata/attestations/):
  digest-bound provenance signing and image-attached SBOM generation.

## Observability

- [OTel Go instrumentation](https://opentelemetry.io/docs/languages/go/instrumentation/):
  SDK instrumentation and export; verify each signal/exporter's stability.
- [OTel metrics SDK](https://opentelemetry.io/docs/specs/otel/metrics/),
  [Prometheus exporter](https://github.com/open-telemetry/opentelemetry-go-contrib/tree/main/exporters/prometheus),
  and [OTLP exporter](https://github.com/open-telemetry/opentelemetry-go/tree/main/exporters/otlp/otlpmetric/otlpmetrichttp):
  metric instruments, Prometheus scrape output, and OTLP/HTTP export. Checked
  2026-12-15 against the Go module versions selected in `go.mod`.
- [Collector internal telemetry](https://opentelemetry.io/docs/collector/internal-telemetry/):
  monitor the telemetry pipeline itself rather than treating successful startup
  as proof of delivery.
- [OTel CI/CD semantic conventions](https://opentelemetry.io/docs/specs/semconv/cicd/):
  release-candidate status at research time; not assumed stable.
- [OTel GitHub receiver readme](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/main/receiver/githubreceiver/README.md)
  and [metadata](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/main/receiver/githubreceiver/metadata.yaml):
  alpha metrics/traces, scraping and webhook tracing scope. Checked
  2026-12-15: semconv 1.43.0; every metric is `development` stability; metrics
  cover repository count, changes (pull requests), refs, and contributors;
  webhook `workflow_run`/`workflow_job` events become traces. No rulesets,
  branch protection, repository settings, runners, or runner groups. Scraper
  auth is a static bearer token; codeowners are "seeking new".
- [Prometheus naming and labels](https://prometheus.io/docs/practices/naming/):
  units and cardinality discipline; transport naming can differ from OTel.
- [Prometheus OTLP receiver](https://prometheus.io/docs/guides/opentelemetry/)
  and [rule tests](https://prometheus.io/docs/prometheus/latest/configuration/unit_testing_rules/):
  receiver flag, endpoint, metric translation, and tested alert timing.
- [Prometheus community Helm chart](https://github.com/prometheus-community/helm-charts/tree/prometheus-31.3.0/charts/prometheus):
  static targets, Alertmanager integration, and loading the shared rule file.
- [Grafana PostgreSQL datasource](https://grafana.com/docs/grafana/latest/datasources/postgres/configure/):
  bundled datasource, TLS modes, and restricted DB role requirement.
- [Grafana provisioning](https://grafana.com/docs/grafana/latest/administration/provisioning/):
  datasource/dashboard definitions as files and environment-variable
  interpolation.
- [Grafana Generic OAuth](https://grafana.com/docs/grafana/latest/setup-grafana/configure-access/configure-authentication/generic-oauth/)
  and [v13.0.0 connector source](https://github.com/grafana/grafana/blob/v13.0.0/pkg/login/social/connectors/generic_oauth.go):
  group access and version-specific ID token signature validation settings.
- [Loki cardinality](https://grafana.com/docs/loki/latest/get-started/labels/cardinality/):
  bounded index labels and structured metadata.
- [Actions exporter](https://github.com/Labbs/github-actions-exporter):
  existing narrow Actions/Prometheus alternative.

## Policy

- [OpenSSF Scorecard](https://scorecard.dev/):
  established OSS security-practice assessment, not regulatory certification.
- [OpenSSF Best Practices criteria](https://www.bestpractices.dev/en/criteria):
  project/contribution/security/release expectations.
- [CEL](https://cel.dev/) and [Kubernetes CEL usage](https://kubernetes.io/docs/reference/using-api/cel/):
  embedded expressions in declarative configuration.
- [CEL Go migration guidance](https://github.com/google/cel-go):
  compatibility repository points new projects to
  [canonical CEL Go](https://github.com/cel-expr/cel-go) / `cel.dev/cel-go`.
- [OPA/Rego](https://www.openpolicyagent.org/docs/policy-language):
  credible richer policy-engine alternative.
- [OPA integrations](https://www.openpolicyagent.org/docs/integration)
  and [policy testing](https://www.openpolicyagent.org/docs/policy-testing):
  public Go APIs and policy-native testing.
- [Kyverno ValidatingPolicy](https://kyverno.io/docs/policy-types/validating-policy/):
  CEL-based Kubernetes and arbitrary JSON evaluation, CLI/SDK/service paths.
- [OPA CNCF](https://www.cncf.io/projects/open-policy-agent-opa/) and
  [Kyverno CNCF](https://www.cncf.io/projects/kyverno/):
  both graduated; dates and scope matter for community comparisons.
- [Safe Settings](https://github.com/github-community-projects/safe-settings):
  existing configuration/enforcement project, outside Vimes' mutation scope.

## Engineering analytics

- [DORA definitions](https://dora.dev/guides/dora-metrics/):
  five metrics, service/application context, aggregation and gaming pitfalls.
- [Apache DevLake introduction](https://devlake.apache.org/docs/Overview/Introduction/)
  and [GitHub plugin](https://devlake.apache.org/docs/Plugins/github/):
  data platform, Grafana, integrations, documented GitHub metrics and configuration.
  These pages were marked "Next"; validate a pinned released version separately.

## Deployment and storage

- [Helm](https://helm.sh/docs/):
  chart deployment and declarative release configuration.
- [Argo CD Application specification](https://argo-cd.readthedocs.io/en/stable/user-guide/application-specification/):
  Git paths and Helm file parameters. The
  [v3.6.7 renderer](https://github.com/argoproj/argo-cd/blob/v3.6.7/reposerver/repository/repository.go)
  resolves file parameters relative to the chart within the checkout.
- [External Secrets Operator API](https://external-secrets.io/latest/api/externalsecret/):
  explicit key mappings to existing Kubernetes Secret contracts.
- [k3d](https://k3d.io/stable/):
  local k3s clusters in Docker; not a production HA guarantee.
- [Actions Runner Controller](https://docs.github.com/en/actions/concepts/runners/actions-runner-controller):
  Kubernetes-based runner orchestration, not a Vimes dependency.
- [PostgreSQL license](https://www.postgresql.org/about/licence/):
  open-source database license.
- [pgx v5.13.0](https://github.com/jackc/pgx/tree/v5.13.0) and its
  [`database/sql` adapter](https://pkg.go.dev/github.com/jackc/pgx/v5/stdlib):
  PostgreSQL driver used by the inventory store.
- [Goose v3.30.2](https://github.com/pressly/goose/tree/v3.30.2):
  embedded, versioned SQL migrations.
- [Azure Container Apps scaling](https://learn.microsoft.com/en-us/azure/container-apps/scale-app):
  replicas, scale-to-zero, triggers, and billing boundaries.
- [Azure PostgreSQL pricing](https://azure.microsoft.com/en-us/pricing/details/postgresql/flexible-server/):
  SKU/region-dependent pricing; not a fixed deployment quote.
- [OpenTofu FAQ](https://opentofu.org/faq/):
  project position and Terraform compatibility/licensing context. This is
  OpenTofu's own account, not a neutral guarantee of future compatibility.

## Architecture records and development tooling

- [Trivy v0.74 configuration](https://trivy.dev/docs/v0.74/guide/references/configuration/config-file/)
  and [filtering](https://trivy.dev/docs/v0.74/guide/configuration/filtering/):
  config-file options, explicit YAML ignore-file selection, and path-scoped
  `.trivyignore.yaml` exceptions. Checked 2026-12-16.
- [MADR](https://adr.github.io/madr/) and
  [MADR 4.0.0](https://github.com/adr/madr/releases/tag/4.0.0):
  established Markdown decision framework; concise sections selected as needed.
- [adrs 0.13.1](https://github.com/joshrotenberg/adrs/releases/tag/v0.13.1)
  and [tagged configuration reference](https://github.com/joshrotenberg/adrs/blob/v0.13.1/book/src/configuration.md):
  directory management, MADR templates, status/supersession, TOC, and doctor.
- [GitHub-release devcontainer feature](https://github.com/devcontainers-extra/features/tree/main/src/gh-release):
  installs the pinned prebuilt CLI, with no product Rust dependency.

## Licensing

- [Open Source Definition](https://opensource.org/osd):
  redistribution and no discrimination by field of endeavor.
- [GNU's AGPL explanation](https://www.gnu.org/licenses/why-affero-gpl.en.html):
  modified network-served program source obligations.
- [Grafana licensing](https://grafana.com/licensing/):
  upstream Grafana/Loki/Tempo licensing.
- [Repository license](../LICENSE): current terms; not modified by the proposal.

## Unknowns, not established facts

One Free-plan organization is available only as a development pilot; its
observations do not establish general plan or enterprise behavior. Target scale,
monthly budget, region/currency, incident source, and customer authorization
model remain unknown. Do not replace these with market averages or claim
production support based on synthetic or single-organization evidence. Each has
an explicit gate in the [roadmap](roadmap.md).
