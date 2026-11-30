package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"mem/system/2/core/activity"
	"mem/system/2/core/conversation"
	"mem/system/2/core/episode"
	"mem/system/2/core/episode/pending"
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
	dataDirectory := flag.String("data-dir", envOrDefault("SYSTEM2_DATA_DIR", "../data"), "backend data directory containing episodes/, conversations/, and wikis/")
	claimLifetime := flag.Duration("claim-lifetime", 10*time.Minute, "lifetime of a dreamer claim; renewal extends it by this duration")
	flag.Parse()
	if *claimLifetime <= 0 {
		log.Fatal("claim-lifetime must be positive")
	}
	directory, err := filepath.Abs(*dataDirectory)
	if err != nil {
		log.Fatal(err)
	}

	// setup stores
	episodes := &episode.JSONLStore{Path: filepath.Join(directory, "episodes", "episodes.jsonl")}
	conversations := &conversation.JSONLStore{Directory: filepath.Join(directory, "conversations")}
	work := &pending.FileStore{Path: filepath.Join(directory, "episodes", "pending.json"), Episodes: episodes}
	wikis := &wiki.FileStore{Directory: filepath.Join(directory, "wikis"), Embeddings: wiki.OpenAIEmbeddingsFromEnv()}
	go wikis.WarmSearch(context.Background())
	log.Printf("system2 MCP listening on http://%s/mcp", *address)
	log.Printf("system2 episodes: %s", episodes.Path)
	log.Printf("system2 conversations: %s", conversations.Directory)
	log.Printf("system2 wikis: %s", wikis.Directory)
	log.Printf("system2 pending episodes: %s", work.Path)
	mux := http.NewServeMux()
	mux.Handle("/mcp", newHTTPHandler(episodes, conversations, wikis, work, *claimLifetime))

	// server also handles supervisor event endpoints
	mux.Handle("/dreamer-events", activityHandler(activity.FileStore{Directory: filepath.Join(directory, "dreamer-events")}))
	if err := http.ListenAndServe(*address, mux); err != nil {
		log.Fatal(err)
	}
}
