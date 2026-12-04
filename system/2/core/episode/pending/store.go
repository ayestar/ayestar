package pending

import (
	"context"
	"errors"
	"strings"
	"time"
)

var (
	ErrUnavailable = errors.New("episode is not available to claim")
	ErrClaimLost   = errors.New("episode claim is no longer owned")
)

type Reference struct {
	EpisodeID  string    `json:"episode_id"`
	RecordedAt time.Time `json:"recorded_at"`
}

type Claim struct {
	ID         string    `json:"id"`
	Owner      string    `json:"owner"`
	EpisodeIDs []string  `json:"episode_ids"`
	ExpiresAt  time.Time `json:"expires_at"`
}

func SelectIDs(ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, errors.New("select at least one episode")
	}
	seen := make(map[string]bool, len(ids))
	result := make([]string, 0, len(ids))
	for _, id := range ids {
		if strings.TrimSpace(id) == "" {
			return nil, errors.New("episode IDs must not be blank")
		}
		if !seen[id] {
			result = append(result, id)
			seen[id] = true
		}
	}
	return result, nil
}

func (c Claim) Validate() ([]string, error) {
	if c.ID == "" || strings.TrimSpace(c.Owner) == "" {
		return nil, errors.New("claim ID and owner are required")
	}
	return SelectIDs(c.EpisodeIDs)
}

type Store interface {
	Enqueue(context.Context, string) error
	List(context.Context) ([]Reference, error)
	Claim(context.Context, []string, string, time.Duration) (Claim, error)
	Renew(context.Context, Claim, time.Duration) (Claim, error)
	Complete(context.Context, Claim) error
	Release(context.Context, Claim) error
}
