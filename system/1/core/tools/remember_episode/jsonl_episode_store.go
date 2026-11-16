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
	"time"

	"github.com/gofrs/flock"
)

type JSONLEpisodeStore struct {
	Directory string
}

func (s *JSONLEpisodeStore) lock(ctx context.Context) (func(), error) {
	if strings.TrimSpace(s.Directory) == "" {
		return nil, errors.New("episode directory is required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(s.Directory, 0700); err != nil {
		return nil, err
	}
	lock := flock.New(filepath.Join(s.Directory, ".episodes.lock"), flock.SetPermissions(0600))
	acquired, err := lock.TryLockContext(ctx, 10*time.Millisecond)
	if err != nil || !acquired {
		_ = lock.Close()
		if err != nil {
			return nil, err
		}
		return nil, errors.New("could not acquire episode archive lock")
	}
	return func() { _ = lock.Close() }, nil
}

func (s *JSONLEpisodeStore) Save(ctx context.Context, episode Episode) error {
	if episode.ID == "" || strings.TrimSpace(episode.Content) == "" || episode.RecordedAt.IsZero() {
		return errors.New("episode ID, content, and recording time are required")
	}
	unlock, err := s.lock(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	path := filepath.Join(s.Directory, "episodes.jsonl")
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	validEnd := int64(0)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		var previous Episode
		err := decoder.Decode(&previous)
		if errors.Is(err, io.EOF) {
			validEnd = int64(len(data))
			break
		}
		if errors.Is(err, io.ErrUnexpectedEOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("read episode log: %w", err)
		}
		validEnd = decoder.InputOffset()
		if previous.ID == episode.ID {
			if previous.Content != episode.Content || !previous.RecordedAt.Equal(episode.RecordedAt) {
				return errors.New("episode ID already has different content or recording time")
			}
			return nil
		}
	}
	encoded, err := json.Marshal(episode)
	if err != nil {
		return fmt.Errorf("encode episode: %w", err)
	}
	encoded = append(encoded, '\n')
	if validEnd > 0 && data[validEnd-1] != '\n' {
		encoded = append([]byte{'\n'}, encoded...)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return fmt.Errorf("open episode log: %w", err)
	}
	defer file.Close()
	if validEnd < int64(len(data)) {
		if err := file.Truncate(validEnd); err != nil {
			return err
		}
	}
	if n, err := file.Write(encoded); err != nil {
		return fmt.Errorf("append episode: %w", err)
	} else if n != len(encoded) {
		return fmt.Errorf("append episode: %w", io.ErrShortWrite)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync episode log: %w", err)
	}
	return file.Close()
}

func (s *JSONLEpisodeStore) LinkConversation(ctx context.Context, id, conversationID, capturedAfter string) error {
	unlock, err := s.lock(ctx)
	if err != nil {
		return err
	}
	defer unlock()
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
