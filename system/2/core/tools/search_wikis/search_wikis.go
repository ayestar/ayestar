package searchwikis

import (
	"context"
	"errors"
	"mem/system/2/core/wiki"
	"time"
)

const Name = "search_wikis"
const Description = "Search wiki leads and sections by meaning, literal keywords, or both. Returns whole wikis with links, citations, and the methods and scores for each matching section."

type Input = wiki.SearchQuery
type Output struct {
	CurrentTime time.Time `json:"current_time"`
	wiki.SearchResult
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
	return Output{CurrentTime: time.Now().UTC(), SearchResult: result}, nil
}
