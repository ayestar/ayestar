package jsonl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"mem/system/2/core/semantic"
)

type embeddingIndex struct {
	Model   string               `json:"model"`
	Vectors map[string][]float32 `json:"vectors"`
}

// Embeddings caches normalized embeddings on disk by content fingerprint and model.
type Embeddings struct {
	Directory string
	Model     semantic.Embedder
}

func (s Embeddings) vectors(ctx context.Context, texts map[string]string) (map[string][]float32, error) {
	if s.Model == nil {
		return nil, errors.New("semantic search has no embedding model configured")
	}
	unlock, err := lock(ctx, s.Directory, ".embeddings.lock", true)
	if err != nil {
		return nil, err
	}
	defer unlock()
	path := filepath.Join(s.Directory, ".embeddings.json")
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	modelKey := s.Model.Key()
	var previous embeddingIndex
	if json.Unmarshal(data, &previous) != nil || previous.Model != modelKey {
		previous.Vectors = nil
	}

	vectors := make(map[string][]float32)
	missing := make(map[string]string)
	for key, text := range texts {
		if vector := previous.Vectors[key]; len(vector) > 0 {
			vectors[key] = vector
		} else {
			missing[key] = text
		}
	}
	if len(missing) == 0 && len(vectors) == len(previous.Vectors) {
		return vectors, nil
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
		embedded, err := semantic.Embed(ctx, s.Model, texts)
		if err != nil {
			return nil, err
		}
		for i, key := range batch {
			vectors[key] = embedded[i]
		}
	}

	data, err = json.Marshal(embeddingIndex{Model: modelKey, Vectors: vectors})
	if err != nil {
		return nil, err
	}
	if err := writeAtomic(ctx, path, data); err != nil {
		return nil, err
	}
	return vectors, nil
}

func (s Embeddings) Ensure(ctx context.Context, texts map[string]string) error {
	_, err := s.vectors(ctx, texts)
	return err
}

func (s Embeddings) Similarities(ctx context.Context, query []float32, texts map[string]string) (map[string]float64, error) {
	vectors, err := s.vectors(ctx, texts)
	if err != nil {
		return nil, err
	}
	scores := make(map[string]float64, len(vectors))
	for key, vector := range vectors {
		if len(vector) != len(query) {
			return nil, fmt.Errorf("embedding dimensions differ for %q", key)
		}
		scores[key] = semantic.Cosine(query, vector)
	}
	return scores, nil
}
