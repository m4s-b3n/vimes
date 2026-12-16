package telemetry

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/textproto"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/m4s-b3n/vimes/internal/config"
	"github.com/m4s-b3n/vimes/internal/insights"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	prometheusExporter "go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/resource"
)

const maxHeadersFileBytes = 16 << 10

type findingKey struct {
	control string
	status  string
}

type monitoredExporter struct {
	sdkmetric.Exporter
	failures atomic.Int64
}

func (e *monitoredExporter) Export(ctx context.Context, data *metricdata.ResourceMetrics) error {
	err := e.Exporter.Export(ctx, data)
	if err != nil {
		e.failures.Add(1)
	} else {
		e.failures.Store(0)
	}
	return err
}

type Metrics struct {
	provider           *sdkmetric.MeterProvider
	handler            http.Handler
	runs               metric.Int64Counter
	runDuration        metric.Float64Histogram
	githubRequests     metric.Int64Histogram
	jobDuration        metric.Float64Histogram
	repositories       metric.Int64ObservableGauge
	findings           metric.Int64ObservableGauge
	jobs               metric.Int64ObservableGauge
	lastSuccess        metric.Float64ObservableGauge
	mu                 sync.RWMutex
	repositoryCount    int64
	findingCounts      map[findingKey]int64
	jobCounts          map[string]int64
	lastSuccessSeconds float64
}

func New(ctx context.Context, telemetry config.Telemetry) (*Metrics, error) {
	registry := prometheus.NewRegistry()
	prometheusReader, err := prometheusExporter.New(
		prometheusExporter.WithRegisterer(registry),
		prometheusExporter.WithoutTargetInfo(),
	)
	if err != nil {
		return nil, fmt.Errorf("create Prometheus metrics reader: %w", err)
	}
	options := []sdkmetric.Option{
		sdkmetric.WithResource(resource.NewSchemaless(attribute.String("service.name", "vimes"))),
		sdkmetric.WithReader(prometheusReader),
	}
	var otlp *monitoredExporter
	if endpoint := telemetry.OTLP.Endpoint; endpoint != "" {
		headers, headerErr := readHeaders(telemetry.OTLP.HeadersFile)
		if headerErr != nil {
			return nil, headerErr
		}
		exporter, exporterErr := otlpmetrichttp.New(ctx,
			otlpmetrichttp.WithEndpointURL(endpoint),
			otlpmetrichttp.WithHeaders(headers),
			otlpmetrichttp.WithTimeout(5*time.Second),
		)
		if exporterErr != nil {
			return nil, fmt.Errorf("create OTLP metrics exporter: %w", exporterErr)
		}
		otlp = &monitoredExporter{Exporter: exporter}
		options = append(options, sdkmetric.WithReader(sdkmetric.NewPeriodicReader(otlp,
			sdkmetric.WithInterval(30*time.Second), sdkmetric.WithTimeout(5*time.Second))))
	}
	provider := sdkmetric.NewMeterProvider(options...)
	meter := provider.Meter("github.com/m4s-b3n/vimes")
	metrics := &Metrics{
		provider:      provider,
		handler:       promhttp.HandlerFor(registry, promhttp.HandlerOpts{}),
		findingCounts: map[findingKey]int64{},
		jobCounts:     map[string]int64{},
	}
	if metrics.runs, err = meter.Int64Counter("vimes.collection.runs", metric.WithDescription("Completed collection attempts by outcome.")); err != nil {
		return nil, errors.Join(err, provider.Shutdown(ctx))
	}
	if metrics.runDuration, err = meter.Float64Histogram("vimes.collection.duration", metric.WithUnit("s")); err != nil {
		return nil, errors.Join(err, provider.Shutdown(ctx))
	}
	if metrics.githubRequests, err = meter.Int64Histogram("vimes.github.requests", metric.WithUnit("{request}")); err != nil {
		return nil, errors.Join(err, provider.Shutdown(ctx))
	}
	if metrics.jobDuration, err = meter.Float64Histogram("vimes.actions.job.duration", metric.WithUnit("s")); err != nil {
		return nil, errors.Join(err, provider.Shutdown(ctx))
	}
	if metrics.repositories, err = meter.Int64ObservableGauge("vimes.repository.observed", metric.WithUnit("{repository}")); err != nil {
		return nil, errors.Join(err, provider.Shutdown(ctx))
	}
	if metrics.findings, err = meter.Int64ObservableGauge("vimes.compliance.findings", metric.WithUnit("{finding}")); err != nil {
		return nil, errors.Join(err, provider.Shutdown(ctx))
	}
	if metrics.jobs, err = meter.Int64ObservableGauge("vimes.actions.job.count", metric.WithUnit("{job}")); err != nil {
		return nil, errors.Join(err, provider.Shutdown(ctx))
	}
	if metrics.lastSuccess, err = meter.Float64ObservableGauge("vimes.collection.last_success_timestamp", metric.WithUnit("s")); err != nil {
		return nil, errors.Join(err, provider.Shutdown(ctx))
	}
	_, err = meter.RegisterCallback(func(_ context.Context, observer metric.Observer) error {
		metrics.mu.RLock()
		defer metrics.mu.RUnlock()
		observer.ObserveInt64(metrics.repositories, metrics.repositoryCount)
		for key, count := range metrics.findingCounts {
			observer.ObserveInt64(metrics.findings, count, metric.WithAttributes(
				attribute.String("control.id", key.control),
				attribute.String("finding.status", key.status),
			))
		}
		for outcome, count := range metrics.jobCounts {
			observer.ObserveInt64(metrics.jobs, count, metric.WithAttributes(attribute.String("job.conclusion", outcome)))
		}
		if metrics.lastSuccessSeconds > 0 {
			observer.ObserveFloat64(metrics.lastSuccess, metrics.lastSuccessSeconds)
		}
		return nil
	}, metrics.repositories, metrics.findings, metrics.jobs, metrics.lastSuccess)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("register metrics callback: %w", err), provider.Shutdown(ctx))
	}
	if otlp != nil {
		_, err := meter.Int64ObservableGauge("vimes.telemetry.otlp.export.consecutive_failures",
			metric.WithDescription("Consecutive unsuccessful OTLP metrics exports."),
			metric.WithInt64Callback(func(_ context.Context, observer metric.Int64Observer) error {
				observer.Observe(otlp.failures.Load())
				return nil
			}))
		if err != nil {
			return nil, errors.Join(fmt.Errorf("register OTLP health metric: %w", err), provider.Shutdown(ctx))
		}
	}
	return metrics, nil
}

func (m *Metrics) Handler() http.Handler {
	return m.handler
}

func (m *Metrics) RecordCollection(success bool, duration time.Duration, report insights.Report) {
	ctx := context.Background()
	outcome := "failure"
	if success {
		outcome = "success"
	}
	attrs := metric.WithAttributes(attribute.String("collection.outcome", outcome))
	m.runs.Add(ctx, 1, attrs)
	m.runDuration.Record(ctx, duration.Seconds(), attrs)
	if !success {
		return
	}
	m.githubRequests.Record(ctx, int64(report.Requests))
	now := time.Now()
	m.mu.Lock()
	m.repositoryCount = int64(len(report.Repositories))
	m.findingCounts = make(map[findingKey]int64)
	m.jobCounts = make(map[string]int64)
	m.lastSuccessSeconds = float64(now.Unix())
	for _, repository := range report.Repositories {
		for _, finding := range repository.Findings {
			m.findingCounts[findingKey{finding.Control, string(finding.Status)}]++
		}
	}
	for _, job := range report.Jobs {
		conclusion := boundedConclusion(job.Conclusion)
		m.jobCounts[conclusion]++
		if job.StartedAt != nil && job.CompletedAt != nil && !job.CompletedAt.Before(*job.StartedAt) {
			m.jobDuration.Record(ctx, job.CompletedAt.Sub(*job.StartedAt).Seconds(),
				metric.WithAttributes(attribute.String("job.conclusion", conclusion)))
		}
	}
	m.mu.Unlock()
}

func (m *Metrics) Shutdown(ctx context.Context) error {
	if err := m.provider.Shutdown(ctx); err != nil {
		return fmt.Errorf("shutdown OTel meter provider: %w", err)
	}
	return nil
}

func readHeaders(path string) (map[string]string, error) {
	if path == "" {
		return nil, nil
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read OTLP headers file: %w", err)
	}
	if len(body) > maxHeadersFileBytes {
		return nil, fmt.Errorf("OTLP headers file exceeds %d bytes", maxHeadersFileBytes)
	}
	headers := make(map[string]string)
	for lineNumber, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		name = textproto.CanonicalMIMEHeaderKey(strings.TrimSpace(name))
		value = strings.TrimSpace(value)
		if !ok || name == "" || value == "" || strings.ContainsAny(value, "\r\n") {
			return nil, fmt.Errorf("invalid OTLP header on line %d", lineNumber+1)
		}
		if _, exists := headers[name]; exists {
			return nil, fmt.Errorf("duplicate OTLP header on line %d", lineNumber+1)
		}
		headers[name] = value
	}
	return headers, nil
}

func boundedConclusion(value string) string {
	switch strings.ToLower(value) {
	case "success", "failure", "timed_out", "startup_failure", "cancelled", "skipped":
		return strings.ToLower(value)
	case "":
		return "unknown"
	default:
		return "other"
	}
}
