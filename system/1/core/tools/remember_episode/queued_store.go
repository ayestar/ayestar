package rememberepisode

import (
	"context"
	"errors"
	"fmt"
)

type Enqueuer interface {
	Enqueue(context.Context, string) error
}

type QueuedStore struct {
	Archive EpisodeStore
	Pending Enqueuer
}

func (s *QueuedStore) Save(ctx context.Context, episode Episode) error {
	if s.Archive == nil || s.Pending == nil {
		return errors.New("episode archive and pending store are required")
	}
	if err := s.Archive.Save(ctx, episode); err != nil {
		return err
	}
	if err := s.Pending.Enqueue(ctx, episode.ID); err != nil {
		return fmt.Errorf("episode %s stored; enqueue pending work: %w", episode.ID, err)
	}
	return nil
}
