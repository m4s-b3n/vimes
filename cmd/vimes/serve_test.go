package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestServeHealthDistinguishesLivenessAndReadiness(t *testing.T) {
	health := &serveHealth{}
	databaseAvailable := true
	handler := health.handler(func(context.Context) error {
		if !databaseAvailable {
			return errors.New("database unavailable")
		}
		return nil
	}, http.NotFoundHandler())
	request := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		return response
	}

	if response := request("/livez"); response.Code != http.StatusOK {
		t.Fatalf("liveness = %d, want 200", response.Code)
	}
	if response := request("/readyz"); response.Code != http.StatusServiceUnavailable {
		t.Fatalf("readiness before a successful scan = %d, want 503", response.Code)
	}
	health.record(false, time.Now())
	if response := request("/readyz"); response.Code != http.StatusServiceUnavailable {
		t.Fatalf("readiness after failed initial scan = %d, want 503", response.Code)
	}
	health.record(true, time.Now())
	if response := request("/readyz"); response.Code != http.StatusOK {
		t.Fatalf("readiness after success = %d, want 200", response.Code)
	}
	databaseAvailable = false
	if response := request("/readyz"); response.Code != http.StatusServiceUnavailable {
		t.Fatalf("readiness with unavailable database = %d, want 503", response.Code)
	}
	health.record(false, time.Now())
	response := request("/healthz")
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"last_attempt_failed":true`) {
		t.Fatalf("health should expose a failed attempt without leaking its error: code=%d body=%s", response.Code, response.Body)
	}
}

func TestServeHealthRoutesPrometheusMetrics(t *testing.T) {
	metrics := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write([]byte("vimes_metric 1\n")); err != nil {
			t.Error(err)
		}
	})
	handler := (&serveHealth{}).handler(func(context.Context) error { return nil }, metrics)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if response.Code != http.StatusOK || response.Body.String() != "vimes_metric 1\n" {
		t.Fatalf("metrics response = %d %q", response.Code, response.Body.String())
	}
}
