package storage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	expireInventory = `DELETE FROM inventory_observations WHERE organization = $1 AND recorded_at < $2`
	expireInsights  = `DELETE FROM insight_observations WHERE organization = $1 AND started_at < $2`
	expireCache     = `DELETE FROM github_response_cache WHERE organization = $1 AND validated_at < $2`
)

type PurgeResult struct {
	Cutoff                time.Time `json:"cutoff"`
	InventoryObservations int64     `json:"inventory_observations_deleted"`
	InsightObservations   int64     `json:"insight_observations_deleted"`
	CacheEntries          int64     `json:"cache_entries_deleted"`
}

// Purge removes expired rows for one organization in a single transaction.
func (d *Database) Purge(ctx context.Context, organization string, retention time.Duration) (PurgeResult, error) {
	if strings.TrimSpace(organization) == "" || retention <= 0 {
		return PurgeResult{}, errors.New("purge requires an organization and positive retention")
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return PurgeResult{}, fmt.Errorf("begin purge transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Best-effort cleanup after returning the operation or commit error.

	result := PurgeResult{Cutoff: time.Now().UTC().Add(-retention)}
	for _, step := range []struct {
		name  string
		query string
		count *int64
	}{
		{"inventory observations", expireInventory, &result.InventoryObservations},
		{"insight observations", expireInsights, &result.InsightObservations},
		{"response cache entries", expireCache, &result.CacheEntries},
	} {
		deleted, err := tx.ExecContext(ctx, step.query, organization, result.Cutoff)
		if err != nil {
			return PurgeResult{}, fmt.Errorf("purge %s: %w", step.name, err)
		}
		*step.count, err = deleted.RowsAffected()
		if err != nil {
			return PurgeResult{}, fmt.Errorf("count purged %s: %w", step.name, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return PurgeResult{}, fmt.Errorf("commit purge transaction: %w", err)
	}
	return result, nil
}
