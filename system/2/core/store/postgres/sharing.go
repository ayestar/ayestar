package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

var (
	ErrAlreadyMember = errors.New("this account already has access")
	ErrNoAccount     = errors.New("ask them to sign in to Ayestar first")
)

type Member struct {
	ID      int64  `json:"id,string"`
	Subject string `json:"subject"`
	Role    string `json:"role"`
}

func (db *DB) Members(ctx context.Context, subject, id string) ([]Member, error) {
	rows, err := db.pool.Query(ctx, `
		SELECT m.id, a.subject, m.role
		FROM account_networks m JOIN mem_accounts a ON a.id=m.account_id
		WHERE m.network_id=$1 AND EXISTS (
			SELECT FROM account_networks n JOIN mem_accounts owner ON owner.id=n.account_id
			WHERE n.network_id=$1 AND owner.subject=$2 AND n.role='owner'
		) ORDER BY m.id`, id, subject)
	if err != nil {
		return nil, err
	}
	members, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Member])
	if err == nil && len(members) == 0 {
		return nil, ErrNotOwner
	}
	return members, err
}

type MemberChange struct {
	Action string `json:"action"`
	Target string `json:"target"`
	Member int64  `json:"member,string"`
}

func (db *DB) ChangeMember(ctx context.Context, subject, id string, c MemberChange) error {
	if c.Action != "add" && c.Action != "remove" && c.Action != "leave" {
		return ErrNetworkChange
	}
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if c.Action != "leave" {
			var name string
			err := tx.QueryRow(ctx, `
				SELECT n.name FROM account_networks n JOIN mem_accounts a ON a.id=n.account_id
				WHERE n.network_id=$1 AND a.subject=$2 AND n.role='owner' FOR UPDATE OF n`, id, subject).Scan(&name)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotOwner
			}
			if err != nil {
				return err
			}
			if c.Action == "add" {
				if c.Target == subject {
					return ErrAlreadyMember
				}
				return addMember(ctx, tx, id, c.Target, name)
			}
		}
		var account, membership int64
		var def string
		err := tx.QueryRow(ctx, `
			SELECT a.id, a.default_network, m.id FROM mem_accounts a JOIN account_networks m ON m.account_id=a.id
			WHERE m.network_id=$1 AND m.role='member' AND
				(($2='leave' AND a.subject=$3) OR ($2='remove' AND m.id=$4))
			FOR UPDATE OF a, m`, id, c.Action, subject, c.Member).Scan(&account, &def, &membership)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoNetwork
		}
		if err != nil {
			return err
		}
		if def == id {
			if err := restorePrivateDefault(ctx, tx, account); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, "DELETE FROM account_networks WHERE id=$1", membership)
		return err
	})
}

func addMember(ctx context.Context, tx pgx.Tx, id, subject, name string) error {
	var account int64
	err := tx.QueryRow(ctx, "SELECT id FROM mem_accounts WHERE subject=$1 FOR UPDATE", subject).Scan(&account)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNoAccount
	}
	if err != nil {
		return err
	}
	alias, err := availableName(ctx, tx, account, name)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO account_networks(network_id, account_id, role, name) VALUES ($1,$2,'member',$3)
		ON CONFLICT (account_id, network_id) DO NOTHING`, id, account, alias)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrAlreadyMember
	}
	return err
}

func availableName(ctx context.Context, tx pgx.Tx, account int64, base string) (string, error) {
	rows, err := tx.Query(ctx, "SELECT name FROM account_networks WHERE account_id=$1", account)
	if err != nil {
		return "", err
	}
	var name string
	taken := make(map[string]bool)
	_, err = pgx.ForEachRow(rows, []any{&name}, func() error {
		taken[name] = true
		return nil
	})
	if err != nil {
		return "", err
	}
	name = base
	for i := 2; taken[name]; i++ {
		suffix := fmt.Sprintf("-%d", i)
		name = base[:min(len(base), 64-len(suffix))] + suffix
	}
	return name, nil
}

func restorePrivateDefault(ctx context.Context, tx pgx.Tx, account int64) error {
	var id string
	err := tx.QueryRow(ctx, `
		SELECT n.network_id FROM account_networks n WHERE n.account_id=$1 AND n.role='owner'
		AND NOT EXISTS (SELECT FROM account_networks m WHERE m.network_id=n.network_id AND m.role='member')
		ORDER BY n.id LIMIT 1`, account).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		name, err := availableName(ctx, tx, account, "main")
		if err != nil {
			return err
		}
		id, err = createNetwork(ctx, tx, account, name)
		if err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "UPDATE mem_accounts SET default_network=$1 WHERE id=$2", id, account)
	return err
}
