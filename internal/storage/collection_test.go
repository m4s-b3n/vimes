package storage

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/m4s-b3n/vimes/internal/baseline"
	"github.com/m4s-b3n/vimes/internal/githubclient"
	"github.com/m4s-b3n/vimes/internal/insights"
	"github.com/m4s-b3n/vimes/internal/policy"
)

func TestPostgresResponseCacheAndPublishedReport(t *testing.T) {
	urlPath := os.Getenv("VIMES_TEST_DATABASE_URL_FILE")
	if urlPath == "" {
		t.Skip("set VIMES_TEST_DATABASE_URL_FILE to a dedicated PostgreSQL test database")
	}
	databaseURL, readErr := os.ReadFile(filepath.Clean(urlPath))
	if readErr != nil {
		t.Fatal(readErr)
	}
	ctx := context.Background()
	db, openErr := Open(ctx, strings.TrimSpace(string(databaseURL)))
	if openErr != nil {
		t.Fatal(openErr)
	}
	organization := "vimes-collection-test-" + time.Now().UTC().Format("20060102150405.000000000")
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, query := range []string{
			`DELETE FROM insight_observations WHERE organization = $1`,
			`DELETE FROM github_response_cache WHERE organization = $1`,
		} {
			if _, err := db.db.Exec(query, organization); err != nil {
				t.Error(err)
			}
		}
	})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		if _, err := w.Write([]byte(`{"ok":true}`)); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	fetch := func(cache *githubclient.ResponseCache) {
		t.Helper()
		response, err := (&http.Client{Transport: cache.Transport(http.DefaultTransport)}).Get(server.URL + "/x")
		if err != nil {
			t.Fatal(err)
		}
		if err := response.Body.Close(); err != nil {
			t.Fatal(err)
		}
		if err := db.SaveResponseCache(ctx, organization, cache, time.Hour); err != nil {
			t.Fatal(err)
		}
	}
	fetch(githubclient.NewResponseCache(nil))
	entries, cacheErr := db.LoadResponseCache(ctx, organization, time.Hour)
	if cacheErr != nil || string(entries[server.URL+"/x"].Body) != `{"ok":true}` {
		t.Fatalf("cache not stored: %v %v", entries, cacheErr)
	}
	revalidated := githubclient.NewResponseCache(entries)
	fetch(revalidated)
	if revalidated.Hits() != 1 {
		t.Fatalf("want one conditional hit, got %d", revalidated.Hits())
	}
	if _, found, err := db.LatestPublishedReport(ctx, organization); err != nil || found {
		t.Fatalf("empty organization: found=%v err=%v", found, err)
	}

	failed, err := db.StartInsights(ctx, organization, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	published, err := db.StartInsights(ctx, organization, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	observed := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	report := insights.Report{
		Controls: []baseline.ControlInfo{{ID: "force-push-blocked", Title: "Force pushes blocked", Severity: "high", Source: "baseline"}},
		Repositories: []insights.Repository{
			{Name: "o/a", Result: policy.Result{Status: "pass"}, ObservedAt: observed},
			{Name: "o/b", ObservedAt: observed, Findings: []baseline.Finding{{Control: "force-push-blocked", Status: baseline.StatusExcepted, Reason: "r",
				Exception: &baseline.AppliedException{Reason: "migration", Expires: "2027-01-31", Active: true}}}},
		},
	}
	if finishErr := db.FinishInsights(ctx, published, "partial", report); finishErr != nil {
		t.Fatal(finishErr)
	}
	if finishErr := db.FinishInsights(ctx, failed, "failed", insights.Report{}); finishErr != nil {
		t.Fatal(finishErr)
	}
	latest, found, err := db.LatestPublishedReport(ctx, organization)
	if err != nil || !found || !latest.LastCollected()["o/a"].Equal(observed) {
		t.Fatalf("published report not returned: %+v found=%v err=%v", latest, found, err)
	}
	var carried bool
	var evidenceAt time.Time
	if err := db.db.QueryRow(`SELECT carried_forward, evidence_observed_at FROM vimes_compliance WHERE organization = $1`, organization).Scan(&carried, &evidenceAt); err != nil ||
		carried || !evidenceAt.Equal(observed) {
		t.Fatalf("compliance view: carried=%v at=%v err=%v", carried, evidenceAt, err)
	}
	var control, severity string
	var expires time.Time
	var active bool
	if err := db.db.QueryRow(`SELECT control, severity, exception_expires, exception_active FROM vimes_findings
		WHERE organization = $1 AND repository = 'o/b'`, organization).Scan(&control, &severity, &expires, &active); err != nil ||
		severity != "high" || expires.Format(time.DateOnly) != "2027-01-31" || !active {
		t.Fatalf("findings view: %s %s %v %v err=%v", control, severity, expires, active, err)
	}
	if err := db.db.QueryRow(`SELECT control FROM vimes_findings WHERE organization = $1 AND repository = 'o/a'`, organization).Scan(&control); err != nil ||
		control != "default-branch-protected" {
		t.Fatalf("pre-baseline reports must map onto default-branch-protected: %q err=%v", control, err)
	}
	executeDashboardQueries(t, db, organization, "overview", "compliance", "actions", "health")
}
