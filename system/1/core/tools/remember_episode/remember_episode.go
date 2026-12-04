package rememberepisode

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	archive "mem/system/2/core/episode"
)

const RememberEpisodeName = "remember"

const RememberEpisodeDescription = `
Save a meaningful piece of an ongoing or completed experience: an observation, preference, concern, relationship, developing plan, decision, or attempt and its result.
Use proactively as meaningful context emerges, including new revelations about a topic already remembered. There is no per-turn quota.
Supply content as a short, concrete memory note. For example: "Considering a Honda on brother's recommendation; he works on cars."
Keep together the details you would look for together later. When a conversation moves between separate experiences, remember each in its own note. Describe what actually happened, to whom, and the details that distinguish it from a similar experience. Keep the original degree of certainty. Words such as "considering," "tried," and "decided" express the status; avoid dialogue, conversational narration, and commentary about what has or has not been said.
Each call creates a new chunk. The system handles IDs, timestamps, conversation references, and later reconciliation. Capture briefly and continue.
`

type RememberEpisodeInput struct {
	Content string `json:"content" jsonschema:"A short, concrete memory note preserving what matters from the experience."`
}

type Episode struct {
	ID             string    `json:"id"`
	Content        string    `json:"content"`
	RecordedAt     time.Time `json:"recorded_at"`
	ConversationID string    `json:"conversation_id,omitempty"`
	CapturedAfter  string    `json:"captured_after,omitempty"`
}

type EpisodeStore interface {
	Save(context.Context, archive.Episode) error
}

type RememberEpisode struct {
	Store EpisodeStore
}

// tool's execution
func (t RememberEpisode) Execute(ctx context.Context, in RememberEpisodeInput) (Episode, error) {
	if err := ctx.Err(); err != nil {
		return Episode{}, err
	}
	if strings.TrimSpace(in.Content) == "" {
		return Episode{}, errors.New("content must describe an experience")
	}
	if t.Store == nil {
		return Episode{}, errors.New("episode store is not configured")
	}

	// generate random id
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return Episode{}, fmt.Errorf("generate episode ID: %w", err)
	}

	// instantiate episode with recorded time
	episode := Episode{
		ID: hex.EncodeToString(id[:]), Content: in.Content,
		RecordedAt: time.Now().UTC().Truncate(time.Microsecond),
	}

	// save
	if err := t.Store.Save(ctx, archive.Episode{ID: episode.ID, Content: episode.Content, RecordedAt: episode.RecordedAt}); err != nil {
		return Episode{}, fmt.Errorf("save episode: %w", err)
	}
	return episode, nil
}
