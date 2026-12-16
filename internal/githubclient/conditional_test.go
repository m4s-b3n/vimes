package githubclient

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestConditionalTransportReplaysNotModified(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set("Link", `<next>; rel="next"`)
		if _, err := io.WriteString(w, `[1]`); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()

	cache := NewResponseCache(nil)
	client := &http.Client{Transport: &conditionalTransport{next: http.DefaultTransport, cache: cache}}
	for i := range 2 {
		response, err := client.Get(server.URL + "/items?page=1")
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		closeErr := response.Body.Close()
		if err != nil || closeErr != nil {
			t.Fatalf("read cached response: read=%v close=%v", err, closeErr)
		}
		if response.StatusCode != http.StatusOK || string(body) != `[1]` || response.Header.Get("Link") == "" {
			t.Fatalf("request %d: status %d body %q link %q", i, response.StatusCode, body, response.Header.Get("Link"))
		}
	}
	if calls != 2 || cache.Hits() != 1 || len(cache.Updated()) != 1 || len(cache.Touched()) != 1 {
		t.Fatalf("calls=%d hits=%d updated=%d touched=%d", calls, cache.Hits(), len(cache.Updated()), len(cache.Touched()))
	}
}

func TestResponseCacheResetsPerCollectionButRetainsValidators(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		if _, err := io.WriteString(w, `{"ok":true}`); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	cache := NewResponseCache(nil)
	client := &http.Client{Transport: cache.Transport(http.DefaultTransport)}
	get := func() {
		t.Helper()
		response, err := client.Get(server.URL)
		if err != nil {
			t.Fatal(err)
		}
		if err := response.Body.Close(); err != nil {
			t.Fatal(err)
		}
	}
	get()
	if cache.Hits() != 0 || len(cache.Updated()) != 1 {
		t.Fatalf("first collection: hits=%d updates=%d", cache.Hits(), len(cache.Updated()))
	}
	cache.ResetSweep()
	get()
	if calls != 2 || cache.Hits() != 1 || len(cache.Updated()) != 0 || len(cache.Touched()) != 1 {
		t.Fatalf("second collection: calls=%d hits=%d updates=%d touched=%d",
			calls, cache.Hits(), len(cache.Updated()), len(cache.Touched()))
	}
}

func TestPrioritizeStalestPutsUncollectedFirst(t *testing.T) {
	now := time.Now()
	repositories := []Repository{{FullName: "o/new-old"}, {FullName: "o/fresh"}, {FullName: "o/never"}, {FullName: "o/stale"}}
	PrioritizeStalest(repositories, map[string]time.Time{
		"o/fresh": now, "o/stale": now.Add(-time.Hour), "o/new-old": now.Add(-30 * time.Minute),
	})
	want := []string{"o/never", "o/stale", "o/new-old", "o/fresh"}
	for i, repository := range repositories {
		if repository.FullName != want[i] {
			t.Fatalf("order %d = %s, want %s", i, repository.FullName, want[i])
		}
	}
}

func TestDeferredOnlyForRetryableGaps(t *testing.T) {
	complete := Evidence{Status: EvidenceAvailable, Complete: true}
	repository := RepositorySnapshot{
		Runners: complete, Rulesets: complete, EffectiveBranchRules: complete,
		LegacyBranchProtection: complete, ActionsPermissions: complete,
		WorkflowRuns: Evidence{Status: EvidenceBudgetExhausted},
	}
	if !repository.Deferred() {
		t.Fatal("budget-exhausted repository should be deferred")
	}
	repository.Rulesets = Evidence{Status: EvidenceForbidden}
	if repository.Deferred() {
		t.Fatal("a permission gap must not be hidden by carrying findings forward")
	}
	repository.Rulesets, repository.WorkflowRuns = complete, complete
	if repository.Deferred() {
		t.Fatal("a complete repository is not deferred")
	}
}
