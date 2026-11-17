package releaseepisodes

import (
	"context"
	"errors"
	"time"

	"mem/system/2/core/episode/pending"
)

const Name = "release_episodes"
const Description = `Release selected episodes from a live claim when deferring their reconciliation or stopping before it is finished. They remain pending with their original age. Supply the returned claim_id and full episode IDs; a subset may be released while retaining the rest.`

type Input struct {
	ClaimID string   `json:"claim_id" jsonschema:"Claim ID returned by claim_episodes."`
	IDs     []string `json:"ids" jsonschema:"Full episode IDs from that claim to release."`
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
	if err := t.Pending.Release(ctx, pending.Claim{ID: input.ClaimID, Owner: t.Owner, EpisodeIDs: input.IDs}); err != nil {
		return Output{}, err
	}
	return Output{CurrentTime: time.Now().UTC(), EpisodeIDs: input.IDs}, nil
}
