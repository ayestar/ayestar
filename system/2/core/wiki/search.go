package wiki

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"mem/system/2/core/semantic"
)

type rankedWiki struct {
	match    Match
	exact    bool
	semantic float64
	keyword  int
	rank     float64
}

func (s *FileStore) Search(ctx context.Context, query SearchQuery) (SearchResult, error) {
	if err := query.Validate(); err != nil {
		return SearchResult{}, err
	}
	query.Query = strings.TrimSpace(query.Query)
	keywords := searchKeywords(query.Keywords)
	result := SearchResult{Method: "keyword", Matches: []Match{}}
	var pages map[string]storedWiki
	var vectors map[string][]float32
	var queryVector []float32

	var err error
	if query.Query == "" {
		pages, err = s.snapshot(ctx)
	} else {
		result.Method = "semantic"
		if len(keywords) > 0 {
			result.Method = "hybrid"
		}
		pages, vectors, err = s.embeddingSnapshot(ctx)
	}
	if err != nil {
		return SearchResult{}, err
	}
	if query.Query != "" && len(pages) > 0 {
		queryVector, err = query.QueryVector(ctx, s.Embeddings)
		if err != nil {
			return SearchResult{}, err
		}
	}

	matches := make([]rankedWiki, 0)
	for _, record := range pages {
		if err := ctx.Err(); err != nil {
			return SearchResult{}, err
		}
		match, err := matchWiki(record.page, keywords, queryVector, vectors)
		if err != nil {
			return SearchResult{}, err
		}
		if len(match.match.Sections) > 0 {
			matches = append(matches, match)
		}
	}
	rankWikis(matches, result.Method == "hybrid")
	result.TotalMatching = len(matches)
	start := min(query.Offset, len(matches))
	count := len(matches) - start
	if query.Limit > 0 {
		count = min(count, query.Limit)
	}
	end := start + count
	for _, ranked := range matches[start:end] {
		match := ranked.match
		match.Wiki = hydrate(pages, match.Wiki.ID)
		result.Matches = append(result.Matches, match)
	}
	result.HasMore = end < len(matches)
	if result.HasMore {
		result.NextOffset = &end
	}
	return result, nil
}

func matchWiki(page Wiki, keywords []keyword, queryVector []float32, vectors map[string][]float32) (rankedWiki, error) {
	ranked := rankedWiki{match: Match{Wiki: page}}
	var title []string
	if len(keywords) > 0 {
		title = searchWords(page.Title)
	}
	for _, term := range keywords {
		if strings.EqualFold(term.text, page.Title) || strings.EqualFold(term.text, page.ID) {
			ranked.exact = true
			break
		}
	}
	for _, section := range page.Sections {
		match := SectionMatch{ID: section.ID, Label: section.Label, Text: section.Text, Citations: section.Citations, MatchedKeywords: []string{}}
		if queryVector != nil {
			vector := vectors[section.Fingerprint]
			if len(vector) != len(queryVector) {
				return rankedWiki{}, fmt.Errorf("embedding dimensions differ for wiki section %q", section.ID)
			}
			similarity := semantic.Cosine(queryVector, vector)
			match.SemanticSimilarity = &similarity
			if similarity >= semantic.MinimumSimilarity {
				match.MatchedBy = append(match.MatchedBy, "semantic")
				ranked.semantic = max(ranked.semantic, similarity)
			}
		}
		if len(keywords) > 0 {
			score, matched := scoreKeywords(page.ID, title, section, keywords)
			match.KeywordScore = &score
			match.MatchedKeywords = matched
			if score > 0 {
				match.MatchedBy = append(match.MatchedBy, "keyword")
				ranked.keyword = max(ranked.keyword, score)
			}
		}
		if len(match.MatchedBy) > 0 {
			ranked.match.Sections = append(ranked.match.Sections, match)
		}
	}
	return ranked, nil
}

func rankWikis(matches []rankedWiki, hybrid bool) {
	if hybrid {
		add := func(w *rankedWiki, value float64) { w.rank += value }
		semantic.AddRanks(matches, semantic.RankWeight, func(w rankedWiki) float64 { return w.semantic }, add)
		semantic.AddRanks(matches, 1, func(w rankedWiki) float64 { return float64(w.keyword) }, add)
	}
	sort.Slice(matches, func(i, j int) bool {
		left, right := matches[i], matches[j]
		if left.exact != right.exact {
			return left.exact
		}
		if left.rank != right.rank {
			return left.rank > right.rank
		}
		if left.semantic != right.semantic {
			return left.semantic > right.semantic
		}
		if !hybrid && left.keyword != right.keyword {
			return left.keyword > right.keyword
		}
		return left.match.Wiki.ID < right.match.Wiki.ID
	})
}

func (q SearchQuery) Validate() error {
	if strings.TrimSpace(q.Query) == "" && len(searchKeywords(q.Keywords)) == 0 {
		return errors.New("supply a query or at least one keyword")
	}
	if q.Limit < 0 || q.Offset < 0 {
		return errors.New("limit and offset must be nonnegative")
	}
	return nil
}
