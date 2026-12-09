package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"mem/system/2/core/semantic"

	"github.com/jackc/pgx/v5"
)

type Embeddings struct {
	db    *DB
	model semantic.Embedder
}

func (db *DB) Embeddings(model semantic.Embedder) *Embeddings {
	return &Embeddings{db: db, model: model}
}

func (s *Embeddings) Ensure(ctx context.Context, texts map[string]string) error {
	if s.model == nil {
		return errors.New("semantic search has no embedding model configured")
	}
	keys := make([]string, 0, len(texts))
	for key := range texts {
		keys = append(keys, key)
	}
	var missing []string
	err := s.db.inNetwork(ctx, func(tx pgx.Tx, network string) error {
		rows, err := tx.Query(ctx, `
			SELECT k FROM unnest($3::text[]) AS k
			WHERE NOT EXISTS (SELECT 1 FROM embeddings WHERE network_id = $1 AND model = $2 AND key = k)`,
			network, s.model.Key(), keys)
		if err != nil {
			return err
		}
		missing, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	if err != nil || len(missing) == 0 {
		return err
	}
	slices.Sort(missing)
	for batch := range slices.Chunk(missing, 32) {
		inputs := make([]string, len(batch))
		for i, key := range batch {
			inputs[i] = texts[key]
		}
		vectors, err := semantic.Embed(ctx, s.model, inputs)
		if err != nil {
			return err
		}
		literals := make([]string, len(vectors))
		for i, vector := range vectors {
			literals[i] = vectorLiteral(vector)
		}
		err = s.db.inNetwork(ctx, func(tx pgx.Tx, network string) error {
			_, err := tx.Exec(ctx, `
				INSERT INTO embeddings (network_id, model, key, embedding)
				SELECT $1, $2, k, v::vector FROM unnest($3::text[], $4::text[]) AS t(k, v)
				ON CONFLICT DO NOTHING`, network, s.model.Key(), batch, literals)
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Embeddings) Similarities(ctx context.Context, query []float32, texts map[string]string) (map[string]float64, error) {
	if err := s.Ensure(ctx, texts); err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(texts))
	for key := range texts {
		keys = append(keys, key)
	}
	scores := make(map[string]float64, len(keys))
	err := s.db.inNetwork(ctx, func(tx pgx.Tx, network string) error {
		rows, err := tx.Query(ctx, `
			SELECT key, 1 - (embedding <=> $4::vector) FROM embeddings
			WHERE network_id = $1 AND model = $2 AND key = ANY($3)`,
			network, s.model.Key(), keys, vectorLiteral(query))
		if err != nil {
			return err
		}
		var key string
		var score float64
		_, err = pgx.ForEachRow(rows, []any{&key, &score}, func() error {
			scores[key] = min(1, max(-1, score))
			return nil
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	if len(scores) != len(keys) {
		return nil, errors.New("embedding store is missing vectors it just ensured")
	}
	return scores, nil
}

func vectorLiteral(values []float32) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, v := range values {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "%g", v)
	}
	b.WriteByte(']')
	return b.String()
}
