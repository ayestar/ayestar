package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"mem/system/2/core/conversation"
	"mem/system/2/core/episode"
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
	flag.Parse()
	directory, err := filepath.Abs(*dataDirectory)
	if err != nil {
		log.Fatal(err)
	}
	episodes := &episode.JSONLStore{Path: filepath.Join(directory, "episodes", "episodes.jsonl")}
	conversations := &conversation.JSONLStore{Directory: filepath.Join(directory, "conversations")}
	log.Printf("system2 MCP listening on http://%s/mcp", *address)
	log.Printf("system2 episodes: %s", episodes.Path)
	log.Printf("system2 conversations: %s", conversations.Directory)
	if err := http.ListenAndServe(*address, newHTTPHandler(episodes, conversations)); err != nil {
		log.Fatal(err)
	}
}
