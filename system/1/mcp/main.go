package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"

	"mem/system/2/core/brain"
	"mem/system/2/core/store"
	"mem/system/2/core/wiki"
)

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func main() {
	test := flag.Bool("test", false, "run mcp server in test mode")
	address := flag.String("addr", envOrDefault("SYSTEM1_ADDR", "0.0.0.0:8080"), "HTTP listen address")
	databaseURL := flag.String("database-url", os.Getenv("DATABASE_URL"), "Postgres connection URL; when empty, files under -data-dir are used")
	dataDirectory := flag.String("data-dir", envOrDefault("SYSTEM1_DATA_DIR", "../../2/data"), "backend data directory containing episodes/, conversations/, and wikis/")
	brainID := flag.String("brain", envOrDefault("MEM_BRAIN", "default"), "can be empty once auth exists")
	flag.Parse()

	ctx := context.Background()
	model := wiki.OpenAIEmbeddingsFromEnv()
	backend, err := store.Open(ctx, store.Config{DatabaseURL: *databaseURL, DataDir: *dataDirectory, Brain: *brainID, Embeddings: model})
	if err != nil {
		log.Fatal(err)
	}
	defer backend.Close()
	go backend.Wikis.WarmSearch(brain.With(ctx, *brainID))
	log.Printf("system1 MCP listening on http://%s/mcp", *address)
	if *databaseURL != "" {
		log.Printf("system1 storage: postgres, brain %s", *brainID)
	} else {
		log.Printf("system1 storage: files in %s", *dataDirectory)
	}
	if err := http.ListenAndServe(*address, newHTTPHandler(backend, model, *brainID, *test)); err != nil {
		log.Fatal(err)
	}
}
