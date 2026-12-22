package episode

import (
	"context"
	"errors"
	"strings"
	"time"
)

type Episode struct {
	ID             string    `json:"id"`
	ContributorID  int64     `json:"contributor_id,omitempty" jsonschema:"Account that contributed the memory. The memory may describe someone else."`
	Content        string    `json:"content"`
	Citation       string    `json:"citation,omitempty" jsonschema:"Ready-to-use episode citation for a wiki footnote definition. Copy this value verbatim; the backend resolves it to the full episode ID when saving."`
	RecordedAt     time.Time `json:"recorded_at"`
	ConversationID string    `json:"conversation_id,omitempty"`
	CapturedAfter  string    `json:"captured_after,omitempty"`
}

type Query struct {
	NewestFirst    bool       `json:"newest_first,omitempty" jsonschema:"Order by recording time descending before pagination. Defaults to source order."`
	IDs            []string   `json:"ids,omitempty" jsonschema:"Only include these full episode IDs or unique ID prefixes of at least eight characters. Omit to browse. Ambiguous prefixes are rejected."`
	Query          string     `json:"query,omitempty" jsonschema:"Case-insensitive keyword search; every whitespace-separated word must occur in the content."`
	Phrase         string     `json:"phrase,omitempty" jsonschema:"Only include episodes containing this exact phrase, ignoring case."`
	ConversationID string     `json:"conversation_id,omitempty" jsonschema:"Only include episodes from this conversation."`
	Since          *time.Time `json:"since,omitempty" jsonschema:"Include episodes recorded at or after this RFC3339 timestamp."`
	Until          *time.Time `json:"until,omitempty" jsonschema:"Include episodes recorded at or before this RFC3339 timestamp."`
	Offset         int        `json:"offset,omitempty" jsonschema:"Skip this many matching episodes. Defaults to zero."`
	Limit          int        `json:"limit,omitempty" jsonschema:"Maximum episodes to return. Zero or omitted returns all matches; this controls response size only."`
}

func (q Query) Validate() error {
	if q.Offset < 0 || q.Limit < 0 {
		return errors.New("offset and limit must be nonnegative")
	}
	if q.Since != nil && q.Until != nil && q.Until.Before(*q.Since) {
		return errors.New("until must not precede since")
	}
	for _, id := range q.IDs {
		if strings.TrimSpace(id) == "" {
			return errors.New("episode IDs must not be blank")
		}
	}
	return nil
}

type Result struct {
	Episodes       []Episode `json:"episodes"`
	TotalMatching  int       `json:"total_matching"`
	MissingIDs     []string  `json:"missing_ids,omitempty"`
	HasMore        bool      `json:"has_more"`
	NextOffset     *int      `json:"next_offset,omitempty"`
	IncompleteTail bool      `json:"incomplete_tail"`
}

type Reader interface {
	Read(context.Context, Query) (Result, error)
}
