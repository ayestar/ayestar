package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

var errAccountExists = errors.New("account already exists")

func (db *DB) AccountNetwork(ctx context.Context, subject string) (string, error) {
	const lookup = "SELECT default_network FROM mem_accounts WHERE subject=$1"
	var network string
	err := db.pool.QueryRow(ctx, lookup, subject).Scan(&network)
	if !errors.Is(err, pgx.ErrNoRows) {
		return network, err
	}
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "INSERT INTO networks (id) VALUES (gen_random_uuid()::text) RETURNING id").Scan(&network); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO mem_accounts (subject,default_network) VALUES ($1,$2)
	ON CONFLICT (subject) DO NOTHING`, subject, network)
		if err == nil && tag.RowsAffected() == 0 {
			return errAccountExists // Roll back the unused network.
		}
		if err == nil {
			_, err = tx.Exec(ctx, `INSERT INTO account_networks (network_id,account_id,role,name)
				SELECT default_network,id,'owner','main' FROM mem_accounts WHERE subject=$1`, subject)
		}
		return err
	})
	if errors.Is(err, errAccountExists) {
		err = db.pool.QueryRow(ctx, lookup, subject).Scan(&network)
	}
	return network, err
}
