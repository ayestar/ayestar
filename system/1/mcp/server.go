package main

import (
	"context"
	"log"
	"net/http"

	"mem/system/1/core/conversation"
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

func newHTTPHandler(episodes *episode.JSONLEpisodeStore, conversations conversation.Store, pending episode.Enqueuer, test bool) http.Handler {
	server := newServer(&episode.QueuedStore{Archive: episodes, Pending: pending}, test)
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	mux.HandleFunc("POST /capture", newCaptureHandler(episodes, conversations))
	return mux
}
