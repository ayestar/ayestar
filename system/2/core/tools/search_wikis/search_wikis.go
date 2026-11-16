package searchwikis

import (
	"context"
	"errors"
	"mem/system/2/core/wiki"
	"time"
)

const Name = "search_wikis"
const Description = `Search wiki leads and sections, returning whole matching wikis with matched section IDs and scores. Reference and backlink metadata are excluded from matching.
The result reports the backend's search method; the current file backend uses keywords, not semantic similarity. Response limits count wikis and report unread matches; they do not define groups to reconcile.`

type Input = wiki.SearchQuery
type Output struct {
	CurrentTime   time.Time    `json:"current_time"`
	Method        string       `json:"method"`
	Matches       []wiki.Match `json:"matches"`
	TotalMatching int          `json:"total_matching"`
	HasMore       bool         `json:"has_more"`
	NextOffset    *int         `json:"next_offset,omitempty"`
}
type Tool struct{ Wikis wiki.Searcher }

func (t Tool) Execute(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	if t.Wikis == nil {
		return Output{}, errors.New("wiki searcher is required")
	}
	result, err := t.Wikis.Search(ctx, input)
	if err != nil {
		return Output{}, err
	}
	return Output{CurrentTime: time.Now().UTC(), Method: result.Method, Matches: result.Matches, TotalMatching: result.TotalMatching, HasMore: result.HasMore, NextOffset: result.NextOffset}, nil
}
