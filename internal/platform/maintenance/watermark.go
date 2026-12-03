package maintenance

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Watermark returns the stored progress of an incremental task and whether
// one exists (table maintenance_state).
func Watermark(ctx context.Context, q pgx.Tx, task string) (time.Time, bool, error) {
	var w time.Time
	err := q.QueryRow(ctx, `SELECT watermark FROM maintenance_state WHERE task = $1`, task).Scan(&w)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("maintenance: read watermark %s: %w", task, err)
	}
	return w.UTC(), true, nil
}

// SetWatermark stores the progress of an incremental task.
func SetWatermark(ctx context.Context, q pgx.Tx, task string, w time.Time) error {
	_, err := q.Exec(ctx, `
		INSERT INTO maintenance_state (task, watermark, updated_at) VALUES ($1, $2, now())
		ON CONFLICT (task) DO UPDATE SET watermark = excluded.watermark, updated_at = excluded.updated_at`, task, w)
	if err != nil {
		return fmt.Errorf("maintenance: write watermark %s: %w", task, err)
	}
	return nil
}
