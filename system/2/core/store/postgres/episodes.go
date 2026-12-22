package postgres

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"mem/system/2/core/conversation"
	"mem/system/2/core/episode"
	"mem/system/2/core/network"

	"github.com/jackc/pgx/v5"
)

type Episodes struct{ db *DB }

func (db *DB) Episodes() *Episodes { return &Episodes{db: db} }

func (s *Episodes) Save(ctx context.Context, e episode.Episode) error {
	if e.ID == "" || strings.TrimSpace(e.Content) == "" || e.RecordedAt.IsZero() {
		return errors.New("episode ID, content, and recording time are required")
	}
	account := network.Account(ctx)
	return s.db.inNetwork(ctx, func(tx pgx.Tx, network string) error {
		tag, err := tx.Exec(ctx, `
			INSERT INTO episodes (network_id, id, content, recorded_at, conversation_id, captured_after, contributor_id)
			VALUES ($1, $2, $3, $4, nullif($5, ''), nullif($6, ''), nullif($7::bigint, 0))
			ON CONFLICT DO NOTHING`,
			network, e.ID, e.Content, e.RecordedAt, e.ConversationID, e.CapturedAfter, account)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			var content string
			var recordedAt time.Time
			var contributor int64
			err := tx.QueryRow(ctx, `
				SELECT content, recorded_at, coalesce(contributor_id, 0)
				FROM episodes WHERE network_id = $1 AND id = $2`, network, e.ID).Scan(&content, &recordedAt, &contributor)
			if err != nil {
				return err
			}
			if contributor != account || content != e.Content || !recordedAt.Equal(e.RecordedAt) {
				return errors.New("episode ID already has different contributor, content or recording time")
			}
			return nil
		}
		_, err = tx.Exec(ctx, `INSERT INTO pending_episodes (network_id, episode_id, recorded_at) VALUES ($1, $2, $3)`, network, e.ID, e.RecordedAt)
		return err
	})
}

func (s *Episodes) LinkConversation(ctx context.Context, id, conversationID, capturedAfter string) error {
	account := network.Account(ctx)
	return s.db.inNetwork(ctx, func(tx pgx.Tx, network string) error {
		var current *string
		var allowed bool
		err := tx.QueryRow(ctx, `
			SELECT e.conversation_id, coalesce(e.contributor_id, 0) = $4 AND coalesce(c.contributor_id, 0) = $4
			FROM episodes e JOIN conversation_contributors c ON c.network_id = e.network_id AND c.conversation_id = $3
			WHERE e.network_id = $1 AND e.id = $2 FOR UPDATE OF e`, network, id, conversationID, account).Scan(&current, &allowed)
		if errors.Is(err, pgx.ErrNoRows) {
			return errors.New("episode not found")
		}
		if err != nil {
			return err
		}
		if !allowed {
			return conversation.ErrContributor
		}
		if current != nil {
			if *current != conversationID {
				return errors.New("episode already belongs to another conversation")
			}
			return nil
		}
		_, err = tx.Exec(ctx, `UPDATE episodes SET conversation_id = $3, captured_after = $4 WHERE network_id = $1 AND id = $2`,
			network, id, conversationID, capturedAfter)
		return err
	})
}

func (s *Episodes) Read(ctx context.Context, q episode.Query) (episode.Result, error) {
	if err := q.Validate(); err != nil {
		return episode.Result{}, err
	}
	result := episode.Result{Episodes: []episode.Episode{}}
	err := s.db.inNetwork(ctx, func(tx pgx.Tx, network string) error {
		where := []string{"network_id = $1"}
		args := []any{network}
		param := func(value any) string {
			args = append(args, value)
			return "$" + strconv.Itoa(len(args))
		}
		if len(q.IDs) > 0 {
			resolved, missing, err := resolveEpisodeIDs(ctx, tx, network, q.IDs)
			if err != nil {
				return err
			}
			if len(missing) > 0 {
				result.MissingIDs = missing
			}
			ids := make([]string, 0, len(resolved))
			for _, id := range resolved {
				ids = append(ids, id)
			}
			where = append(where, "id = ANY("+param(ids)+")")
		}
		if q.ConversationID != "" {
			where = append(where, "conversation_id = "+param(q.ConversationID))
		}
		if q.Since != nil {
			where = append(where, "recorded_at >= "+param(*q.Since))
		}
		if q.Until != nil {
			where = append(where, "recorded_at <= "+param(*q.Until))
		}
		if q.Phrase != "" {
			where = append(where, "strpos(lower(content), "+param(strings.ToLower(q.Phrase))+") > 0")
		}
		for _, word := range strings.Fields(strings.ToLower(q.Query)) {
			where = append(where, "strpos(lower(content), "+param(word)+") > 0")
		}
		filter := strings.Join(where, " AND ")
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM episodes WHERE `+filter, args...).Scan(&result.TotalMatching); err != nil {
			return err
		}
		limit := "ALL"
		if q.Limit > 0 {
			limit = param(q.Limit)
		}
		offset := param(q.Offset)
		order := "seq"
		if q.NewestFirst {
			order = "recorded_at DESC, seq DESC"
		}
		rows, err := tx.Query(ctx, `
			WITH archive AS (
				SELECT *, count(*) OVER (PARTITION BY left(id, `+strconv.Itoa(episode.PrefixLength)+`)) AS prefix_count
				FROM episodes WHERE network_id = $1
			)
			SELECT id, content, recorded_at, coalesce(conversation_id, ''), coalesce(captured_after, ''), coalesce(contributor_id, 0), prefix_count
			FROM archive WHERE `+filter+`
			ORDER BY `+order+` OFFSET `+offset+` LIMIT `+limit, args...)
		if err != nil {
			return err
		}
		var e episode.Episode
		var prefixCount int
		_, err = pgx.ForEachRow(rows, []any{&e.ID, &e.Content, &e.RecordedAt, &e.ConversationID, &e.CapturedAfter, &e.ContributorID, &prefixCount}, func() error {
			e.RecordedAt = e.RecordedAt.UTC()
			e.Citation = episode.Citation(e.ID, prefixCount > 1)
			result.Episodes = append(result.Episodes, e)
			return nil
		})
		return err
	})
	if err != nil {
		return episode.Result{}, err
	}
	end := min(q.Offset, result.TotalMatching) + len(result.Episodes)
	result.HasMore = end < result.TotalMatching
	if result.HasMore {
		result.NextOffset = &end
	}
	return result, nil
}

func resolveEpisodeIDs(ctx context.Context, tx pgx.Tx, network string, refs []string) (map[string]string, []string, error) {
	prefixes := make([]string, 0, len(refs))
	for _, ref := range refs {
		prefixes = append(prefixes, ref[:min(len(ref), episode.PrefixLength)])
	}
	rows, err := tx.Query(ctx, `SELECT id FROM episodes WHERE network_id = $1 AND (id = ANY($2) OR left(id, $3) = ANY($4))`,
		network, refs, episode.PrefixLength, prefixes)
	if err != nil {
		return nil, nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, nil, err
	}
	candidates := make([]episode.Episode, len(ids))
	for i, id := range ids {
		candidates[i].ID = id
	}
	return episode.ResolveIDs(refs, candidates)
}
