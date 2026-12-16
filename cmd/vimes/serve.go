package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/m4s-b3n/vimes/internal/config"
	"github.com/m4s-b3n/vimes/internal/githubclient"
	"github.com/m4s-b3n/vimes/internal/insights"
	"github.com/m4s-b3n/vimes/internal/storage"
	"github.com/m4s-b3n/vimes/internal/telemetry"
)

type serveHealth struct {
	mu            sync.RWMutex
	lastSuccess   time.Time
	attemptFailed bool
}

func (h *serveHealth) record(success bool, at time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.attemptFailed = !success
	if success {
		h.lastSuccess = at
	}
}

func (h *serveHealth) handler(ping func(context.Context) error, metrics http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		writeProbe(w, "ok\n")
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		h.mu.RLock()
		ready := !h.lastSuccess.IsZero()
		h.mu.RUnlock()
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if !ready || ping(ctx) != nil {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		writeProbe(w, "ready\n")
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		h.mu.RLock()
		result := struct {
			LastSuccess       time.Time `json:"last_success,omitempty"`
			LastAttemptFailed bool      `json:"last_attempt_failed"`
		}{LastSuccess: h.lastSuccess, LastAttemptFailed: h.attemptFailed}
		h.mu.RUnlock()
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(result); err != nil {
			http.Error(w, "health response failed", http.StatusInternalServerError)
		}
	})
	mux.Handle("GET /metrics", metrics)
	return mux
}

func writeProbe(w http.ResponseWriter, body string) {
	if _, err := io.WriteString(w, body); err != nil {
		slog.Debug("write probe response", "error", err)
	}
}

func serve(ctx context.Context, db *storage.Database, bundle config.Configuration, address string, out io.Writer) (runErr error) {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("listen for health checks: %w", err)
	}
	defer func() { _ = listener.Close() }()

	metrics, err := telemetry.New(ctx, bundle.Telemetry)
	if err != nil {
		return err
	}
	defer func() {
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutdownCancel()
		runErr = errors.Join(runErr, metrics.Shutdown(shutdownCtx))
	}()

	var cache *githubclient.ResponseCache
	if bundle.Collection.ConditionalRequests {
		entries, cacheErr := db.LoadResponseCache(ctx, bundle.GitHub.Organization, bundle.Storage.Retention.Duration)
		if cacheErr != nil {
			return cacheErr
		}
		cache = githubclient.NewResponseCache(entries)
	}
	clientCtx, cancel := context.WithTimeout(ctx, bundle.Collection.Timeout.Duration)
	client, err := githubclient.New(clientCtx, githubclient.Config{
		RequestBudget:      bundle.Collection.RequestBudget,
		ReadBranchMetadata: bundle.Collection.ReadBranchMetadata,
		AppID:              bundle.GitHub.App.ID,
		Organization:       bundle.GitHub.Organization,
		PrivateKeyPath:     bundle.GitHub.App.PrivateKeyFile,
		Cache:              cache,
	})
	cancel()
	if err != nil {
		return err
	}
	defer client.Close()

	health := &serveHealth{}
	server := &http.Server{
		Handler:           health.handler(db.Ping, metrics.Handler()),
		ReadHeaderTimeout: 5 * time.Second,
	}
	serverErr := make(chan error, 1)
	go func() {
		serverErr <- server.Serve(listener)
	}()

	logger := slog.New(slog.NewJSONHandler(out, nil))
	logger.Info("collector serving", "address", listener.Addr().String(), "interval", bundle.Collection.Interval.Duration)
	run := func() {
		started := time.Now()
		err := collectWithClient(ctx, db, bundle, out, client, cache)
		finished := time.Now()
		health.record(err == nil, finished)
		var report insights.Report
		latest, found, reportErr := db.LatestPublishedReport(ctx, bundle.GitHub.Organization)
		if reportErr != nil {
			logger.Error("read latest report for telemetry", "error", reportErr)
		} else if found {
			report = latest
		}
		metrics.RecordCollection(err == nil, finished.Sub(started), report)
		if err != nil {
			logger.Error("collection attempt failed", "error", err, "duration", finished.Sub(started))
			return
		}
		logger.Info("collection attempt succeeded", "duration", finished.Sub(started))
	}
	run()
	ticker := time.NewTicker(bundle.Collection.Interval.Duration)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer shutdownCancel()
			if err := server.Shutdown(shutdownCtx); err != nil {
				return fmt.Errorf("shut down health server: %w", err)
			}
			return nil
		case err := <-serverErr:
			if !errors.Is(err, http.ErrServerClosed) {
				return fmt.Errorf("health server: %w", err)
			}
			return nil
		case <-ticker.C:
			run()
		}
	}
}
