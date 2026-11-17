package completeepisodes

import (
	"context"
	"errors"
	"time"

	"mem/system/2/core/episode/pending"
)

const Name = "complete_episodes"
const Description = `Finish processing the selected episodes in a live claim. Call only after their useful contribution has been accounted for: required wiki changes have saved successfully, or investigation established that no change is warranted. Removes pending references and preserves archived episodes. Saving a wiki does not complete episodes automatically. Release work that needs more evidence instead.`

type Input struct {
	ClaimID string   `json:"claim_id" jsonschema:"Claim ID returned by claim_episodes."`
	IDs     []string `json:"ids" jsonschema:"Full episode IDs from that claim whose reconciliation is finished. May be a subset."`
}
type Output struct {
	CurrentTime time.Time `json:"current_time"`
	EpisodeIDs  []string  `json:"episode_ids"`
}
type Tool struct {
	Pending pending.Store
	Owner   string
}

func (t Tool) Execute(ctx context.Context, input Input) (Output, error) {
	if t.Pending == nil {
		return Output{}, errors.New("pending episode store is required")
	}
	if err := t.Pending.Complete(ctx, pending.Claim{ID: input.ClaimID, Owner: t.Owner, EpisodeIDs: input.IDs}); err != nil {
		return Output{}, err
	}
	return Output{CurrentTime: time.Now().UTC(), EpisodeIDs: input.IDs}, nil
}
