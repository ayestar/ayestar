package episode

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode"

	"mem/system/2/core/semantic"
)

type Searcher interface {
	Search(context.Context, semantic.Query) ([]Match, error)
}

type SearchStore struct {
	Reader
	Vectors semantic.VectorStore
}

func (s SearchStore) Search(ctx context.Context, query semantic.Query) ([]Match, error) {
	return s.SearchFiltered(ctx, query, Query{})
}

func (s SearchStore) SearchFiltered(ctx context.Context, query semantic.Query, filters Query) ([]Match, error) {
	filters.Offset, filters.Limit = 0, 0
	records, err := s.Read(ctx, filters)
	if err != nil {
		return nil, err
	}
	var similarities map[string]float64
	if query.Text != "" && len(records.Episodes) > 0 {
		if s.Vectors == nil {
			return nil, errors.New("episode search requires a vector store")
		}
		vector, err := query.Vector()
		if err != nil {
			return nil, err
		}
		similarities, err = episodeSimilarities(ctx, s.Vectors, vector, records.Episodes)
		if err != nil {
			return nil, err
		}
	}
	return matchingEpisodes(records.Episodes, query.Keywords, similarities), nil
}

type Match struct {
	Episode
	MatchedBy          []string `json:"matched_by" jsonschema:"Methods that qualified this episode: semantic, keyword, or both."`
	MatchedKeywords    []string `json:"matched_keywords" jsonschema:"Supplied keywords found in the episode."`
	SemanticSimilarity *float64 `json:"semantic_similarity,omitempty" jsonschema:"Cosine similarity to the query, when measured."`
	KeywordScore       *float64 `json:"keyword_score,omitempty" jsonschema:"Literal matches weighted by their rarity among episodes, when measured."`
	rank               float64
	archiveOrder       int
}

func episodeSimilarities(ctx context.Context, store semantic.VectorStore, query []float32, records []Episode) (map[string]float64, error) {
	texts := make(map[string]string, len(records))
	keys := make([]string, len(records))
	for i, note := range records {
		keys[i] = fmt.Sprintf("%x", sha256.Sum256([]byte(note.Content)))
		texts[keys[i]] = note.Content
	}
	similarities, err := store.Similarities(ctx, query, texts)
	if err != nil {
		return nil, err
	}
	scores := make(map[string]float64, len(records))
	for i, note := range records {
		scores[note.ID] = similarities[keys[i]]
	}
	return scores, nil
}

func words(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_'
	})
}

func matchingEpisodes(records []Episode, keywords []string, similarities map[string]float64) []Match {
	bodies := make([]string, len(records))
	hits := make([]Match, len(records))
	for i, note := range records {
		hits[i] = Match{Episode: note, MatchedKeywords: []string{}, archiveOrder: i}
		if value, ok := similarities[note.ID]; ok {
			hits[i].SemanticSimilarity = &value
			if value >= semantic.MinimumSimilarity {
				hits[i].MatchedBy = append(hits[i].MatchedBy, "semantic")
			}
		}
		if len(keywords) > 0 {
			bodies[i] = " " + strings.Join(words(note.Content), " ") + " "
			hits[i].KeywordScore = new(float64)
		}
	}
	seen := make(map[string]bool)
	for _, literal := range keywords {
		term := strings.Join(words(literal), " ")
		if term == "" || seen[term] {
			continue
		}
		seen[term] = true
		indices := []int{}
		for i, body := range bodies {
			if strings.Contains(body, " "+term+" ") {
				indices = append(indices, i)
			}
		}
		weight := math.Log((float64(len(records)) + 1) / (float64(len(indices)) + 0.5))
		for _, i := range indices {
			*hits[i].KeywordScore += weight
			hits[i].MatchedKeywords = append(hits[i].MatchedKeywords, strings.TrimSpace(literal))
		}
	}
	matched := make([]Match, 0)
	for _, hit := range hits {
		if len(hit.MatchedKeywords) > 0 {
			hit.MatchedBy = append(hit.MatchedBy, "keyword")
		}
		if len(hit.MatchedBy) > 0 {
			matched = append(matched, hit)
		}
	}
	add := func(hit *Match, value float64) { hit.rank += value }
	if len(similarities) > 0 {
		semantic.AddRanks(matched, semantic.RankWeight, func(hit Match) float64 {
			if hit.SemanticSimilarity != nil && *hit.SemanticSimilarity >= semantic.MinimumSimilarity {
				return *hit.SemanticSimilarity
			}
			return 0
		}, add)
	}
	if len(seen) > 0 {
		semantic.AddRanks(matched, 1, func(hit Match) float64 { return *hit.KeywordScore }, add)
	}
	sort.Slice(matched, func(i, j int) bool {
		if matched[i].rank != matched[j].rank {
			return matched[i].rank > matched[j].rank
		}
		return matched[i].archiveOrder < matched[j].archiveOrder
	})
	return matched
}
