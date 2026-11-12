// JSONLEpisodeStore appends episodic chunks to a local JSONL file.
package rememberepisode

import (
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

// Use one shared store per server. The mutex serializes concurrent tool calls.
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
