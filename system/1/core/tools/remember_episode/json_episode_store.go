// super simple Episode Store used for testing
// implements the EpisodeStore interface through its Save func, which simply writes the episode to a json blob to the supplied directory
package rememberepisode

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type JSONEpisodeStore struct {
	Directory string
}

func (s *JSONEpisodeStore) Save(ctx context.Context, episode Episode) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(s.Directory) == "" {
		return errors.New("episode directory is required")
	}
	id, err := hex.DecodeString(episode.ID)
	if err != nil || len(id) != 16 {
		return errors.New("episode ID must be 32 hexadecimal characters")
	}
	data, err := json.MarshalIndent(episode, "", "  ")
	if err != nil {
		return fmt.Errorf("encode episode: %w", err)
	}
	if err := os.MkdirAll(s.Directory, 0700); err != nil {
		return fmt.Errorf("create episode directory: %w", err)
	}
	file, err := os.CreateTemp(s.Directory, ".episode-*.tmp")
	if err != nil {
		return fmt.Errorf("create episode file: %w", err)
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if _, err := file.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("write episode: %w", err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync episode: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close episode: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Link(file.Name(), filepath.Join(s.Directory, episode.ID+".json")); err != nil {
		return fmt.Errorf("publish episode: %w", err)
	}
	return nil
}
