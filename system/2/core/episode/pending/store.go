package pending

import (
	"context"
	"errors"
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

type Store interface {
	Enqueue(context.Context, string) error
	List(context.Context) ([]Reference, error)
	Claim(context.Context, []string, string, time.Duration) (Claim, error)
	Renew(context.Context, Claim, time.Duration) (Claim, error)
	Complete(context.Context, Claim) error
	Release(context.Context, Claim) error
}
