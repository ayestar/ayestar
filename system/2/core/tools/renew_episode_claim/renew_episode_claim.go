package renewepisodeclaim

import (
	"context"
	"errors"
	"time"

	"mem/system/2/core/episode/pending"
)

const Name = "renew_episode_claim"
const Description = `Extend a live episode claim when reconciliation needs more time. Supply its claim_id and the episode IDs to retain. The server supplies the renewed lifetime. An expired or replaced claim fails; list available work and acquire a new claim before continuing its reconciliation.`

type Input struct {
	ClaimID string   `json:"claim_id" jsonschema:"Claim ID returned by claim_episodes."`
	IDs     []string `json:"ids" jsonschema:"Full episode IDs from that claim to renew."`
}
type Output struct {
	CurrentTime time.Time `json:"current_time"`
	ClaimID     string    `json:"claim_id"`
	EpisodeIDs  []string  `json:"episode_ids"`
	ExpiresAt   time.Time `json:"expires_at"`
}
type Tool struct {
	Pending  pending.Store
	Owner    string
	Lifetime time.Duration
}

func (t Tool) Execute(ctx context.Context, input Input) (Output, error) {
	if t.Pending == nil {
		return Output{}, errors.New("pending episode store is required")
	}
	claim, err := t.Pending.Renew(ctx, pending.Claim{ID: input.ClaimID, Owner: t.Owner, EpisodeIDs: input.IDs}, t.Lifetime)
	if err != nil {
		return Output{}, err
	}
	return Output{CurrentTime: time.Now().UTC(), ClaimID: claim.ID, EpisodeIDs: claim.EpisodeIDs, ExpiresAt: claim.ExpiresAt}, nil
}
