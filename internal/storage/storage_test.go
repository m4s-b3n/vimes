package storage

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/m4s-b3n/vimes/internal/githubclient"
)

func TestValidateDatabaseURL(t *testing.T) {
	tests := []struct {
		name        string
		databaseURL string
		wantErr     bool
	}{
		{
			name:        "verified TLS",
			databaseURL: "postgres://user:secret@db.example/vimes?sslmode=verify-full",
		},
		{
			name:        "loopback development",
			databaseURL: "postgres://user:secret@127.0.0.1/vimes?sslmode=disable",
		},
		{
			name:        "external plaintext rejected",
			databaseURL: "postgres://user:secret@db.example/vimes?sslmode=disable",
			wantErr:     true,
		},
		{
			name:        "implicit TLS policy rejected",
			databaseURL: "postgres://user:secret@db.example/vimes",
			wantErr:     true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateDatabaseURL(test.databaseURL)
			if (err != nil) != test.wantErr {
				t.Fatalf("validateDatabaseURL() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}

func TestPostgresInventoryPersistenceAndRetention(t *testing.T) {
	urlPath := os.Getenv("VIMES_TEST_DATABASE_URL_FILE")
	if urlPath == "" {
		t.Skip("set VIMES_TEST_DATABASE_URL_FILE to a dedicated PostgreSQL test database")
	}
	databaseURL, err := os.ReadFile(filepath.Clean(urlPath))
	if err != nil {
		t.Fatalf("read PostgreSQL test URL file: %v", err)
	}
	db, err := Open(context.Background(), strings.TrimSpace(string(databaseURL)))
	if err != nil {
		t.Fatal(err)
	}
	migrated := false
	organization := "vimes-storage-test-" + time.Now().UTC().Format("20060102150405.000000000")
	t.Cleanup(func() {
		if migrated {
			if _, err := db.db.Exec(`DELETE FROM inventory_observations WHERE organization = $1`, organization); err != nil {
				t.Errorf("clean up synthetic observations: %v", err)
			}
		}
		if err := db.Close(); err != nil {
			t.Errorf("close PostgreSQL test connection: %v", err)
		}
	})
	if err := Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	migrated = true

	firstObservedAt := time.Now().UTC().Add(-3 * time.Minute)
	firstInventory := githubclient.Inventory{
		Complete: true,
		Pages:    2,
		Repositories: []githubclient.Repository{
			{ID: 101, Name: "public-sample", FullName: organization + "/public-sample"},
			{ID: 102, Name: "private-sample", FullName: organization + "/private-sample", Private: true},
		},
	}
	if err := db.SaveInventory(context.Background(), organization, firstObservedAt, firstInventory, 24*time.Hour); err != nil {
		t.Fatal(err)
	}
	executeDashboardQueries(t, db, organization, "inventory")
	if _, err := db.db.Exec(`
		UPDATE inventory_observations
		SET recorded_at = now() - interval '2 hours'
		WHERE organization = $1 AND observed_at = $2
	`, organization, firstObservedAt); err != nil {
		t.Fatalf("age synthetic observation: %v", err)
	}

	secondObservedAt := time.Now().UTC().Add(-time.Minute)
	partialInventory := githubclient.Inventory{
		Complete:     false,
		Pages:        1,
		Repositories: firstInventory.Repositories[:1],
	}
	if err := db.SaveInventory(context.Background(), organization, secondObservedAt, partialInventory, time.Hour); err != nil {
		t.Fatal(err)
	}

	var observations, repositories int
	if err := db.db.QueryRow(`
		SELECT count(*), coalesce(sum(repository_count), 0)
		FROM vimes_inventory_history
		WHERE organization = $1
	`, organization).Scan(&observations, &repositories); err != nil {
		t.Fatal(err)
	}
	if observations != 1 || repositories != 1 {
		t.Fatalf("retention result = %d observations, %d repos; want 1 and 1", observations, repositories)
	}
	var observationID int64
	var complete bool
	if err := db.db.QueryRow(`
		SELECT observation_id, collection_complete
		FROM vimes_repository_history
		WHERE organization = $1
	`, organization).Scan(&observationID, &complete); err != nil {
		t.Fatal(err)
	}
	if observationID <= 0 {
		t.Fatalf("reporting view observation ID = %d, want positive ID", observationID)
	}
	if complete {
		t.Fatal("partial inventory was persisted as complete")
	}
}

func TestPostgresPurge(t *testing.T) {
	urlPath := os.Getenv("VIMES_TEST_DATABASE_URL_FILE")
	if urlPath == "" {
		t.Skip("set VIMES_TEST_DATABASE_URL_FILE to a dedicated PostgreSQL test database")
	}
	databaseURL, readErr := os.ReadFile(filepath.Clean(urlPath))
	if readErr != nil {
		t.Fatal(readErr)
	}
	ctx := t.Context()
	db, openErr := Open(ctx, string(databaseURL))
	if openErr != nil {
		t.Fatal(openErr)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	org := "vimes-purge-test-" + time.Now().UTC().Format("20060102150405.000000000")
	other := org + "-other"
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM inventory_observations WHERE organization IN ($1, $2)",
			"DELETE FROM insight_observations WHERE organization IN ($1, $2)",
			"DELETE FROM github_response_cache WHERE organization IN ($1, $2)",
		} {
			if _, err := db.db.Exec(query, org, other); err != nil {
				t.Error(err)
			}
		}
	})
	for _, scope := range []string{org, other} {
		for _, at := range []time.Time{time.Now().Add(-2 * time.Hour), time.Now()} {
			var id int64
			if err := db.db.QueryRowContext(ctx, `
				INSERT INTO inventory_observations
					(organization, observed_at, recorded_at, collection_complete, page_count, repository_count)
				VALUES ($1, $2, $2, true, 1, 1)
				RETURNING id`, scope, at).Scan(&id); err != nil {
				t.Fatal(err)
			}
			for _, fixture := range []struct {
				query string
				args  []any
			}{
				{`INSERT INTO repository_observations
					(observation_id, github_repository_id, name, full_name, is_private, is_archived)
				  VALUES ($1, 1, 'sample', 'sample', true, false)`, []any{id}},
				{`INSERT INTO insight_observations (organization, started_at) VALUES ($1, $2)`, []any{scope, at}},
				{`INSERT INTO github_response_cache (organization, url, etag, body, validated_at)
				  VALUES ($1, $2, '"v1"', '{}', $3)`, []any{scope, at.Format(time.RFC3339), at}},
			} {
				if _, err := db.db.ExecContext(ctx, fixture.query, fixture.args...); err != nil {
					t.Fatal(err)
				}
			}
		}
	}

	result, err := db.Purge(ctx, org, time.Hour)
	if err != nil || result.InventoryObservations != 1 || result.InsightObservations != 1 || result.CacheEntries != 1 {
		t.Fatalf("Purge: %+v, %v; want one deletion from each table", result, err)
	}
	for _, query := range []string{
		"SELECT count(*) FROM vimes_repository_history WHERE organization = $1 AND observed_at >= $2",
		"SELECT count(*) FROM vimes_collection_health WHERE organization = $1 AND started_at >= $2",
		"SELECT count(*) FROM github_response_cache WHERE organization = $1 AND validated_at >= $2",
	} {
		for _, scope := range []string{org, other} {
			cutoff, want := result.Cutoff, 1
			if scope == other {
				cutoff, want = result.Cutoff.Add(-24*time.Hour), 2
			}
			var n int
			if queryErr := db.db.QueryRowContext(ctx, query, scope, cutoff).Scan(&n); queryErr != nil || n != want {
				t.Fatalf("remaining rows for %s: %d, %v; want %d", scope, n, queryErr, want)
			}
		}
	}
	result, err = db.Purge(ctx, org, time.Hour)
	if err != nil || result.InventoryObservations != 0 || result.InsightObservations != 0 || result.CacheEntries != 0 {
		t.Fatalf("repeated Purge: %+v, %v; want no deletions", result, err)
	}
}
