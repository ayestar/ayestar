package wiki

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

type openAIEmbeddings struct {
	base   string
	key    string
	model  string
	client *http.Client
}

func OpenAIEmbeddingsFromEnv() Embedder {
	base := strings.TrimRight(os.Getenv("OPENAI_BASE_URL"), "/")
	if base == "" {
		base = "https://api.openai.com/v1"
	}
	model := strings.TrimSpace(os.Getenv("MEM_EMBEDDING_MODEL"))
	if model == "" {
		model = "text-embedding-3-small"
	}
	return &openAIEmbeddings{base: base, key: os.Getenv("OPENAI_API_KEY"), model: model, client: &http.Client{Timeout: 30 * time.Second}}
}

func (e *openAIEmbeddings) Key() string {
	return e.base + " " + e.model
}

func (e *openAIEmbeddings) Embed(ctx context.Context, inputs []string) ([][]float32, error) {
	if e.base == "https://api.openai.com/v1" && e.key == "" {
		return nil, errors.New("set OPENAI_API_KEY for wiki semantic search")
	}
	body, err := json.Marshal(struct {
		Model          string   `json:"model"`
		Input          []string `json:"input"`
		EncodingFormat string   `json:"encoding_format"`
	}{Model: e.model, Input: inputs, EncodingFormat: "float"})
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, e.base+"/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	if e.key != "" {
		request.Header.Set("Authorization", "Bearer "+e.key)
	}
	response, err := e.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("embedding endpoint returned %s", response.Status)
	}
	var output struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&output); err != nil {
		return nil, err
	}
	if len(output.Data) != len(inputs) {
		return nil, errors.New("embedding endpoint returned the wrong number of vectors")
	}
	vectors := make([][]float32, len(inputs))
	for _, item := range output.Data {
		if item.Index < 0 || item.Index >= len(vectors) || vectors[item.Index] != nil || len(item.Embedding) == 0 {
			return nil, errors.New("embedding endpoint returned an invalid vector or index")
		}
		vectors[item.Index] = item.Embedding
	}
	return vectors, nil
}
