package activity

import (
	"context"
	"regexp"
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
