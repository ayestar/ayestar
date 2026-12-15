package postgres

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"mem/system/2/core/semantic"
	"mem/system/2/core/wiki"

	"github.com/jackc/pgx/v5"
)

type Wikis struct {
	db      *DB
	model   semantic.Embedder
	vectors semantic.VectorStore
}

func (db *DB) Wikis(model semantic.Embedder) *Wikis {
	return &Wikis{db: db, model: model, vectors: db.Embeddings(model)}
}

func (s *Wikis) pages(ctx context.Context) (wiki.Pages, error) {
	var pages wiki.Pages
	err := s.db.inNetwork(ctx, func(tx pgx.Tx, network string) error {
		var err error
		pages, err = loadWikis(ctx, tx, network)
		return err
	})
	return pages, err
}

func loadWikis(ctx context.Context, tx pgx.Tx, network string) (wiki.Pages, error) {
	rows, err := tx.Query(ctx, `SELECT id, content, created_at, updated_at FROM wikis WHERE network_id = $1`, network)
	if err != nil {
		return nil, err
	}
	pages := make(wiki.Pages)
	var id, content string
	var createdAt, updatedAt time.Time
	_, err = pgx.ForEachRow(rows, []any{&id, &content, &createdAt, &updatedAt}, func() error {
		page, err := wiki.Parse(id, content)
		if err != nil {
			return err
		}
		page.CreatedAt = createdAt.UTC().Format(time.RFC3339Nano)
		page.UpdatedAt = updatedAt.UTC().Format(time.RFC3339Nano)
		pages[id] = page
		return nil
	})
	return pages, err
}

func (s *Wikis) Get(ctx context.Context, ids []string) (wiki.GetResult, error) {
	pages, err := s.pages(ctx)
	if err != nil {
		return wiki.GetResult{}, err
	}
	return pages.Get(ids)
}

func (s *Wikis) Save(ctx context.Context, change wiki.Change) (wiki.SaveResult, error) {
	var result wiki.SaveResult
	err := s.db.inNetwork(ctx, func(tx pgx.Tx, network string) error {
		if err := lock(ctx, tx, network, "wikis"); err != nil {
			return err
		}
		pages, err := loadWikis(ctx, tx, network)
		if err != nil {
			return err
		}
		var page wiki.Wiki
		page, result, err = pages.Apply(change, time.Now().Truncate(time.Microsecond))
		if err != nil || !result.Changed {
			return err
		}
		createdAt, err := time.Parse(time.RFC3339Nano, page.CreatedAt)
		if err != nil {
			return err
		}
		updatedAt, err := time.Parse(time.RFC3339Nano, page.UpdatedAt)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO wikis (network_id, id, content, created_at, updated_at) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (network_id, id) DO UPDATE SET content = excluded.content, updated_at = excluded.updated_at`,
			network, page.ID, page.Content, createdAt, updatedAt)
		return err
	})
	if err != nil {
		return wiki.SaveResult{}, err
	}
	if result.Changed {
		s.WarmSearch(ctx)
	}
	return result, nil
}

func (s *Wikis) Delete(ctx context.Context, id, expectedFingerprint string) error {
	return s.db.inNetwork(ctx, func(tx pgx.Tx, network string) error {
		if err := lock(ctx, tx, network, "wikis"); err != nil {
			return err
		}
		var content string
		err := tx.QueryRow(ctx, `SELECT content FROM wikis WHERE network_id = $1 AND id = $2 FOR UPDATE`, network, id).Scan(&content)
		if errors.Is(err, pgx.ErrNoRows) {
			return wiki.ErrConflict
		}
		if err != nil {
			return err
		}
		page, err := wiki.Parse(id, content)
		if err != nil {
			return err
		}
		if page.Fingerprint != expectedFingerprint {
			return wiki.ErrConflict
		}
		_, err = tx.Exec(ctx, `DELETE FROM wikis WHERE network_id = $1 AND id = $2`, network, id)
		return err
	})
}

func (s *Wikis) Search(ctx context.Context, query wiki.SearchQuery) (wiki.SearchResult, error) {
	if err := query.Validate(); err != nil {
		return wiki.SearchResult{}, err
	}
	pages, err := s.pages(ctx)
	if err != nil {
		return wiki.SearchResult{}, err
	}
	var similarities map[string]float64
	if strings.TrimSpace(query.Query) != "" && len(pages) > 0 {
		vector, err := query.QueryVector(ctx, s.model)
		if err != nil {
			return wiki.SearchResult{}, err
		}
		similarities, err = s.vectors.Similarities(ctx, vector, pages.SectionTexts())
		if err != nil {
			return wiki.SearchResult{}, err
		}
	}
	return pages.Search(query, similarities)
}

func (s *Wikis) WarmSearch(ctx context.Context) {
	if s.model == nil {
		return
	}
	pages, err := s.pages(ctx)
	if err == nil {
		err = s.vectors.Ensure(ctx, pages.SectionTexts())
	}
	if err != nil {
		log.Printf("refresh wiki embeddings: %v", err)
	}
}
