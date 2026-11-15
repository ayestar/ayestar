package conversation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"
)

type Message struct {
	ID         string          `json:"id"`
	Sequence   int             `json:"sequence"`
	RecordedAt string          `json:"recorded_at,omitempty"`
	TurnID     string          `json:"turn_id,omitempty"`
	Item       json.RawMessage `json:"item"`
}

type Store interface {
	Append(context.Context, string, []Message) error
	Contains(context.Context, string, string) (bool, error)
}

type JSONLStore struct {
	Directory     string
	mu            sync.Mutex
	conversations map[string]map[string]Message
}

var validID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,160}$`)

func (s *JSONLStore) load(id string) (map[string]Message, error) {
	if !validID.MatchString(id) {
		return nil, errors.New("invalid conversation ID")
	}
	if s.Directory == "" {
		return nil, errors.New("conversation directory is required")
	}
	if s.conversations == nil {
		s.conversations = make(map[string]map[string]Message)
	}
	if items, ok := s.conversations[id]; ok {
		return items, nil
	}
	data, err := os.ReadFile(filepath.Join(s.Directory, id+".jsonl"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	items := make(map[string]Message)
	for _, line := range bytes.Split(data, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var item Message
		if err := json.Unmarshal(line, &item); err != nil {
			return nil, fmt.Errorf("read conversation: %w", err)
		}
		items[item.ID] = item
	}
	s.conversations[id] = items
	return items, nil
}

func (s *JSONLStore) Append(ctx context.Context, id string, messages []Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	existing, err := s.load(id)
	if err != nil {
		return err
	}
	pending := make(map[string]Message)
	var data bytes.Buffer
	for _, item := range messages {
		if item.ID == "" || !json.Valid(item.Item) {
			return errors.New("message ID and valid item are required")
		}
		normalized, err := json.Marshal(item.Item)
		if err != nil {
			return err
		}
		item.Item = normalized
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
	f, err := os.OpenFile(filepath.Join(s.Directory, id+".jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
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

func (s *JSONLStore) Contains(ctx context.Context, conversationID, messageID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return false, err
	}
	items, err := s.load(conversationID)
	if err != nil {
		return false, err
	}
	_, found := items[messageID]
	return found, nil
}
