package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"mem/system/2/core/conversation"
	"mem/system/2/core/network"

	"github.com/jackc/pgx/v5"
)

type Conversations struct{ db *DB }

func (db *DB) Conversations() *Conversations { return &Conversations{db: db} }

func (s *Conversations) Append(ctx context.Context, id string, uploads []conversation.Upload) error {
	if !conversation.ValidID(id) {
		return errors.New("invalid conversation ID")
	}
	if len(uploads) == 0 {
		return nil
	}
	account := network.Account(ctx)
	ids := make([]string, 0, len(uploads))
	uploads = append([]conversation.Upload(nil), uploads...)
	for i, upload := range uploads {
		if upload.ID == "" || !json.Valid(upload.Item) {
			return errors.New("message ID and valid item are required")
		}
		compact, err := json.Marshal(upload.Item)
		if err != nil {
			return err
		}
		uploads[i].Item = compact
		ids = append(ids, upload.ID)
	}
	return s.db.inNetwork(ctx, func(tx pgx.Tx, network string) error {
		if err := lock(ctx, tx, network, "conversation:"+id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO conversation_contributors (network_id, conversation_id, contributor_id)
			VALUES ($1, $2, nullif($3::bigint, 0)) ON CONFLICT DO NOTHING`, network, id, account); err != nil {
			return err
		}
		contributor, err := conversationContributor(ctx, tx, network, id)
		if err != nil {
			return err
		}
		if contributor != account {
			return conversation.ErrContributor
		}
		rows, err := tx.Query(ctx, `
			SELECT id, coalesce(recorded_at, ''), coalesce(turn_id, ''), item::text
			FROM conversation_items WHERE network_id = $1 AND conversation_id = $2 AND id = ANY($3)`,
			network, id, ids)
		if err != nil {
			return err
		}
		existing := make(map[string]conversation.Upload)
		var stored conversation.Upload
		var item string
		if _, err := pgx.ForEachRow(rows, []any{&stored.ID, &stored.RecordedAt, &stored.TurnID, &item}, func() error {
			stored.Item = json.RawMessage(item)
			existing[stored.ID] = stored
			return nil
		}); err != nil {
			return err
		}
		var sequence int
		if err := tx.QueryRow(ctx, `SELECT coalesce(max(sequence), 0) FROM conversation_items WHERE network_id = $1 AND conversation_id = $2`, network, id).Scan(&sequence); err != nil {
			return err
		}
		for _, upload := range uploads {
			if previous, found := existing[upload.ID]; found {
				if previous.RecordedAt != upload.RecordedAt || previous.TurnID != upload.TurnID || !bytes.Equal(previous.Item, upload.Item) {
					return errors.New("message ID already has different content")
				}
				continue
			}
			sequence++
			if _, err := tx.Exec(ctx, `
				INSERT INTO conversation_items (network_id, conversation_id, id, sequence, recorded_at, turn_id, item)
				VALUES ($1, $2, $3, $4, nullif($5, ''), nullif($6, ''), $7::json)`,
				network, id, upload.ID, sequence, upload.RecordedAt, upload.TurnID, string(upload.Item)); err != nil {
				return err
			}
			existing[upload.ID] = upload
		}
		return nil
	})
}

func conversationContributor(ctx context.Context, tx pgx.Tx, network, id string) (int64, error) {
	var account int64
	err := tx.QueryRow(ctx, `SELECT coalesce(contributor_id, 0) FROM conversation_contributors
		WHERE network_id = $1 AND conversation_id = $2`, network, id).Scan(&account)
	return account, err
}

func (s *Conversations) Contains(ctx context.Context, conversationID, itemID string) (bool, error) {
	if !conversation.ValidID(conversationID) {
		return false, errors.New("invalid conversation ID")
	}
	var found bool
	err := s.db.inNetwork(ctx, func(tx pgx.Tx, network string) error {
		return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM conversation_items WHERE network_id = $1 AND conversation_id = $2 AND id = $3)`,
			network, conversationID, itemID).Scan(&found)
	})
	return found, err
}

func (s *Conversations) ReadContext(ctx context.Context, q conversation.Query) (conversation.Context, error) {
	if err := q.Validate(); err != nil {
		return conversation.Context{}, err
	}
	var result conversation.Context
	err := s.db.inNetwork(ctx, func(tx pgx.Tx, network string) error {
		messages, err := readTranscript(ctx, tx, network, q.ConversationID)
		if err != nil {
			return err
		}
		if len(messages) == 0 {
			return fmt.Errorf("%w: %s", conversation.ErrNotFound, q.ConversationID)
		}
		contributor, err := conversationContributor(ctx, tx, network, q.ConversationID)
		if err != nil {
			return err
		}
		result = conversation.Context{ConversationID: q.ConversationID, ContributorID: contributor, AroundID: q.AroundID, Messages: messages, Activity: activityOf(messages)}
		if q.AroundID == "" {
			return nil
		}
		for i, message := range messages {
			if message.ID != q.AroundID {
				continue
			}
			start := i - min(q.Before, i)
			end := i + 1 + min(q.After, len(messages)-i-1)
			result.Messages = messages[start:end]
			result.HasMoreBefore = start > 0
			result.HasMoreAfter = end < len(messages)
			return nil
		}
		return fmt.Errorf("%w: %s", conversation.ErrItemNotFound, q.AroundID)
	})
	if err != nil {
		return conversation.Context{}, err
	}
	return result, nil
}

func (s *Conversations) Activity(ctx context.Context, ids []string) (map[string]conversation.Activity, error) {
	result := make(map[string]conversation.Activity, len(ids))
	err := s.db.inNetwork(ctx, func(tx pgx.Tx, network string) error {
		for _, id := range ids {
			if _, done := result[id]; done {
				continue
			}
			if !conversation.ValidID(id) {
				return errors.New("invalid conversation ID")
			}
			messages, err := readTranscript(ctx, tx, network, id)
			if err != nil {
				return err
			}
			result[id] = activityOf(messages)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func readTranscript(ctx context.Context, tx pgx.Tx, network, id string) ([]conversation.Message, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, sequence, recorded_at, coalesce(turn_id, ''), item::text
		FROM conversation_items WHERE network_id = $1 AND conversation_id = $2
		ORDER BY sequence`, network, id)
	if err != nil {
		return nil, err
	}
	messages := make([]conversation.Message, 0)
	var message conversation.Message
	var recordedAt *string
	var item string
	_, err = pgx.ForEachRow(rows, []any{&message.ID, &message.Sequence, &recordedAt, &message.TurnID, &item}, func() error {
		current := message
		current.RecordedAt = nil
		decoder := json.NewDecoder(bytes.NewReader([]byte(item)))
		decoder.UseNumber()
		if err := decoder.Decode(&current.Item); err != nil {
			return fmt.Errorf("conversation item %s: %w", current.ID, err)
		}
		if recordedAt != nil {
			at, err := time.Parse(time.RFC3339Nano, *recordedAt)
			if err != nil {
				return fmt.Errorf("conversation item %s: %w", current.ID, err)
			}
			current.RecordedAt = &at
		}
		messages = append(messages, current)
		return nil
	})
	return messages, err
}

func activityOf(messages []conversation.Message) conversation.Activity {
	if len(messages) == 0 {
		return conversation.Activity{}
	}
	activity := conversation.Activity{Available: true, TotalItems: len(messages), LastItemID: messages[len(messages)-1].ID}
	for _, message := range messages {
		if message.RecordedAt != nil && (activity.LastRecordedAt == nil || message.RecordedAt.After(*activity.LastRecordedAt)) {
			at := *message.RecordedAt
			activity.LastRecordedAt = &at
		}
	}
	return activity
}
