package episode

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"mem/system/2/core/internal/jsonl"
)

// JSONLStore reads System1's episode format without modifying the source.
// Reads are fresh: an append or provenance update is visible on the next call.
type JSONLStore struct{ Path string }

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
	ids := make(map[string]bool, len(q.IDs))
	for _, id := range q.IDs {
		ids[id] = true
	}
	seen := make(map[string]bool, len(records))
	matches := make([]Episode, 0)
	words := strings.Fields(strings.ToLower(q.Query))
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
		if len(ids) > 0 && !ids[record.ID] {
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
			matches = append(matches, record)
		}
	}
	result := Result{TotalMatching: len(matches), IncompleteTail: incomplete}
	for _, id := range q.IDs {
		if !seen[id] {
			result.MissingIDs = append(result.MissingIDs, id)
			seen[id] = true
		}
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
