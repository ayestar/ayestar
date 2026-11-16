package pending

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"mem/system/2/core/episode"

	"github.com/gofrs/flock"
)

type FileStore struct {
	Path     string
	Episodes episode.Reader
	now      func() time.Time
}

type lease struct {
	ID        string    `json:"id"`
	Owner     string    `json:"owner"`
	ExpiresAt time.Time `json:"expires_at"`
}

type entry struct {
	RecordedAt time.Time `json:"recorded_at"`
	Claim      *lease    `json:"claim,omitempty"`
}

type state struct {
	Cursor  int              `json:"cursor"`
	Pending map[string]entry `json:"pending"`
}

func (s *FileStore) time() time.Time {
	if s.now != nil {
		return s.now().UTC()
	}
	return time.Now().UTC()
}

func (s *FileStore) update(ctx context.Context, change func(*state, time.Time) (bool, error)) error {
	if strings.TrimSpace(s.Path) == "" || s.Episodes == nil {
		return errors.New("pending file and episode reader are required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0700); err != nil {
		return err
	}
	lock := flock.New(s.Path+".lock", flock.SetPermissions(0600))
	defer lock.Close()
	acquired, err := lock.TryLockContext(ctx, 10*time.Millisecond)
	if err != nil {
		return err
	}
	if !acquired {
		return errors.New("could not acquire pending episode lock")
	}
	data, err := os.ReadFile(s.Path)
	missing := errors.Is(err, os.ErrNotExist)
	if err != nil && !missing {
		return err
	}
	current := state{Pending: make(map[string]entry)}
	if !missing {
		if err := json.Unmarshal(data, &current); err != nil {
			return fmt.Errorf("read pending episodes: %w", err)
		}
		if current.Cursor < 0 || current.Pending == nil {
			return errors.New("invalid pending episode state")
		}
	}
	source, err := s.Episodes.Read(ctx, episode.Query{Offset: current.Cursor})
	if err != nil {
		return fmt.Errorf("read episode source: %w", err)
	}
	if current.Cursor > source.TotalMatching {
		return errors.New("episode source was truncated; cannot safely advance pending work")
	}
	if source.HasMore || len(source.Episodes) != source.TotalMatching-current.Cursor {
		return errors.New("pending file backend requires the complete source tail in append order")
	}
	changed := missing || current.Cursor != source.TotalMatching
	for _, e := range source.Episodes {
		if e.ID == "" || e.RecordedAt.IsZero() {
			return errors.New("episode source is missing an ID or recording time")
		}
		if _, exists := current.Pending[e.ID]; exists {
			return fmt.Errorf("episode source repeated ID %s", e.ID)
		}
		current.Pending[e.ID] = entry{RecordedAt: e.RecordedAt}
	}
	current.Cursor = source.TotalMatching
	now := s.time()
	for id, e := range current.Pending {
		if id == "" || e.RecordedAt.IsZero() {
			return errors.New("invalid pending episode reference")
		}
		if e.Claim != nil && !now.Before(e.Claim.ExpiresAt) {
			e.Claim = nil
			current.Pending[id] = e
			changed = true
		}
	}
	modified, err := change(&current, now)
	if err != nil {
		return err
	}
	if !changed && !modified {
		return nil
	}
	return s.write(ctx, current)
}

func (s *FileStore) write(ctx context.Context, current state) error {
	file, err := os.CreateTemp(filepath.Dir(s.Path), ".pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := json.NewEncoder(file).Encode(current); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(file.Name(), s.Path)
}

func (s *FileStore) Enqueue(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("episode ID is required")
	}
	return s.update(ctx, func(current *state, _ time.Time) (bool, error) {
		if _, exists := current.Pending[id]; exists {
			return false, nil
		}
		found, err := s.Episodes.Read(ctx, episode.Query{IDs: []string{id}})
		if err != nil {
			return false, err
		}
		for _, e := range found.Episodes {
			if e.ID == id {
				return false, nil
			}
		}
		return false, fmt.Errorf("cannot enqueue missing episode %s", id)
	})
}

func (s *FileStore) List(ctx context.Context) ([]Reference, error) {
	result := make([]Reference, 0)
	err := s.update(ctx, func(current *state, _ time.Time) (bool, error) {
		for id, e := range current.Pending {
			if e.Claim == nil {
				result = append(result, Reference{EpisodeID: id, RecordedAt: e.RecordedAt})
			}
		}
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].RecordedAt.Equal(result[j].RecordedAt) {
			return result[i].EpisodeID < result[j].EpisodeID
		}
		return result[i].RecordedAt.Before(result[j].RecordedAt)
	})
	return result, nil
}

func selectedIDs(ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, errors.New("select at least one episode")
	}
	seen := make(map[string]bool, len(ids))
	result := make([]string, 0, len(ids))
	for _, id := range ids {
		if strings.TrimSpace(id) == "" {
			return nil, errors.New("episode IDs must not be blank")
		}
		if !seen[id] {
			result = append(result, id)
			seen[id] = true
		}
	}
	return result, nil
}

func (s *FileStore) Claim(ctx context.Context, ids []string, owner string, lifetime time.Duration) (Claim, error) {
	selected, err := selectedIDs(ids)
	if err != nil {
		return Claim{}, err
	}
	if strings.TrimSpace(owner) == "" || lifetime <= 0 {
		return Claim{}, errors.New("claim owner and positive lifetime are required")
	}
	var result Claim
	err = s.update(ctx, func(current *state, now time.Time) (bool, error) {
		for _, id := range selected {
			e, exists := current.Pending[id]
			if !exists || e.Claim != nil {
				return false, fmt.Errorf("%w: %s", ErrUnavailable, id)
			}
		}
		var token [16]byte
		if _, err := rand.Read(token[:]); err != nil {
			return false, err
		}
		result = Claim{ID: hex.EncodeToString(token[:]), Owner: owner, EpisodeIDs: selected, ExpiresAt: now.Add(lifetime)}
		for _, id := range selected {
			e := current.Pending[id]
			e.Claim = &lease{ID: result.ID, Owner: owner, ExpiresAt: result.ExpiresAt}
			current.Pending[id] = e
		}
		return true, nil
	})
	if err != nil {
		return Claim{}, err
	}
	return result, nil
}

func validateClaim(claim Claim) ([]string, error) {
	if claim.ID == "" || strings.TrimSpace(claim.Owner) == "" {
		return nil, errors.New("claim ID and owner are required")
	}
	return selectedIDs(claim.EpisodeIDs)
}

func (s *FileStore) changeClaim(ctx context.Context, claim Claim, operation string, lifetime time.Duration) (Claim, error) {
	ids, err := validateClaim(claim)
	if err != nil {
		return Claim{}, err
	}
	result := claim
	err = s.update(ctx, func(current *state, now time.Time) (bool, error) {
		for _, id := range ids {
			e, exists := current.Pending[id]
			if !exists && operation != "renew" {
				continue
			}
			if !exists || e.Claim == nil || e.Claim.ID != claim.ID || e.Claim.Owner != claim.Owner {
				return false, fmt.Errorf("%w: %s", ErrClaimLost, id)
			}
		}
		modified := false
		for _, id := range ids {
			e, exists := current.Pending[id]
			if !exists {
				continue
			}
			switch operation {
			case "complete":
				delete(current.Pending, id)
			case "release":
				e.Claim = nil
				current.Pending[id] = e
			case "renew":
				result.ExpiresAt = now.Add(lifetime)
				e.Claim.ExpiresAt = result.ExpiresAt
				current.Pending[id] = e
			}
			modified = true
		}
		return modified, nil
	})
	if err != nil {
		return Claim{}, err
	}
	return result, nil
}

func (s *FileStore) Renew(ctx context.Context, claim Claim, lifetime time.Duration) (Claim, error) {
	if lifetime <= 0 {
		return Claim{}, errors.New("positive claim lifetime is required")
	}
	return s.changeClaim(ctx, claim, "renew", lifetime)
}

func (s *FileStore) Complete(ctx context.Context, claim Claim) error {
	_, err := s.changeClaim(ctx, claim, "complete", 0)
	return err
}

func (s *FileStore) Release(ctx context.Context, claim Claim) error {
	_, err := s.changeClaim(ctx, claim, "release", 0)
	return err
}
