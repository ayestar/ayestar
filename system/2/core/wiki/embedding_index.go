package wiki

import (
	"context"
	"log"
	"strings"

	"mem/system/2/core/semantic"
)

type Embedder = semantic.Embedder

func (s *FileStore) WarmSearch(ctx context.Context) {
	if s.Embeddings != nil {
		if _, _, err := s.embeddingSnapshot(ctx); err != nil {
			log.Printf("refresh wiki embeddings: %v", err)
		}
	}
}

func (s *FileStore) embeddingSnapshot(ctx context.Context) (map[string]storedWiki, map[string][]float32, error) {
	pages, err := s.snapshot(ctx)
	if err != nil {
		return nil, nil, err
	}
	texts := make(map[string]string)
	for _, record := range pages {
		for _, section := range record.page.Sections {
			texts[section.Fingerprint] = record.page.Title + "\n" + section.Label + "\n" + strings.TrimSpace(searchText(section.Text))
		}
	}
	index := s.Vectors
	if index == nil {
		index = semantic.FileStore{Directory: s.Directory, Model: s.Embeddings}
	}
	vectors, err := index.Vectors(ctx, texts)
	return pages, vectors, err
}
