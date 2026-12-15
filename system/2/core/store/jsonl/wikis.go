package jsonl

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mem/system/2/core/semantic"
	"mem/system/2/core/wiki"
)

type Wikis struct {
	Directory  string
	Embeddings semantic.Embedder
}

func (s *Wikis) vectors() semantic.VectorStore {
	return Embeddings{Directory: s.Directory, Model: s.Embeddings}
}

// load wikis (.wiki) files
func (s *Wikis) load(ctx context.Context) (wiki.Pages, map[string]string, error) {
	entries, err := os.ReadDir(s.Directory)
	if err != nil {
		return nil, nil, err
	}
	pages := make(wiki.Pages)
	paths := make(map[string]string)
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".wiki") {
			continue
		}
		path := filepath.Join(s.Directory, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, err
		}
		page, err := wiki.ParseFile(string(data))
		if err != nil {
			return nil, nil, fmt.Errorf("read %s: %w", entry.Name(), err)
		}
		if page.UpdatedAt == "" {
			info, err := entry.Info()
			if err != nil {
				return nil, nil, err
			}
			page.UpdatedAt = info.ModTime().UTC().Format(time.RFC3339Nano)
		}
		if _, exists := pages[page.ID]; exists {
			return nil, nil, fmt.Errorf("duplicate wiki ID: %s", page.ID)
		}
		pages[page.ID] = page
		paths[page.ID] = path
	}
	return pages, paths, nil
}

// unlock and load wikis
func (s *Wikis) snapshot(ctx context.Context) (wiki.Pages, error) {
	unlock, err := lock(ctx, s.Directory, ".lock", false)
	if err != nil {
		return nil, err
	}
	defer unlock()
	pages, _, err := s.load(ctx)
	return pages, err
}

func (s *Wikis) Get(ctx context.Context, ids []string) (wiki.GetResult, error) {
	pages, err := s.snapshot(ctx)
	if err != nil {
		return wiki.GetResult{}, err
	}
	return pages.Get(ids)
}

func (s *Wikis) Save(ctx context.Context, change wiki.Change) (wiki.SaveResult, error) {
	result, err := s.save(ctx, change)
	if err == nil && result.Changed {
		s.WarmSearch(ctx)
	}
	return result, err
}

func (s *Wikis) save(ctx context.Context, change wiki.Change) (wiki.SaveResult, error) {
	unlock, err := lock(ctx, s.Directory, ".lock", true)
	if err != nil {
		return wiki.SaveResult{}, err
	}
	defer unlock()
	pages, paths, err := s.load(ctx)
	if err != nil {
		return wiki.SaveResult{}, err
	}
	page, result, err := pages.Apply(change, time.Now())
	if err != nil || !result.Changed {
		return result, err
	}
	path, exists := paths[page.ID]
	if !exists {
		path = filepath.Join(s.Directory, page.ID+".wiki")
		if _, err := os.Stat(path); err == nil {
			return wiki.SaveResult{}, fmt.Errorf("%w: filename belongs to a different wiki ID", wiki.ErrConflict)
		} else if !errors.Is(err, os.ErrNotExist) {
			return wiki.SaveResult{}, err
		}
	}
	if err := writeAtomic(ctx, path, []byte(wiki.EncodeFile(page))); err != nil {
		return wiki.SaveResult{}, err
	}
	return result, nil
}

func (s *Wikis) Delete(ctx context.Context, id, expectedFingerprint string) error {
	unlock, err := lock(ctx, s.Directory, ".lock", true)
	if err != nil {
		return err
	}
	defer unlock()
	pages, paths, err := s.load(ctx)
	if err != nil {
		return err
	}
	if page, ok := pages[id]; !ok || page.Fingerprint != expectedFingerprint {
		return wiki.ErrConflict
	}
	return os.Remove(paths[id])
}

func (s *Wikis) Search(ctx context.Context, query wiki.SearchQuery) (wiki.SearchResult, error) {
	if err := query.Validate(); err != nil {
		return wiki.SearchResult{}, err
	}
	pages, err := s.snapshot(ctx)
	if err != nil {
		return wiki.SearchResult{}, err
	}
	var similarities map[string]float64
	if strings.TrimSpace(query.Query) != "" && len(pages) > 0 {
		vector, err := query.QueryVector(ctx, s.Embeddings)
		if err != nil {
			return wiki.SearchResult{}, err
		}
		similarities, err = s.vectors().Similarities(ctx, vector, pages.SectionTexts())
		if err != nil {
			return wiki.SearchResult{}, err
		}
	}
	return pages.Search(query, similarities)
}

func (s *Wikis) WarmSearch(ctx context.Context) {
	if s.Embeddings == nil {
		return
	}
	pages, err := s.snapshot(ctx)
	if err == nil {
		err = s.vectors().Ensure(ctx, pages.SectionTexts())
	}
	if err != nil {
		log.Printf("refresh wiki embeddings: %v", err)
	}
}
