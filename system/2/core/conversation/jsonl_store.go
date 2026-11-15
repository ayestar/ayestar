package conversation

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"mem/system/2/core/internal/jsonl"
)

type JSONLStore struct{ Directory string }

func (s *JSONLStore) read(ctx context.Context, id string) ([]Message, Activity, error) {
	if !validID.MatchString(id) {
		return nil, Activity{}, errors.New("invalid conversation ID")
	}
	if strings.TrimSpace(s.Directory) == "" {
		return nil, Activity{}, errors.New("conversation directory is not configured")
	}
	messages, incomplete, err := jsonl.ReadFile[Message](ctx, filepath.Join(s.Directory, id+".jsonl"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, Activity{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	if err != nil {
		return nil, Activity{}, fmt.Errorf("read conversation %s: %w", id, err)
	}
	activity := Activity{Available: true, TotalItems: len(messages), IncompleteTail: incomplete}
	seen := make(map[string]bool, len(messages))
	for _, message := range messages {
		if err := ctx.Err(); err != nil {
			return nil, Activity{}, err
		}
		if message.ID == "" || message.Item == nil {
			return nil, Activity{}, errors.New("conversation item is missing id or item")
		}
		if seen[message.ID] {
			return nil, Activity{}, fmt.Errorf("duplicate conversation item ID: %s", message.ID)
		}
		seen[message.ID] = true
		if message.RecordedAt != nil && (activity.LastRecordedAt == nil || message.RecordedAt.After(*activity.LastRecordedAt)) {
			at := *message.RecordedAt
			activity.LastRecordedAt = &at
		}
		activity.LastItemID = message.ID
	}
	return messages, activity, nil
}

func (s *JSONLStore) ReadContext(ctx context.Context, q Query) (Context, error) {
	if err := q.Validate(); err != nil {
		return Context{}, err
	}
	messages, activity, err := s.read(ctx, q.ConversationID)
	if err != nil {
		return Context{}, err
	}
	result := Context{ConversationID: q.ConversationID, AroundID: q.AroundID, Messages: messages, Activity: activity}
	if q.AroundID == "" {
		return result, nil
	}
	for i, message := range messages {
		if message.ID != q.AroundID {
			continue
		}
		start := i - min(q.Before, i)
		end := i + 1 + min(q.After, len(messages)-i-1)
		result.Messages = messages[start:end]
		result.HasMoreBefore = start > 0
		result.HasMoreAfter = end < len(messages)
		return result, nil
	}
	return Context{}, fmt.Errorf("%w: %s", ErrItemNotFound, q.AroundID)
}

func (s *JSONLStore) Activity(ctx context.Context, ids []string) (map[string]Activity, error) {
	result := make(map[string]Activity, len(ids))
	for _, id := range ids {
		if _, found := result[id]; found {
			continue
		}
		_, activity, err := s.read(ctx, id)
		if errors.Is(err, ErrNotFound) {
			result[id] = Activity{Available: false}
			continue
		}
		if err != nil {
			return nil, err
		}
		result[id] = activity
	}
	return result, nil
}
