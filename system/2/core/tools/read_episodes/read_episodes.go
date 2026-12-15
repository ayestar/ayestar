package readepisodes

import (
	"context"
	"errors"
	"time"

	"mem/system/2/core/conversation"
	"mem/system/2/core/episode"
)

const Name = "read_episodes"
const Description = `Read recorded episodes to understand experiences worth reconciling into wikis.
Each episode includes a ready-to-use citation, such as episode:7d5e63d5. Copy citation verbatim into wiki footnote definitions; do not reconstruct the full ID.
Browse all available episodes, request full IDs or unique prefixes, or filter by keywords, conversation, and recording time. Filtering is keyword matching, not semantic search.
Without limit, return all matches. A limit controls response size only, not which episodes belong together. Results retain source order unless newest_first is set and report total_matching, has_more, and missing_ids.
Conversation activity reports the latest recorded transcript activity, not whether a topic or session has ended. incomplete_tail indicates an unfinished source record.
This is historical retrieval, including episodes that are claimed or already processed. Use list_pending_episodes to find available work; reading does not claim or complete it.`

type Input = episode.Query

type Output struct {
	CurrentTime          time.Time                        `json:"current_time"`
	Episodes             []episode.Episode                `json:"episodes"`
	TotalMatching        int                              `json:"total_matching"`
	MissingIDs           []string                         `json:"missing_ids,omitempty"`
	HasMore              bool                             `json:"has_more"`
	NextOffset           *int                             `json:"next_offset,omitempty"`
	IncompleteTail       bool                             `json:"incomplete_tail"`
	ConversationActivity map[string]conversation.Activity `json:"conversation_activity"`
}

type Tool struct {
	Episodes      episode.Reader
	Conversations conversation.Reader
}

func (t Tool) Execute(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	if err := input.Validate(); err != nil {
		return Output{}, err
	}
	if t.Episodes == nil || t.Conversations == nil {
		return Output{}, errors.New("episode and conversation readers are required")
	}
	result, err := t.Episodes.Read(ctx, input)
	if err != nil {
		return Output{}, err
	}
	ids := make([]string, 0)
	for _, e := range result.Episodes {
		if e.ConversationID != "" {
			ids = append(ids, e.ConversationID)
		}
	}
	activity, err := t.Conversations.Activity(ctx, ids)
	if err != nil {
		return Output{}, err
	}
	return Output{
		CurrentTime: time.Now().UTC(), Episodes: result.Episodes, TotalMatching: result.TotalMatching,
		MissingIDs: result.MissingIDs, HasMore: result.HasMore, NextOffset: result.NextOffset,
		IncompleteTail: result.IncompleteTail, ConversationActivity: activity,
	}, nil
}
