package jsonl

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"mem/system/2/core/conversation"
)

type Conversations struct {
	Directory string
	mu        sync.Mutex
	written   map[string]map[string]storedItem
}

type storedItem struct {
	ID         string          `json:"id"`
	Sequence   int             `json:"sequence"`
	RecordedAt string          `json:"recorded_at,omitempty"`
	TurnID     string          `json:"turn_id,omitempty"`
	Item       json.RawMessage `json:"item"`
}

func (s *Conversations) path(id string) string { return filepath.Join(s.Directory, id+".jsonl") }

func (s *Conversations) load(id string) (map[string]storedItem, error) {
	if !conversation.ValidID(id) {
		return nil, errors.New("invalid conversation ID")
	}
	if s.Directory == "" {
		return nil, errors.New("conversation directory is required")
	}
	if s.written == nil {
		s.written = make(map[string]map[string]storedItem)
	}
	if items, ok := s.written[id]; ok {
		return items, nil
	}
	data, err := os.ReadFile(s.path(id))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	items := make(map[string]storedItem)
	for _, line := range bytes.Split(data, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var item storedItem
		if err := json.Unmarshal(line, &item); err != nil {
			return nil, fmt.Errorf("read conversation: %w", err)
		}
		items[item.ID] = item
	}
	s.written[id] = items
	return items, nil
}

func (s *Conversations) Append(ctx context.Context, id string, uploads []conversation.Upload) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	existing, err := s.load(id)
	if err != nil {
		return err
	}
	pending := make(map[string]storedItem)
	var data bytes.Buffer
	for _, upload := range uploads {
		if upload.ID == "" || !json.Valid(upload.Item) {
			return errors.New("message ID and valid item are required")
		}
		normalized, err := json.Marshal(upload.Item)
		if err != nil {
			return err
		}
		item := storedItem{ID: upload.ID, RecordedAt: upload.RecordedAt, TurnID: upload.TurnID, Item: normalized}
		previous, found := existing[item.ID]
		if !found {
			previous, found = pending[item.ID]
		}
		if found {
			if previous.RecordedAt != item.RecordedAt || previous.TurnID != item.TurnID || !bytes.Equal(previous.Item, item.Item) {
				return errors.New("message ID already has different content")
			}
			continue
		}
		item.Sequence = len(existing) + len(pending) + 1
		encoded, err := json.Marshal(item)
		if err != nil {
			return err
		}
		data.Write(encoded)
		data.WriteByte('\n')
		pending[item.ID] = item
	}
	if data.Len() == 0 {
		return nil
	}
	if err := os.MkdirAll(s.Directory, 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(s.path(id), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err = f.Write(data.Bytes()); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	for id, item := range pending {
		existing[id] = item
	}
	return nil
}

func (s *Conversations) Contains(ctx context.Context, conversationID, itemID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return false, err
	}
	items, err := s.load(conversationID)
	if err != nil {
		return false, err
	}
	_, found := items[itemID]
	return found, nil
}

func (s *Conversations) read(ctx context.Context, id string) ([]conversation.Message, conversation.Activity, error) {
	if !conversation.ValidID(id) {
		return nil, conversation.Activity{}, errors.New("invalid conversation ID")
	}
	if strings.TrimSpace(s.Directory) == "" {
		return nil, conversation.Activity{}, errors.New("conversation directory is not configured")
	}
	messages, incomplete, err := readFile[conversation.Message](ctx, s.path(id))
	if errors.Is(err, os.ErrNotExist) {
		return nil, conversation.Activity{}, fmt.Errorf("%w: %s", conversation.ErrNotFound, id)
	}
	if err != nil {
		return nil, conversation.Activity{}, fmt.Errorf("read conversation %s: %w", id, err)
	}
	activity := conversation.Activity{Available: true, TotalItems: len(messages), IncompleteTail: incomplete}
	seen := make(map[string]bool, len(messages))
	for _, message := range messages {
		if err := ctx.Err(); err != nil {
			return nil, conversation.Activity{}, err
		}
		if message.ID == "" || message.Item == nil {
			return nil, conversation.Activity{}, errors.New("conversation item is missing id or item")
		}
		if seen[message.ID] {
			return nil, conversation.Activity{}, fmt.Errorf("duplicate conversation item ID: %s", message.ID)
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

func (s *Conversations) ReadContext(ctx context.Context, q conversation.Query) (conversation.Context, error) {
	if err := q.Validate(); err != nil {
		return conversation.Context{}, err
	}
	messages, activity, err := s.read(ctx, q.ConversationID)
	if err != nil {
		return conversation.Context{}, err
	}
	result := conversation.Context{ConversationID: q.ConversationID, AroundID: q.AroundID, Messages: messages, Activity: activity}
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
	return conversation.Context{}, fmt.Errorf("%w: %s", conversation.ErrItemNotFound, q.AroundID)
}

func (s *Conversations) Activity(ctx context.Context, ids []string) (map[string]conversation.Activity, error) {
	result := make(map[string]conversation.Activity, len(ids))
	for _, id := range ids {
		if _, found := result[id]; found {
			continue
		}
		_, activity, err := s.read(ctx, id)
		if errors.Is(err, conversation.ErrNotFound) {
			result[id] = conversation.Activity{Available: false}
			continue
		}
		if err != nil {
			return nil, err
		}
		result[id] = activity
	}
	return result, nil
}
