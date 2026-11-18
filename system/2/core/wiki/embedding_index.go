package wiki

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Embedder interface {
	Key() string
	Embed(context.Context, []string) ([][]float32, error)
}

type embeddingIndex struct {
	Model   string               `json:"model"`
	Vectors map[string][]float32 `json:"vectors"`
}

func (s *FileStore) WarmSearch(ctx context.Context) {
	if s.Embeddings != nil {
		if _, _, err := s.embeddingSnapshot(ctx); err != nil {
			log.Printf("refresh wiki embeddings: %v", err)
		}
	}
}

func (s *FileStore) embeddingSnapshot(ctx context.Context) (map[string]storedWiki, map[string][]float32, error) {
	if s.Embeddings == nil {
		return nil, nil, errors.New("wiki search has no embedding model configured")
	}
	unlock, err := s.lock(ctx, ".embeddings.lock", true)
	if err != nil {
		return nil, nil, err
	}
	defer unlock()

	pages, err := s.snapshot(ctx)
	if err != nil {
		return nil, nil, err
	}
	path := filepath.Join(s.Directory, ".embeddings.json")
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, err
	}
	model := s.Embeddings.Key()
	var previous embeddingIndex
	if json.Unmarshal(data, &previous) != nil || previous.Model != model {
		previous.Vectors = nil
	}

	vectors := make(map[string][]float32)
	missing := make(map[string]string)
	for _, record := range pages {
		for _, section := range record.page.Sections {
			key := section.Fingerprint
			if vector := previous.Vectors[key]; len(vector) > 0 {
				vectors[key] = vector
			} else {
				missing[key] = record.page.Title + "\n" + section.Label + "\n" + strings.TrimSpace(searchText(section.Text))
			}
		}
	}
	if len(missing) == 0 && len(vectors) == len(previous.Vectors) {
		return pages, vectors, nil
	}
	keys := make([]string, 0, len(missing))
	for key := range missing {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for batch := range slices.Chunk(keys, 32) {
		texts := make([]string, len(batch))
		for i, key := range batch {
			texts[i] = missing[key]
		}
		embedded, err := s.embed(ctx, texts)
		if err != nil {
			return nil, nil, err
		}
		for i, key := range batch {
			vectors[key] = embedded[i]
		}
	}

	data, err = json.Marshal(embeddingIndex{Model: model, Vectors: vectors})
	if err != nil {
		return nil, nil, err
	}
	if err := writeAtomic(ctx, path, data); err != nil {
		return nil, nil, err
	}
	return pages, vectors, nil
}

func (s *FileStore) embed(ctx context.Context, texts []string) ([][]float32, error) {
	vectors, err := s.Embeddings.Embed(ctx, texts)
	if err != nil {
		return nil, fmt.Errorf("embed wiki search text: %w", err)
	}
	if len(vectors) != len(texts) {
		return nil, errors.New("embedding model returned the wrong number of vectors")
	}
	for _, vector := range vectors {
		var squaredNorm float64
		for _, value := range vector {
			squaredNorm += float64(value) * float64(value)
		}
		if squaredNorm == 0 || math.IsNaN(squaredNorm) || math.IsInf(squaredNorm, 0) {
			return nil, errors.New("embedding model returned an invalid vector")
		}
		norm := math.Sqrt(squaredNorm)
		for i, value := range vector {
			vector[i] = float32(float64(value) / norm)
		}
	}
	return vectors, nil
}
