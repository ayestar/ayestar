package semantic

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
)

type Embedder interface {
	Key() string
	Embed(context.Context, []string) ([][]float32, error)
}

type VectorStore interface {
	Ensure(ctx context.Context, texts map[string]string) error
	Similarities(ctx context.Context, query []float32, texts map[string]string) (map[string]float64, error)
}

type Query struct {
	Text     string
	Keywords []string
	vector   func() ([]float32, error)
}

func NewQuery(ctx context.Context, model Embedder, text string, keywords []string) Query {
	text = strings.ToLower(strings.TrimSpace(text))
	return Query{Text: text, Keywords: keywords, vector: sync.OnceValues(func() ([]float32, error) {
		vectors, err := Embed(ctx, model, []string{text})
		if err != nil {
			return nil, err
		}
		return vectors[0], nil
	})}
}

func (q Query) Vector() ([]float32, error) {
	if q.vector == nil {
		return nil, errors.New("semantic query has no embedding provider")
	}
	return q.vector()
}

func Embed(ctx context.Context, model Embedder, texts []string) ([][]float32, error) {
	if model == nil {
		return nil, errors.New("semantic search has no embedding model configured")
	}
	vectors, err := model.Embed(ctx, texts)
	if err != nil {
		return nil, fmt.Errorf("embed search text: %w", err)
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
