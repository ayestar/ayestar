package claimepisodes

import (
	"context"
	"errors"
	"time"

	"mem/system/2/core/episode/pending"
)

const Name = "claim_episodes"
const Description = `Claim the selected pending episodes before reconciling them into wikis. Use full episode IDs from list_pending_episodes. The whole selection is claimed or none is; unavailable work returns an error. The server supplies the owner and lifetime. Reuse the returned claim_id and episode_ids for renewal, completion, or release. Claims coordinate episode processing, not wiki write access.`

type Input struct {
	IDs []string `json:"ids" jsonschema:"Full episode IDs selected for reconciliation. Claim only the work you intend to handle."`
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
	claim, err := t.Pending.Claim(ctx, input.IDs, t.Owner, t.Lifetime)
	if err != nil {
		return Output{}, err
	}
	return Output{CurrentTime: time.Now().UTC(), ClaimID: claim.ID, EpisodeIDs: claim.EpisodeIDs, ExpiresAt: claim.ExpiresAt}, nil
}
