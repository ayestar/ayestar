package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"

	ping "mem/system/1/core/tools/ping"
	episode "mem/system/1/core/tools/remember_episode"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func newServer(store episode.EpisodeStore, test_mode bool) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "system1",
		Version: "0.1.0",
	}, nil)
	remember := episode.RememberEpisode{Store: store}
	mcp.AddTool(server, &mcp.Tool{
		Name:        episode.RememberEpisodeName,
		Description: episode.RememberEpisodeDescription,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input episode.RememberEpisodeInput) (*mcp.CallToolResult, episode.Episode, error) {
		episode, err := remember.Execute(ctx, input)
		return nil, episode, err
	})
	if test_mode {
		log.Println("running mcp in test_mode")
		check := ping.Ping{}
		mcp.AddTool(server, &mcp.Tool{
			Name:        ping.PingName,
			Description: ping.PingDescription,
		}, func(ctx context.Context, _ *mcp.CallToolRequest, input ping.PingInput) (*mcp.CallToolResult, ping.PingOutput, error) {
			result, err := check.Execute(ctx, input)
			return nil, result, err
		})
	}
	return server
}

func main() {
	test := flag.Bool("test", false, "run mcp server in test mode")
	flag.Parse()
	directory := os.Getenv("SYSTEM1_EPISODE_DIR")
	if directory == "" {
		directory = "data/episodes"
	}
	server := newServer(&episode.JSONLEpisodeStore{Directory: directory}, *test)
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	mux := http.NewServeMux()
	mux.Handle("/mcp", handler)
	log.Println("system1 MCP server listening on http://0.0.0.0:8080/mcp")
	if err := http.ListenAndServe("0.0.0.0:8080", mux); err != nil {
		log.Fatal(err)
	}
}
