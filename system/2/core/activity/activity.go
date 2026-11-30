package activity

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Event struct {
	At        time.Time  `json:"at"`
	RunID     string     `json:"run_id"`
	Dreamer   string     `json:"dreamer"`
	Reason    string     `json:"reason"`
	Status    string     `json:"status"`
	Pending   int        `json:"pending_episodes,omitempty"`
	Harness   string     `json:"harness,omitempty"`
	Model     string     `json:"model,omitempty"`
	SessionID string     `json:"session_id,omitempty"`
	CostUSD   *float64   `json:"cost_usd,omitempty"`
	StartedAt *time.Time `json:"started_at,omitempty"`
	Report    string     `json:"report,omitempty"`
}

var runID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func (e Event) Valid() bool {
	if !runID.MatchString(e.RunID) || e.At.IsZero() || e.Dreamer == "" || e.Reason == "" || e.Pending < 0 || (e.CostUSD != nil && *e.CostUSD < 0) {
		return false
	}
	switch e.Status {
	case "started", "completed", "failed", "canceled", "triggered":
		return true
	}
	return false
}

type Store interface {
	Record(context.Context, Event) error
	Recent(context.Context, int) ([]Event, error)
}

type FileStore struct{ Directory string }

func (s FileStore) Record(ctx context.Context, event Event) error {
	if !event.Valid() {
		return errors.New("invalid Dreamer event")
	}
	if err := os.MkdirAll(s.Directory, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(s.Directory, ".event-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err := json.NewEncoder(f).Encode(event); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	name := event.At.UTC().Format("20060102T150405.000000000Z") + "-" + event.RunID + "-" + event.Status + ".json"
	return os.Rename(f.Name(), filepath.Join(s.Directory, name))
}

func (s FileStore) Recent(ctx context.Context, limit int) ([]Event, error) {
	events := make([]Event, 0)
	entries, err := os.ReadDir(s.Directory)
	if errors.Is(err, os.ErrNotExist) {
		return events, nil
	}
	if err != nil {
		return nil, err
	}
	// ReadDir sorts filenames; their UTC prefixes sort in event order.
	for i := len(entries) - 1; i >= 0 && len(events) < limit; i-- {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := entries[i].Name()
		if !strings.HasSuffix(name, ".json") || entries[i].IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.Directory, name))
		if err != nil {
			return nil, err
		}
		var event Event
		if err = json.Unmarshal(data, &event); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, nil
}
