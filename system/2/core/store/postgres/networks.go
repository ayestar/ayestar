package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type NetworkSummary struct {
	ID            string     `json:"id"`
	Pending       int        `json:"pending_episodes"`
	OldestPending *time.Time `json:"oldest_pending,omitempty"`
	Wikis         int        `json:"wikis"`
}

func (db *DB) Networks(ctx context.Context) ([]NetworkSummary, error) {
	rows, err := db.pool.Query(ctx, `
		SELECT n.id,
		       count(p.episode_id)::int,
		       min(p.recorded_at),
		       (SELECT count(*)::int FROM wikis w WHERE w.network_id = n.id)
		FROM networks n
		LEFT JOIN pending_episodes p ON p.network_id = n.id
		     AND (p.claim_expires_at IS NULL OR p.claim_expires_at <= now())
		GROUP BY n.id
		ORDER BY n.id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[NetworkSummary])
}
