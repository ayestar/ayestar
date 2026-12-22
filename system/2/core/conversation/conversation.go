package conversation

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"time"
)

var (
	ErrNotFound     = errors.New("conversation not found")
	ErrItemNotFound = errors.New("conversation item not found")
	ErrContributor  = errors.New("only the contributor can append or link a conversation")
	validID         = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,160}$`)
)

type Message struct {
	ID         string         `json:"id"`
	Sequence   int            `json:"sequence"`
	RecordedAt *time.Time     `json:"recorded_at,omitempty"`
	TurnID     string         `json:"turn_id,omitempty"`
	Item       map[string]any `json:"item"`
}

type Activity struct {
	Available      bool       `json:"available"`
	TotalItems     int        `json:"total_items"`
	LastRecordedAt *time.Time `json:"last_recorded_at,omitempty"`
	LastItemID     string     `json:"last_item_id,omitempty"`
	IncompleteTail bool       `json:"incomplete_tail"`
}

type Upload struct {
	ID         string          `json:"id"`
	RecordedAt string          `json:"recorded_at,omitempty"`
	TurnID     string          `json:"turn_id,omitempty"`
	Item       json.RawMessage `json:"item"`
}

type Writer interface {
	Append(ctx context.Context, conversationID string, items []Upload) error
	Contains(ctx context.Context, conversationID, itemID string) (bool, error)
}

func ValidID(id string) bool { return validID.MatchString(id) }

type Query struct {
	ConversationID string `json:"conversation_id" jsonschema:"Conversation ID supplied by an episode."`
	AroundID       string `json:"around_id,omitempty" jsonschema:"Transcript item to center on, typically captured_after. Omit to read the entire conversation."`
	Before         int    `json:"before,omitempty" jsonschema:"Number of stored items before around_id. Defaults to zero; includes tool calls and results."`
	After          int    `json:"after,omitempty" jsonschema:"Number of stored items after around_id. Defaults to zero; includes tool calls and results."`
}

func (q Query) Validate() error {
	if !validID.MatchString(q.ConversationID) {
		return errors.New("invalid conversation ID")
	}
	if q.Before < 0 || q.After < 0 {
		return errors.New("before and after must be nonnegative")
	}
	if q.AroundID == "" && (q.Before != 0 || q.After != 0) {
		return errors.New("before and after require around_id")
	}
	return nil
}

type Context struct {
	ConversationID string    `json:"conversation_id"`
	ContributorID  int64     `json:"contributor_id,omitempty"`
	AroundID       string    `json:"around_id,omitempty"`
	Messages       []Message `json:"messages"`
	HasMoreBefore  bool      `json:"has_more_before"`
	HasMoreAfter   bool      `json:"has_more_after"`
	Activity       Activity  `json:"activity"`
}

type Reader interface {
	ReadContext(context.Context, Query) (Context, error)
	Activity(context.Context, []string) (map[string]Activity, error)
}
