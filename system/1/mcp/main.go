package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"mem/system/1/core/conversation"
	episode "mem/system/1/core/tools/remember_episode"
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
	dataDirectory := flag.String("data-dir", envOrDefault("SYSTEM1_DATA_DIR", "../../2/data"), "backend data directory containing episodes/, conversations/, and wikis/")
	flag.Parse()

	directory, err := filepath.Abs(*dataDirectory)
	if err != nil {
		log.Fatal(err)
	}
	episodeDirectory, err := filepath.Abs(envOrDefault("SYSTEM1_EPISODE_DIR", filepath.Join(directory, "episodes")))
	if err != nil {
		log.Fatal(err)
	}
	conversationDirectory, err := filepath.Abs(envOrDefault("SYSTEM1_CONVERSATION_DIR", filepath.Join(filepath.Dir(episodeDirectory), "conversations")))
	if err != nil {
		log.Fatal(err)
	}
	episodes := &episode.JSONLEpisodeStore{Directory: episodeDirectory}
	conversations := &conversation.JSONLStore{Directory: conversationDirectory}
	mux := newHTTPHandler(episodes, conversations, *test)
	log.Printf("system1 MCP listening on http://%s/mcp", *address)
	log.Printf("system1 episodes: %s", filepath.Join(episodeDirectory, "episodes.jsonl"))
	log.Printf("system1 conversations: %s", conversationDirectory)
	if err := http.ListenAndServe(*address, mux); err != nil {
		log.Fatal(err)
	}
}
