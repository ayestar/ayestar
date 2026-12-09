package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"mem/system/2/core/episode/pending"

	"github.com/jackc/pgx/v5"
)

type Pending struct{ db *DB }

func (db *DB) Pending() *Pending { return &Pending{db: db} }

func (s *Pending) Enqueue(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("episode ID is required")
	}
	return s.db.inNetwork(ctx, func(tx pgx.Tx, network string) error {
		var found bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM episodes WHERE network_id = $1 AND id = $2)`, network, id).Scan(&found); err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("cannot enqueue missing episode %s", id)
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO pending_episodes (network_id, episode_id, recorded_at)
			SELECT network_id, id, recorded_at FROM episodes WHERE network_id = $1 AND id = $2
			ON CONFLICT DO NOTHING`, network, id)
		return err
	})
}

func (s *Pending) List(ctx context.Context) ([]pending.Reference, error) {
	result := make([]pending.Reference, 0)
	err := s.db.inNetwork(ctx, func(tx pgx.Tx, network string) error {
		rows, err := tx.Query(ctx, `
			SELECT episode_id, recorded_at FROM pending_episodes
			WHERE network_id = $1 AND (claim_expires_at IS NULL OR claim_expires_at <= now())
			ORDER BY recorded_at, episode_id`, network)
		if err != nil {
			return err
		}
		var ref pending.Reference
		_, err = pgx.ForEachRow(rows, []any{&ref.EpisodeID, &ref.RecordedAt}, func() error {
			ref.RecordedAt = ref.RecordedAt.UTC()
			result = append(result, ref)
			return nil
		})
		return err
	})
	return result, err
}

func (s *Pending) Claim(ctx context.Context, ids []string, owner string, lifetime time.Duration) (pending.Claim, error) {
	selected, err := pending.SelectIDs(ids)
	if err != nil {
		return pending.Claim{}, err
	}
	if strings.TrimSpace(owner) == "" || lifetime <= 0 {
		return pending.Claim{}, errors.New("claim owner and positive lifetime are required")
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return pending.Claim{}, err
	}
	claim := pending.Claim{ID: hex.EncodeToString(token[:]), Owner: owner, EpisodeIDs: selected}
	err = s.db.inNetwork(ctx, func(tx pgx.Tx, network string) error {
		rows, err := tx.Query(ctx, `
			SELECT episode_id FROM pending_episodes
			WHERE network_id = $1 AND episode_id = ANY($2) AND (claim_expires_at IS NULL OR claim_expires_at <= now())
			FOR UPDATE`, network, selected)
		if err != nil {
			return err
		}
		available, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		free := make(map[string]bool, len(available))
		for _, id := range available {
			free[id] = true
		}
		for _, id := range selected {
			if !free[id] {
				return fmt.Errorf("%w: %s", pending.ErrUnavailable, id)
			}
		}
		return tx.QueryRow(ctx, `
			UPDATE pending_episodes SET claim_id = $3, claim_owner = $4, claim_expires_at = now() + make_interval(secs => $5)
			WHERE network_id = $1 AND episode_id = ANY($2)
			RETURNING claim_expires_at`, network, selected, claim.ID, owner, lifetime.Seconds()).Scan(&claim.ExpiresAt)
	})
	if err != nil {
		return pending.Claim{}, err
	}
	claim.ExpiresAt = claim.ExpiresAt.UTC()
	return claim, nil
}

func (s *Pending) Renew(ctx context.Context, claim pending.Claim, lifetime time.Duration) (pending.Claim, error) {
	if lifetime <= 0 {
		return pending.Claim{}, errors.New("positive claim lifetime is required")
	}
	return s.change(ctx, claim, "renew", lifetime)
}

func (s *Pending) Complete(ctx context.Context, claim pending.Claim) error {
	_, err := s.change(ctx, claim, "complete", 0)
	return err
}

func (s *Pending) Release(ctx context.Context, claim pending.Claim) error {
	_, err := s.change(ctx, claim, "release", 0)
	return err
}

func (s *Pending) change(ctx context.Context, claim pending.Claim, operation string, lifetime time.Duration) (pending.Claim, error) {
	ids, err := claim.Validate()
	if err != nil {
		return pending.Claim{}, err
	}
	result := claim
	err = s.db.inNetwork(ctx, func(tx pgx.Tx, network string) error {
		rows, err := tx.Query(ctx, `
			SELECT episode_id, claim_id IS NOT DISTINCT FROM $3 AND claim_owner IS NOT DISTINCT FROM $4 AND claim_expires_at > now()
			FROM pending_episodes WHERE network_id = $1 AND episode_id = ANY($2)
			FOR UPDATE`, network, ids, claim.ID, claim.Owner)
		if err != nil {
			return err
		}
		owned := make(map[string]bool)
		var id string
		var held bool
		if _, err := pgx.ForEachRow(rows, []any{&id, &held}, func() error {
			owned[id] = held
			return nil
		}); err != nil {
			return err
		}
		present := make([]string, 0, len(owned))
		for _, id := range ids {
			held, exists := owned[id]
			if !exists && operation != "renew" {
				continue
			}
			if !held {
				return fmt.Errorf("%w: %s", pending.ErrClaimLost, id)
			}
			present = append(present, id)
		}
		if len(present) == 0 {
			return nil
		}
		switch operation {
		case "complete":
			_, err = tx.Exec(ctx, `DELETE FROM pending_episodes WHERE network_id = $1 AND episode_id = ANY($2)`, network, present)
		case "release":
			_, err = tx.Exec(ctx, `UPDATE pending_episodes SET claim_id = NULL, claim_owner = NULL, claim_expires_at = NULL WHERE network_id = $1 AND episode_id = ANY($2)`, network, present)
		case "renew":
			err = tx.QueryRow(ctx, `
				UPDATE pending_episodes SET claim_expires_at = now() + make_interval(secs => $3)
				WHERE network_id = $1 AND episode_id = ANY($2)
				RETURNING claim_expires_at`, network, present, lifetime.Seconds()).Scan(&result.ExpiresAt)
			result.ExpiresAt = result.ExpiresAt.UTC()
		}
		return err
	})
	if err != nil {
		return pending.Claim{}, err
	}
	return result, nil
}
