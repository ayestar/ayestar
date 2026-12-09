package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"mem/system/2/core/activity"

	"github.com/jackc/pgx/v5"
)

type Activity struct{ db *DB }

func (db *DB) Activity() *Activity { return &Activity{db: db} }

func (s *Activity) Record(ctx context.Context, event activity.Event) error {
	if !event.Valid() {
		return errors.New("invalid Dreamer event")
	}
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	return s.db.inNetwork(ctx, func(tx pgx.Tx, network string) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO dreamer_events (network_id, at, run_id, status, event) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (network_id, run_id, status) DO UPDATE SET at = excluded.at, event = excluded.event`,
			network, event.At, event.RunID, event.Status, data)
		return err
	})
}

func (s *Activity) Recent(ctx context.Context, limit int) ([]activity.Event, error) {
	events := make([]activity.Event, 0)
	err := s.db.inNetwork(ctx, func(tx pgx.Tx, network string) error {
		rows, err := tx.Query(ctx, `
			SELECT event FROM dreamer_events WHERE network_id = $1
			ORDER BY at DESC, run_id DESC, status DESC LIMIT $2`, network, limit)
		if err != nil {
			return err
		}
		var data []byte
		_, err = pgx.ForEachRow(rows, []any{&data}, func() error {
			var event activity.Event
			if err := json.Unmarshal(data, &event); err != nil {
				return err
			}
			events = append(events, event)
			return nil
		})
		return err
	})
	return events, err
}
