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

func main() {
	test := flag.Bool("test", false, "run mcp server in test mode")
	flag.Parse()
	directory := os.Getenv("SYSTEM1_EPISODE_DIR")
	if directory == "" {
		directory = "data/episodes"
	}
	conversationDirectory := os.Getenv("SYSTEM1_CONVERSATION_DIR")
	if conversationDirectory == "" {
		conversationDirectory = filepath.Join(filepath.Dir(directory), "conversations")
	}
	mux := newHTTPHandler(&episode.JSONLEpisodeStore{Directory: directory}, &conversation.JSONLStore{Directory: conversationDirectory}, *test)
	log.Println("system1 MCP server listening on http://0.0.0.0:8080/mcp")
	if err := http.ListenAndServe("0.0.0.0:8080", mux); err != nil {
		log.Fatal(err)
	}
}
