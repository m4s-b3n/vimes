package telemetry

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/m4s-b3n/vimes/internal/baseline"
	"github.com/m4s-b3n/vimes/internal/config"
	"github.com/m4s-b3n/vimes/internal/insights"
	"github.com/m4s-b3n/vimes/internal/policy"
)

func TestPrometheusMetricsHaveBoundedDimensions(t *testing.T) {
	metrics, err := New(t.Context(), config.Telemetry{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := metrics.Shutdown(context.Background()); err != nil {
			t.Error(err)
		}
	}()
	started := time.Now().Add(-5 * time.Second)
	report := insights.Report{
		Requests: 12,
		Repositories: []insights.Repository{{
			Name: "private-org/private-repo",
			Findings: []baseline.Finding{
				{Control: "default-branch-protected", Status: policy.StatusFail},
			},
		}},
		Jobs: []insights.Job{{
			Conclusion:  "success",
			StartedAt:   &started,
			CompletedAt: timePointer(started.Add(2 * time.Second)),
			Repository:  "private-org/private-repo",
			ID:          12345,
		}},
	}
	metrics.RecordCollection(true, 4*time.Second, report)
	request := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	response := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(response, request)
	body := response.Body.String()
	for _, expected := range []string{
		"vimes_collection_runs_total",
		"vimes_collection_duration_seconds",
		"vimes_github_requests",
		"vimes_compliance_findings",
		`control_id="default-branch-protected"`,
		`finding_status="fail"`,
		`job_conclusion="success"`,
	} {
		if !strings.Contains(body, expected) {
			t.Errorf("metrics output missing %q:\n%s", expected, body)
		}
	}
	for _, private := range []string{"private-org", "private-repo", "12345"} {
		if strings.Contains(body, private) {
			t.Errorf("private/high-cardinality value %q appeared in metrics", private)
		}
	}
}

func TestOTLPExporterSendsMetricsAndHeaders(t *testing.T) {
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/metrics" ||
			r.Header.Get("Authorization") != "Bearer local-test" {
			t.Errorf("unexpected OTLP request: %s %s headers=%v", r.Method, r.URL.Path, r.Header)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || len(body) == 0 {
			t.Errorf("OTLP request body length=%d err=%v", len(body), err)
		}
		requests.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	headersPath := filepath.Join(t.TempDir(), "headers")
	if err := os.WriteFile(headersPath, []byte("Authorization=Bearer local-test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	metrics, err := New(t.Context(), config.Telemetry{OTLP: config.OTLP{
		Endpoint: server.URL + "/v1/metrics", HeadersFile: headersPath,
	}})
	if err != nil {
		t.Fatal(err)
	}
	metrics.RecordCollection(true, time.Second, insights.Report{})
	if err := metrics.provider.ForceFlush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if requests.Load() == 0 {
		t.Fatal("OTLP exporter did not send metrics")
	}
	if err := metrics.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestOTLPFailureAndRecoveryAreVisibleOnScrape(t *testing.T) {
	var reject atomic.Bool
	reject.Store(true)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if reject.Load() {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	metrics, err := New(t.Context(), config.Telemetry{OTLP: config.OTLP{Endpoint: server.URL + "/v1/metrics"}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := metrics.Shutdown(context.Background()); err != nil {
			t.Error(err)
		}
	}()

	checkScrape := func(want string) {
		t.Helper()
		response := httptest.NewRecorder()
		metrics.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		if response.Code == http.StatusOK {
			for line := range strings.SplitSeq(response.Body.String(), "\n") {
				if strings.HasPrefix(line, "vimes_telemetry_otlp_export_consecutive_failures{") &&
					strings.HasSuffix(line, "} "+want) {
					return
				}
			}
		}
		t.Fatalf("want %s consecutive failures; got %d:\n%s", want, response.Code, response.Body)
	}
	for range 3 {
		if err := metrics.provider.ForceFlush(t.Context()); err == nil {
			t.Fatal("OTLP receiver rejection must return an export error")
		}
	}
	checkScrape("3")
	reject.Store(false)
	if err := metrics.provider.ForceFlush(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkScrape("0")
}

func timePointer(value time.Time) *time.Time { return &value }
