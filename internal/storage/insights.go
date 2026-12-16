package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/m4s-b3n/vimes/internal/githubclient"
	"github.com/m4s-b3n/vimes/internal/insights"
)

func (d *Database) StartInsights(ctx context.Context, organization string, retention time.Duration) (int64, error) {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("start collection transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Best-effort cleanup after returning the operation or commit error.
	if _, err := tx.ExecContext(ctx, expireInsights, organization, time.Now().UTC().Add(-retention)); err != nil {
		return 0, fmt.Errorf("expire old insight observations: %w", err)
	}
	var id int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO insight_observations (organization) VALUES ($1) RETURNING id`, organization).Scan(&id); err != nil {
		return 0, fmt.Errorf("record collection start: %w", err)
	}
	return id, tx.Commit()
}

func (d *Database) FinishInsights(ctx context.Context, id int64, state string, report insights.Report) error {
	body, err := json.Marshal(report)
	if err != nil {
		return fmt.Errorf("encode normalized report: %w", err)
	}
	result, err := d.db.ExecContext(ctx, `
		UPDATE insight_observations SET finished_at = now(), state = $2, report = $3::jsonb
		WHERE id = $1 AND state = 'running'`, id, state, string(body))
	if err != nil {
		return fmt.Errorf("record collection result: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		return fmt.Errorf("insight observation %d was not updated", id)
	}
	return nil
}

// LatestPublishedReport returns the newest complete or partial report.
func (d *Database) LatestPublishedReport(ctx context.Context, organization string) (insights.Report, bool, error) {
	var body []byte
	err := d.db.QueryRowContext(ctx, `
		SELECT report FROM insight_observations
		WHERE organization = $1 AND state IN ('complete', 'partial') AND report IS NOT NULL
		ORDER BY started_at DESC, id DESC LIMIT 1`, organization).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return insights.Report{}, false, nil
	}
	if err != nil {
		return insights.Report{}, false, fmt.Errorf("read latest published report: %w", err)
	}
	var report insights.Report
	if err := json.Unmarshal(body, &report); err != nil {
		return insights.Report{}, false, fmt.Errorf("decode latest published report: %w", err)
	}
	return report, true, nil
}

// LoadResponseCache returns unexpired conditional-request entries.
func (d *Database) LoadResponseCache(ctx context.Context, organization string, retention time.Duration) (map[string]githubclient.CachedResponse, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT url, etag, link, body FROM github_response_cache
		WHERE organization = $1 AND validated_at >= $2`, organization, time.Now().Add(-retention))
	if err != nil {
		return nil, fmt.Errorf("read response cache: %w", err)
	}
	defer func() { _ = rows.Close() }()
	entries := map[string]githubclient.CachedResponse{}
	for rows.Next() {
		var url string
		var entry githubclient.CachedResponse
		if err := rows.Scan(&url, &entry.ETag, &entry.Link, &entry.Body); err != nil {
			return nil, fmt.Errorf("read response cache: %w", err)
		}
		entries[url] = entry
	}
	return entries, rows.Err()
}

// SaveResponseCache stores new entries, refreshes revalidated ones, and
// expires entries not validated within the retention period.
func (d *Database) SaveResponseCache(ctx context.Context, organization string, cache *githubclient.ResponseCache, retention time.Duration) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin response cache transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Best-effort cleanup after returning the operation or commit error.
	for url, entry := range cache.Updated() {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO github_response_cache (organization, url, etag, link, body)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (organization, url) DO UPDATE
			SET etag = excluded.etag, link = excluded.link, body = excluded.body, validated_at = now()`,
			organization, url, entry.ETag, entry.Link, entry.Body); err != nil {
			return fmt.Errorf("store response cache: %w", err)
		}
	}
	if touched := cache.Touched(); len(touched) > 0 {
		if _, err := tx.ExecContext(ctx, `
			UPDATE github_response_cache SET validated_at = now()
			WHERE organization = $1 AND url = ANY($2)`, organization, touched); err != nil {
			return fmt.Errorf("refresh response cache: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, expireCache, organization, time.Now().UTC().Add(-retention)); err != nil {
		return fmt.Errorf("expire response cache: %w", err)
	}
	return tx.Commit()
}

// DatabaseBytes reports the current database size for growth tracking.
func (d *Database) DatabaseBytes(ctx context.Context) (int64, error) {
	var size int64
	if err := d.db.QueryRowContext(ctx, `SELECT pg_database_size(current_database())`).Scan(&size); err != nil {
		return 0, fmt.Errorf("read database size: %w", err)
	}
	return size, nil
}
