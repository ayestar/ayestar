package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"mem/system/1/core/conversation"
	episode "mem/system/1/core/tools/remember_episode"
	archive "mem/system/2/core/episode"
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
	test := flag.Bool("test", false, "run mcp server in test mode")
	address := flag.String("addr", envOrDefault("SYSTEM1_ADDR", "0.0.0.0:8080"), "HTTP listen address")
	capture := flag.Bool("capture", os.Getenv("SYSTEM1_CAPTURE") == "1", "accept transcript capture at /capture and offer get_conversation (env SYSTEM1_CAPTURE=1)")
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
	var conversations *conversation.JSONLStore
	if *capture {
		conversations = &conversation.JSONLStore{Directory: conversationDirectory}
	}
	pendingEpisodes := &pending.FileStore{
		Path:     filepath.Join(episodeDirectory, "pending.json"),
		Episodes: &archive.JSONLStore{Path: filepath.Join(episodeDirectory, "episodes.jsonl")},
	}

	//refill pending
	if _, err := pendingEpisodes.List(context.Background()); err != nil {
		log.Fatal(err)
	}
	wikis := &wiki.FileStore{Directory: filepath.Join(directory, "wikis"), Embeddings: wiki.OpenAIEmbeddingsFromEnv()}
	go wikis.WarmSearch(context.Background())
	mux := newHTTPHandler(episodes, conversations, pendingEpisodes, wikis, *test)
	log.Printf("system1 MCP listening on http://%s/mcp", *address)
	log.Printf("system1 episodes: %s", filepath.Join(episodeDirectory, "episodes.jsonl"))
	if *capture {
		log.Printf("system1 capture on; conversations: %s", conversationDirectory)
	} else {
		log.Printf("system1 capture off")
	}
	log.Printf("system1 pending episodes: %s", pendingEpisodes.Path)
	log.Printf("system1 wikis: %s", wikis.Directory)
	if err := http.ListenAndServe(*address, mux); err != nil {
		log.Fatal(err)
	}
}
