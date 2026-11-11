package rememberepisode

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

const RememberEpisodeName = "remember"

const RememberEpisodeDescription = `
Save a piece of an ongoing or completed experience worth remembering.
Can include anything that would likely be helpful to remeber for future sessions.
Should be modeled by human thinking... you're a human, what important chunks of info would you remeber instinctively?
Use proactively when the conversation reveals a meaningful observation, decision, concern, or attempt and its result that would help in a future interaction; do not wait for an explicit request to remember.
Supply a concise account in content. Each call creates a new episodic chunk.
Preserve uncertainty: a question or contemplated action is not a decision or completed action.
Chunks are routinely reconciled and processed into long term storage, a process you can trust and don't need to worry about.
`

type RememberEpisodeInput struct {
	Content string `json:"content" jsonschema:"What happened, with enough context to understand it later."`
}

type Episode struct {
	ID         string    `json:"id"`
	Content    string    `json:"content"`
	RecordedAt time.Time `json:"recorded_at"`
}

// abstract store. right now we're using the json episode store
type EpisodeStore interface {
	Save(context.Context, Episode) error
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
		RecordedAt: time.Now().UTC(),
	}

	// save
	if err := t.Store.Save(ctx, episode); err != nil {
		return Episode{}, fmt.Errorf("save episode: %w", err)
	}
	return episode, nil
}
