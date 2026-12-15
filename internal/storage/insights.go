package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/m4s-b3n/vimes/internal/insights"
)

func (d *Database) StartInsights(ctx context.Context, organization string, retention time.Duration) (int64, error) {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("start collection transaction: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM insight_observations WHERE started_at < $1`, time.Now().Add(-retention)); err != nil {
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
