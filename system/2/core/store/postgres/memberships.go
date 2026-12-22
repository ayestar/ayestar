package postgres

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type AvailableNetwork struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Shared   bool   `json:"shared"`
	Default  bool   `json:"default"`
	Episodes int    `json:"episodes"`
	Wikis    int    `json:"wikis"`
}

var (
	ErrNotOwner        = errors.New("only the network owner can do that")
	ErrDefaultInUse    = errors.New("another account uses this network as its default")
	ErrNoNetwork       = errors.New("network unavailable for this account")
	ErrNoGrant         = errors.New("invalid or expired agent grant")
	ErrNetworkName     = errors.New("use 1-64 letters, digits, dots, underscores or hyphens, starting with a letter or digit")
	ErrNetworkConflict = errors.New("network name already in use")
	ErrDefaultNetwork  = errors.New("choose another default before deleting this network")
	ErrNetworkChange   = errors.New("invalid network action or missing confirmation")
	networkName        = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}$`)
)

// Resolve the membership as well as its network. A new membership after
// revocation has a new ID, even when the account and network are unchanged.
type Membership struct {
	ID      int64
	Account int64
	Network string
	Name    string
}

func (db *DB) ResolveNetwork(ctx context.Context, subject, name, id string) (Membership, error) {
	if name == "" && id == "" {
		var err error
		id, err = db.AccountNetwork(ctx, subject)
		if err != nil {
			return Membership{}, err
		}
	}
	var found Membership
	err := db.pool.QueryRow(ctx, `
        SELECT n.id, n.account_id, n.network_id, n.name
        FROM account_networks n JOIN mem_accounts a ON a.id=n.account_id
        WHERE a.subject=$1 AND ($2='' OR n.name=$2) AND ($3='' OR n.network_id=$3)`,
		subject, name, id).Scan(&found.ID, &found.Account, &found.Network, &found.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return Membership{}, ErrNoNetwork
	}
	return found, err
}

func (db *DB) MembershipNetwork(ctx context.Context, membership int64) (string, error) {
	var id string
	err := db.pool.QueryRow(ctx, "SELECT network_id FROM account_networks WHERE id=$1", membership).Scan(&id)
	return id, err
}

func (db *DB) AvailableNetworks(ctx context.Context, subject string) ([]AvailableNetwork, error) {
	if _, err := db.AccountNetwork(ctx, subject); err != nil {
		return nil, err
	}
	rows, err := db.pool.Query(ctx, `
        SELECT n.network_id, n.name, n.role,
               EXISTS (SELECT 1 FROM account_networks other WHERE other.network_id=n.network_id AND other.id<>n.id),
               n.network_id=a.default_network,
               (SELECT count(*) FROM episodes WHERE network_id=n.network_id),
               (SELECT count(*) FROM wikis WHERE network_id=n.network_id)
        FROM account_networks n JOIN mem_accounts a ON a.id=n.account_id
        WHERE a.subject=$1 ORDER BY n.name`, subject)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[AvailableNetwork])
}

type NetworkChange struct {
	Action  string `json:"action"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Confirm string `json:"confirm"`
}

func createNetwork(ctx context.Context, tx pgx.Tx, account int64, name string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `
		WITH added AS (INSERT INTO networks (id) VALUES (gen_random_uuid()::text) RETURNING id)
		INSERT INTO account_networks(network_id,account_id,role,name)
		SELECT id,$1,'owner',$2 FROM added RETURNING network_id`, account, name).Scan(&id)
	return id, err
}

func (db *DB) ChangeNetwork(ctx context.Context, subject string, c NetworkChange) error {
	if (c.Action == "create" || c.Action == "rename") && !networkName.MatchString(c.Name) {
		return ErrNetworkName
	}
	if _, err := db.AccountNetwork(ctx, subject); err != nil {
		return err
	}
	err := pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		var account int64
		var def string
		if err := tx.QueryRow(ctx, "SELECT id,default_network FROM mem_accounts WHERE subject=$1 FOR UPDATE", subject).Scan(&account, &def); err != nil {
			return err
		}
		if c.Action == "create" {
			_, err := createNetwork(ctx, tx, account, c.Name)
			return err
		}
		var name, role string
		if err := tx.QueryRow(ctx, "SELECT name,role FROM account_networks WHERE account_id=$1 AND network_id=$2 FOR UPDATE", account, c.ID).Scan(&name, &role); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNoNetwork
			}
			return err
		}
		var err error
		switch c.Action {
		case "rename":
			_, err = tx.Exec(ctx, "UPDATE account_networks SET name=$2 WHERE network_id=$1 AND account_id=$3", c.ID, c.Name, account)
		case "default":
			_, err = tx.Exec(ctx, "UPDATE mem_accounts SET default_network=$2 WHERE id=$1", account, c.ID)
		case "delete":
			if role != "owner" {
				return ErrNotOwner
			}
			if def == c.ID {
				return ErrDefaultNetwork
			}
			if c.Confirm != name {
				return ErrNetworkChange
			}
			_, err = tx.Exec(ctx, "DELETE FROM networks WHERE id=$1", c.ID)
		default:
			return ErrNetworkChange
		}
		return err
	})
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		switch pe.Code {
		case "23505":
			return ErrNetworkConflict
		case "23503":
			if c.Action == "delete" {
				return ErrDefaultInUse
			}
		}
	}
	return err
}

func (db *DB) IssueGrant(ctx context.Context, membership int64, expiry time.Time) (string, error) {
	var b [32]byte
	rand.Read(b[:])
	token := "aya_" + base64.RawURLEncoding.EncodeToString(b[:])
	digest := sha256.Sum256([]byte(token))
	_, err := db.pool.Exec(ctx, `WITH expired AS (DELETE FROM agent_grants WHERE expires_at<=now())
 INSERT INTO agent_grants(digest,membership_id,expires_at) VALUES ($1,$2,$3)`, digest[:], membership, expiry)
	return token, err
}

func (db *DB) GrantMembership(ctx context.Context, token string) (Membership, error) {
	digest := sha256.Sum256([]byte(token))
	var member Membership
	err := db.pool.QueryRow(ctx, `
		SELECT n.id, n.account_id, n.network_id, n.name
		FROM agent_grants g JOIN account_networks n ON n.id=g.membership_id
		WHERE g.digest=$1 AND g.expires_at>now()`, digest[:]).Scan(&member.ID, &member.Account, &member.Network, &member.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return Membership{}, ErrNoGrant
	}
	return member, err
}
