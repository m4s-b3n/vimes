# Self-monitoring

Status: foundational collection metrics are implemented; the broader operational
contract below remains incomplete.
See [ADR-0009](adr/0009-include-self-monitoring.md).

## Implemented collection telemetry

The `serve` collector exposes Prometheus-format metrics at `/metrics` and can
optionally export the same OTel metrics over OTLP/HTTP. The chart keeps its
ClusterIP service private; it is not an authenticated public API. See the
[configuration contract](configuration.md#long-running-collector-mode) for
endpoint and mounted-header configuration.

| Metric family                                       | Dimensions                            |
| --------------------------------------------------- | ------------------------------------- |
| Collection attempts and duration                    | success/failure outcome               |
| GitHub request count per successful sweep           | none                                  |
| Observed repository count                           | none                                  |
| Current compliance findings                         | control ID and bounded finding status |
| Sampled Actions jobs and duration                   | bounded job conclusion                |
| Last successful collection timestamp                | none                                  |
| Consecutive unsuccessful OTLP exports, when enabled | none                                  |

Repository names, job IDs, URLs, and arbitrary messages are not metric
dimensions. Metrics are aggregates of the latest published report, not a
replacement for PostgreSQL evidence. `go test ./internal/telemetry` exercises
Prometheus exposition, OTLP headers, and recovery after a rejected export.
On 2026-12-15, a synthetic report sent by the Vimes exporter to a disposable
Prometheus 3.17.0 OTLP receiver was queryable as
`vimes_repository_observed{job="vimes"} == 3`.

Not implemented yet: process/Go runtime and database metrics, quota/reset
signals, a bundled OTel Collector, or telemetry dashboards. Keep the
existing health endpoints and structured logs available if an exporter is
unavailable.

### Integrate with Prometheus

For pull-only collection, scrape `collector.vimes.svc:8080/metrics` from an
authorized Prometheus instance. Use the actual namespace of the Helm release.
No receiver flag or OTLP configuration is needed.

For a **single-deployment, private lab**, enable Prometheus'
[OTLP receiver](https://prometheus.io/docs/guides/opentelemetry/) with
`--web.enable-otlp-receiver` and set `telemetry.otlpEndpoint` to the full
`http://prometheus.monitoring.svc:9090/api/v1/otlp/v1/metrics` URL. For an
adopter-provided protected receiver, use verified HTTPS and mounted
authentication headers. Do not expose an unauthenticated receiver publicly.
If combining installations, use an adopter-provided telemetry pipeline that
adds distinct installation identity before ingestion.

The [export failure rule](../deploy/prometheus/alerts.yaml) needs an
**independent scrape**, even when ordinary metrics are pushed. Stage the rule
file in Prometheus and merge this fragment into its configuration:

```yaml
rule_files:
  - /etc/prometheus/rules/vimes.yaml
scrape_configs:
  - job_name: vimes-otlp-health
    static_configs:
      - targets: [collector.vimes.svc:8080]
    metric_relabel_configs:
      - source_labels: [__name__]
        regex: vimes_telemetry_otlp_export_consecutive_failures
        action: keep
```

The metric resets after an accepted export. The rule warns once at least
three consecutive failures persist for a minute; it does not detect a
scrape outage. Alert on target availability separately and use an independent
monitor if the primary metrics backend itself can be lost. Validate rule
firing and resolution with:

```sh
promtool test rules deploy/prometheus/testdata/alerts.test.yaml
```

### Optional bundled monitoring

For a collector deployed as `serve` in namespace `vimes`, install the upstream
Prometheus and Alertmanager chart with the
[small lab profile](../examples/monitoring/prometheus-values.yaml):

```sh
helm upgrade --install vimes-monitoring \
  oci://ghcr.io/prometheus-community/charts/prometheus --version 31.3.0 \
  --namespace monitoring --create-namespace \
  -f examples/monitoring/prometheus-values.yaml \
  --set-file 'ruleFiles.vimes\.yaml=deploy/prometheus/alerts.yaml'
```

This installs no exporters, CRDs, cluster discovery, or public endpoints.
It scrapes Vimes directly and does not enable an OTLP receiver. Keep this
scrape when Vimes pushes to a different OTLP backend. Before inviting users
or relying on alerts, configure Alertmanager routing to your own notification
receiver. This disposable profile has ephemeral storage; configure persistence,
resources, network access, and notification secrets in the adopter's values
for longer-running deployments. Use the existing-backend integration above
instead when Prometheus is already available.

On k3d, chart 31.3.0 with Prometheus 3.17.0 and Alertmanager 0.35.1 scraped a
synthetic failure signal and delivered firing and resolved webhooks to a local
receiver. This tests the notification path, not an adopter's on-call receiver.

## Questions operators must be able to answer

| Area             | Required signal                                                                         |
| ---------------- | --------------------------------------------------------------------------------------- |
| GitHub ingestion | Last successful collection, age/completeness by module, API errors and quota/reset      |
| Durable work     | Queue depth, oldest work age, retries, terminal failures, expired leases                |
| Policy/config    | Evaluation duration/errors, active bundle digest, activation failures, unknown coverage |
| Runtime/API      | Request rate/errors/latency, process CPU/memory, restarts, goroutines                   |
| Database         | Connectivity, query latency/errors, pool saturation, migration/retention failures       |
| Telemetry        | Export errors, dropped data, backlog where provided by the SDK/Collector                |
| Dependencies     | Health/version/capacity from their supported exporters or existing operator monitoring  |

Do not duplicate PostgreSQL/Grafana/Collector instrumentation with a new Vimes
agent. Reuse component-native metrics or maintained integrations, with scoped
credentials and cardinality budgets.

## Standard interfaces

- Instrument Go with OTel and expose a protected Prometheus-compatible scrape
  endpoint for operational metrics.
- Support explicit optional OTLP export and structured operational logs.
- Publish liveness, readiness, and data-freshness semantics separately.
  Upstream rate limiting should make data stale/partial, not trigger restart loops.
- Ship versioned Grafana self-monitoring dashboards and alert rules as code.
- Use standard scrape configuration; add ServiceMonitor/PrometheusRule resources
  only when their CRDs are present and the adopter explicitly enables them.
- Collector/backend deployment is optional. Diagnostics must remain available
  through local endpoints/logs if the export destination is down.

Use one instrumentation source per signal/export path and document metric name,
unit, dimensions, and stability. Do not double-count dual-exported metrics.
Default dimensions must not contain repository names, runner labels, job IDs,
tokens, raw URLs, or arbitrary error messages.

## Alerting and failure boundaries

Initial rules should cover stale/incomplete collection, a growing/aged backlog,
quota exhaustion, repeated authorization errors, DB unavailability, rejected
config, retention failure, and sustained telemetry loss.

Thresholds are configuration-as-code and must be set from measured workload and
freshness objectives. No universal production thresholds are promised yet.
Avoid paging on intentional disabled modules, low-traffic idle periods, or
planned maintenance.

Self-monitoring cannot prove its own continued existence:

- Keep at least one external availability/dead-man check and test notifications.
- Do not rely on the same failed PostgreSQL instance to render all outage evidence.
- Do not block collection indefinitely on a failed telemetry exporter; bound
  buffers/timeouts, surface dropped data, and define recovery behavior.
- Keep operational signal access private: it can reveal installation metadata.

## Bundled or external

Offer a small supported self-monitoring profile for adopters without a stack,
and integration definitions for existing Prometheus/Grafana/OTel infrastructure.
Do not require a second Grafana or an entire monitoring platform.
See [deployment ownership](deployment.md).

## Verification

Inject upstream denial/429, stale data, duplicate work, DB outage, pool saturation,
bad configuration, and an unavailable telemetry endpoint. Check metrics, logs,
dashboards, alerts, and recovery; verify bounded memory/cardinality and that
health probes distinguish process health from data freshness.
