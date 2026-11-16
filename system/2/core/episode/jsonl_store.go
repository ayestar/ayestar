package episode

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"mem/system/2/core/internal/jsonl"
)

type JSONLStore struct{ Path string }

// read episodes from the jsonl store and perform key word search with applied filters
func (s *JSONLStore) Read(ctx context.Context, q Query) (Result, error) {
	if err := q.Validate(); err != nil {
		return Result{}, err
	}
	if strings.TrimSpace(s.Path) == "" {
		return Result{}, errors.New("episode file is not configured")
	}
	records, incomplete, err := jsonl.ReadFile[Episode](ctx, s.Path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Result{}, fmt.Errorf("read episodes: %w", err)
	}
	seen := make(map[string]bool, len(records))

	// count how many times a id prefix appears in retrieved episodes
	prefixCounts := make(map[string]int, len(records))
	for _, record := range records {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		if record.ID == "" || strings.TrimSpace(record.Content) == "" || record.RecordedAt.IsZero() {
			return Result{}, errors.New("episode is missing id, content, or recorded_at")
		}
		if seen[record.ID] {
			return Result{}, fmt.Errorf("duplicate episode ID: %s", record.ID)
		}
		seen[record.ID] = true
		prefixCounts[citationPrefix(record.ID)]++
	}
	resolved, missing, err := ResolveIDs(q.IDs, records)
	if err != nil {
		return Result{}, err
	}
	wanted := make(map[string]bool, len(resolved))
	for _, id := range resolved {
		wanted[id] = true
	}
	matches := make([]Episode, 0)

	// split query into words
	words := strings.Fields(strings.ToLower(q.Query))
	for _, record := range records {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		if len(q.IDs) > 0 && !wanted[record.ID] {
			continue
		}
		if q.ConversationID != "" && record.ConversationID != q.ConversationID {
			continue
		}
		if q.Since != nil && record.RecordedAt.Before(*q.Since) {
			continue
		}
		if q.Until != nil && record.RecordedAt.After(*q.Until) {
			continue
		}
		content := strings.ToLower(record.Content)
		matched := true
		for _, word := range words {
			if !strings.Contains(content, word) {
				matched = false
				break
			}
		}
		if matched {
			ref := citationPrefix(record.ID)
			if prefixCounts[ref] > 1 {
				ref = record.ID
			}
			record.Citation = "episode:" + ref
			matches = append(matches, record)
		}
	}
	result := Result{TotalMatching: len(matches), IncompleteTail: incomplete}
	if len(missing) > 0 {
		result.MissingIDs = missing
	}
	start := min(q.Offset, len(matches))
	count := len(matches) - start
	if q.Limit > 0 {
		count = min(count, q.Limit)
	}
	end := start + count
	result.Episodes = matches[start:end]
	result.HasMore = end < len(matches)
	if result.HasMore {
		result.NextOffset = &end
	}
	return result, nil
}
