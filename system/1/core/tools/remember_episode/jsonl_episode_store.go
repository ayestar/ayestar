package rememberepisode

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type JSONLEpisodeStore struct {
	Directory string
	mu        sync.Mutex
}

func (s *JSONLEpisodeStore) Save(ctx context.Context, episode Episode) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(s.Directory) == "" {
		return errors.New("episode directory is required")
	}
	data, err := json.Marshal(episode)
	if err != nil {
		return fmt.Errorf("encode episode: %w", err)
	}
	data = append(data, '\n')

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(s.Directory, 0700); err != nil {
		return fmt.Errorf("create episode directory: %w", err)
	}
	file, err := os.OpenFile(filepath.Join(s.Directory, "episodes.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return fmt.Errorf("open episode log: %w", err)
	}
	defer file.Close()
	if n, err := file.Write(data); err != nil {
		return fmt.Errorf("append episode: %w", err)
	} else if n != len(data) {
		return fmt.Errorf("append episode: %w", io.ErrShortWrite)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync episode log: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close episode log: %w", err)
	}
	return nil
}

// LinkConversation fills in integration-supplied context after remember returns.
// It does not change the episode's content or recording time.
func (s *JSONLEpisodeStore) LinkConversation(ctx context.Context, id, conversationID, capturedAfter string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	path := filepath.Join(s.Directory, "episodes.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var output bytes.Buffer
	found := false
	for _, line := range bytes.Split(data, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var episode Episode
		if err := json.Unmarshal(line, &episode); err != nil {
			return err
		}
		if episode.ID == id {
			if episode.ConversationID != "" {
				if episode.ConversationID != conversationID {
					return errors.New("episode already belongs to another conversation")
				}
				return nil // A repeated hook must not move the original capture point.
			}
			episode.ConversationID = conversationID
			episode.CapturedAfter = capturedAfter
			found = true
		}
		encoded, err := json.Marshal(episode)
		if err != nil {
			return err
		}
		output.Write(encoded)
		output.WriteByte('\n')
	}
	if !found {
		return errors.New("episode not found")
	}
	temp, err := os.CreateTemp(s.Directory, ".episodes-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	if _, err = temp.Write(output.Bytes()); err != nil {
		return err
	}
	if err = temp.Sync(); err != nil {
		return err
	}
	if err = temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}
