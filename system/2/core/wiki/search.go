package wiki

import (
	"context"
	"errors"
	"sort"
	"strings"
	"unicode"
)

// section score = 5 × title occurrences
// + 3 × section-label occurrences
// + 1 × section-body occurrences
func (s *FileStore) Search(ctx context.Context, query SearchQuery) (SearchResult, error) {
	words := keywordCounts(query.Query)
	if len(words) == 0 {
		return SearchResult{}, errors.New("query must contain search words")
	}
	if query.Limit < 0 || query.Offset < 0 {
		return SearchResult{}, errors.New("limit and offset must be nonnegative")
	}
	unlock, err := s.lock(ctx, false)
	if err != nil {
		return SearchResult{}, err
	}
	defer unlock()
	index, err := s.load(ctx)
	if err != nil {
		return SearchResult{}, err
	}
	matches := make([]Match, 0)
	for _, record := range index {
		if err := ctx.Err(); err != nil {
			return SearchResult{}, err
		}
		sectionMatches := make([]SectionMatch, 0)
		score := 0
		title := keywordCounts(record.page.Title)
		for _, section := range record.page.Sections {
			label := keywordCounts(section.Label)
			body := keywordCounts(section.Text)
			matched := true
			sectionScore := 0
			for word := range words {
				if title[word]+label[word]+body[word] == 0 {
					matched = false
					break
				}
				sectionScore += 5*title[word] + 3*label[word] + body[word]
			}
			if matched {
				sectionMatches = append(sectionMatches, SectionMatch{ID: section.ID, Label: section.Label, Score: sectionScore})
				score = max(score, sectionScore)
			}
		}
		if len(sectionMatches) > 0 {
			matches = append(matches, Match{Wiki: record.page, Sections: sectionMatches, Score: score})
		}
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].Score == matches[j].Score {
			return matches[i].Wiki.ID < matches[j].Wiki.ID
		}
		return matches[i].Score > matches[j].Score
	})
	result := SearchResult{Method: "keyword", TotalMatching: len(matches)}
	start := min(query.Offset, len(matches))
	count := len(matches) - start
	if query.Limit > 0 {
		count = min(count, query.Limit)
	}
	end := start + count
	result.Matches = matches[start:end]
	for i := range result.Matches {
		result.Matches[i].Wiki = hydrate(index, result.Matches[i].Wiki.ID)
	}
	result.HasMore = end < len(matches)
	if result.HasMore {
		result.NextOffset = &end
	}
	return result, nil
}

func keywordCounts(value string) map[string]int {
	counts := make(map[string]int)
	for _, word := range strings.FieldsFunc(strings.ToLower(value), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && r != '_'
	}) {
		counts[word]++
	}
	return counts
}
