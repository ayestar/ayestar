package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"time"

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
	address := flag.String("addr", envOrDefault("SYSTEM2_ADDR", "0.0.0.0:8081"), "HTTP listen address")
	databaseURL := flag.String("database-url", os.Getenv("DATABASE_URL"), "Postgres connection URL; when empty, files under -data-dir are used")
	dataDirectory := flag.String("data-dir", envOrDefault("SYSTEM2_DATA_DIR", "../data"), "backend data directory containing episodes/, conversations/, and wikis/")
	brainID := flag.String("brain", envOrDefault("MEM_BRAIN", "default"), "brain served to every request. can be empty once auth works")
	claimLifetime := flag.Duration("claim-lifetime", 10*time.Minute, "lifetime of a dreamer claim; renewal extends it by this duration")
	flag.Parse()
	if *claimLifetime <= 0 {
		log.Fatal("claim-lifetime must be positive")
	}

	ctx := context.Background()
	backend, err := store.Open(ctx, store.Config{DatabaseURL: *databaseURL, DataDir: *dataDirectory, Brain: *brainID, Embeddings: wiki.OpenAIEmbeddingsFromEnv()})
	if err != nil {
		log.Fatal(err)
	}
	defer backend.Close()
	go backend.Wikis.WarmSearch(brain.With(ctx, *brainID))

	log.Printf("system2 MCP listening on http://%s/mcp", *address)
	if *databaseURL != "" {
		log.Printf("system2 storage: postgres, brain %s", *brainID)
	} else {
		log.Printf("system2 storage: files in %s", *dataDirectory)
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", newHTTPHandler(backend.Episodes, backend.Conversations, backend.Wikis, backend.Pending, *claimLifetime))

	// server also handles supervisor event endpoints
	mux.Handle("/dreamer-events", activityHandler(backend.Activity))
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r.WithContext(brain.With(r.Context(), *brainID)))
	})
	if err := http.ListenAndServe(*address, handler); err != nil {
		log.Fatal(err)
	}
}
