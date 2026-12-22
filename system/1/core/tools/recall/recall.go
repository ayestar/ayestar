package recall

import (
	"context"
	"errors"
	"slices"
	"sort"
	"time"

	"mem/system/2/core/episode"
	"mem/system/2/core/semantic"
	"mem/system/2/core/wiki"
)

const Name = "recall"
const Description = "Search wiki leads, sections, and original episodes by meaning, literal keywords, or both. An episode can include a matching passage from its original conversation. Follow links and citations to explore further."

type Input struct {
	Query    string   `json:"query,omitempty" jsonschema:"Search wiki passages and episodes by meaning."`
	Keywords []string `json:"keywords,omitempty" jsonschema:"Literal words or phrases to find in wikis and episodes."`
	Limit    int      `json:"limit,omitempty" jsonschema:"Maximum results across wiki passages and episodes together. Zero or omitted applies no count limit."`
	Offset   int      `json:"offset,omitempty" jsonschema:"Skip this many results in the combined ranking."`
}

type Output struct {
	CurrentTime   time.Time `json:"current_time"`
	Method        string    `json:"method"`
	Results       []Result  `json:"results"`
	TotalMatching int       `json:"total_matching"`
	HasMore       bool      `json:"has_more"`
	NextOffset    *int      `json:"next_offset,omitempty"`
}

type Result struct {
	Type           string            `json:"type" jsonschema:"wiki_section or episode."`
	Rank           int               `json:"rank"`
	Content        string            `json:"content"`
	Match          Evidence          `json:"match"`
	WikiID         string            `json:"wiki_id,omitempty"`
	WikiTitle      string            `json:"wiki_title,omitempty"`
	SectionID      string            `json:"section_id,omitempty"`
	Label          string            `json:"label,omitempty"`
	Links          []wiki.Link       `json:"links,omitempty" jsonschema:"Outgoing wiki links from this passage."`
	Citations      map[string]string `json:"citations,omitempty"`
	ID             string            `json:"id,omitempty" jsonschema:"Original episode ID."`
	ContributorID  int64             `json:"contributor_id,omitempty"`
	RecordedAt     *time.Time        `json:"recorded_at,omitempty"`
	ConversationID string            `json:"conversation_id,omitempty"`
	CapturedAfter  string            `json:"captured_after,omitempty"`

	Source *Source `json:"source,omitempty" jsonschema:"Matching original turn near capture. A strong match may include surrounding speech where the page limit leaves room. Use message_id with get_conversation to explore."`

	storeOrder int
	score      float64
}

type Evidence struct {
	SourceScore        *float64 `json:"source_score,omitempty" jsonschema:"BM25 score for the matching original turn."`
	MatchedBy          []string `json:"matched_by"`
	MatchedTerms       []string `json:"matched_terms"`
	SemanticSimilarity *float64 `json:"semantic_similarity,omitempty"`
	KeywordScore       *float64 `json:"keyword_score,omitempty"`
}

type Tool struct {
	Sources  *SourceSearch
	Wikis    wiki.Searcher
	Episodes episode.Searcher
	Model    semantic.Embedder
}

func (t Tool) Execute(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	query := semantic.NewQuery(ctx, t.Model, input.Query, input.Keywords)
	if input.Limit < 0 || input.Offset < 0 {
		return Output{}, errors.New("limit and offset must be nonnegative")
	}
	wikiQuery := wiki.PreparedSearch(query, 0, 0)
	if err := wikiQuery.Validate(); err != nil {
		return Output{}, err
	}
	if t.Wikis == nil || t.Episodes == nil {
		return Output{}, errors.New("wiki and episode searchers are required")
	}
	episodes, err := t.Episodes.Search(ctx, query)
	if err != nil {
		return Output{}, err
	}
	pages, err := t.Wikis.Search(ctx, wikiQuery)
	if err != nil {
		return Output{}, err
	}
	hits := rankMatches(pages.Matches, episodes)
	if t.Sources != nil && query.Text != "" {
		sources, err := t.Sources.find(ctx, query.Text)
		if err != nil {
			return Output{}, err
		}
		hits = mergeSources(hits, sources)
	}
	out := Output{CurrentTime: time.Now().UTC(), Method: pages.Method, TotalMatching: len(hits)}
	start := min(input.Offset, len(hits))
	count := len(hits) - start
	if input.Limit > 0 {
		count = min(count, input.Limit)
	}

	end := start + count
	out.HasMore = end < len(hits)
	if out.HasMore {
		out.NextOffset = &end
	}
	out.Results = hits[start:end]
	fitSourceContext(out.Results, input.Limit)
	for i := range out.Results {
		out.Results[i].Rank = start + i + 1
	}
	return out, nil
}

// ranks wiki passages and episode notes into one list. If original dialogue also
// matches, mergeSources combines this order with the source ranking before pagination.
//
// first we rank the semantic matches by cosine similarity, highest first. the stores
// count a semantic match at 0.30 or higher. then we rank keyword matches by how many
// distinct terms from the search they matched. a term counts once even if it shows
// up ten times. the stores use different scales for their keyword scores, so we
// count matched terms here
//
// First place is 1. Ties share a place: two hits tied for first are followed by third.
// A hit earns 1.1 / (60 + semantic place) if it matched by meaning, plus
// 1 / (60 + keyword place) if it matched by keyword. Highest total comes first.
// If totals tie, the hit that appeared earlier in its own source list wins.
// If those positions tie too, the wiki passage comes first.
// ^^ ai slop; didnt want to have to explain the ranking
func rankMatches(wikis []wiki.Match, episodes []episode.Match) []Result {
	hits := make([]Result, 0, len(wikis)+len(episodes))
	for _, w := range wikis {
		linksBySection := make(map[string][]wiki.Link)
		for _, link := range w.Wiki.Links {
			linksBySection[link.SourceSectionID] = append(linksBySection[link.SourceSectionID], link)
		}
		for _, section := range w.Sections {
			evidence := Evidence{MatchedBy: section.MatchedBy, MatchedTerms: section.MatchedKeywords, SemanticSimilarity: section.SemanticSimilarity}
			if section.KeywordScore != nil {
				score := float64(*section.KeywordScore)
				evidence.KeywordScore = &score
			}
			hits = append(hits, Result{Type: "wiki_section", WikiID: w.Wiki.ID, WikiTitle: w.Wiki.Title, SectionID: section.ID,
				Label: section.Label, Content: section.Text, Links: linksBySection[section.ID], Citations: section.Citations, Match: evidence, storeOrder: len(hits)})
		}
	}
	for i, e := range episodes {
		hits = append(hits, Result{Type: "episode", ID: e.ID, ContributorID: e.ContributorID, RecordedAt: &e.RecordedAt,
			Content: e.Content, ConversationID: e.ConversationID, CapturedAfter: e.CapturedAfter, storeOrder: i,
			Match: Evidence{MatchedBy: e.MatchedBy, MatchedTerms: e.MatchedKeywords, KeywordScore: e.KeywordScore, SemanticSimilarity: e.SemanticSimilarity}})
	}

	add := func(r *Result, score float64) { r.score += score }
	semantic.AddRanks(hits, semantic.RankWeight, func(r Result) float64 {
		if r.Match.SemanticSimilarity != nil && slices.Contains(r.Match.MatchedBy, "semantic") {
			return *r.Match.SemanticSimilarity
		}
		return 0
	}, add)
	semantic.AddRanks(hits, 1, func(r Result) float64 { return float64(len(r.Match.MatchedTerms)) }, add)
	sort.Slice(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if a.storeOrder != b.storeOrder {
			return a.storeOrder < b.storeOrder
		}
		return a.Type == "wiki_section" && b.Type == "episode"
	})
	return hits
}
