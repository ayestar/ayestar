package main

import (
	"context"
	"errors"
	"log"
	"net/http"

	"mem/system/1/core/conversation"
	ping "mem/system/1/core/tools/ping"
	episode "mem/system/1/core/tools/remember_episode"
	getwiki "mem/system/2/core/tools/get_wiki"
	"mem/system/2/core/tools/mcpschema"
	searchwikis "mem/system/2/core/tools/search_wikis"
	"mem/system/2/core/wiki"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type wikiReader interface {
	wiki.Reader
	wiki.Searcher
}

type getWikiInput struct {
	IDs []string `json:"ids" jsonschema:"Stable wiki IDs to retrieve, for example IDs from outbound links in ponder results."`
}

func newServer(store episode.EpisodeStore, wikis wikiReader, test_mode bool) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "system1",
		Version: "0.2.1",
	}, &mcp.ServerOptions{
		Instructions: "When prior experiences or decisions could help with the current task, use ponder to recall saved knowledge. Follow useful links with get_wiki.",
	})
	remember := episode.RememberEpisode{Store: store}
	mcp.AddTool(server, &mcp.Tool{
		Name:        episode.RememberEpisodeName,
		Description: episode.RememberEpisodeDescription,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input episode.RememberEpisodeInput) (*mcp.CallToolResult, episode.Episode, error) {
		episode, err := remember.Execute(ctx, input)
		return nil, episode, err
	})
	search := searchwikis.Tool{Wikis: wikis}
	mcp.AddTool(server, &mcp.Tool{
		Name:         "ponder",
		Description:  "Recall relevant knowledge from earlier conversations. Search wiki titles, leads, and sections and return whole matching wikis, including links and citations. The current backend uses keyword matching. Use distinctive words such as a name, project, or decision.",
		InputSchema:  mcpschema.For[searchwikis.Input](),
		OutputSchema: mcpschema.For[searchwikis.Output](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input searchwikis.Input) (*mcp.CallToolResult, searchwikis.Output, error) {
		output, err := search.Execute(ctx, input)
		return nil, output, err
	})
	get := getwiki.Tool{Wikis: wikis}
	mcp.AddTool(server, &mcp.Tool{
		Name:         getwiki.Name,
		Description:  "Read whole wikis by known ID, including pages linked from ponder results. Reports missing IDs.",
		InputSchema:  mcpschema.For[getWikiInput](),
		OutputSchema: mcpschema.For[getwiki.Output](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input getWikiInput) (*mcp.CallToolResult, getwiki.Output, error) {
		if len(input.IDs) == 0 {
			return nil, getwiki.Output{}, errors.New("supply at least one wiki ID")
		}
		output, err := get.Execute(ctx, getwiki.Input{IDs: input.IDs})
		return nil, output, err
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

func newHTTPHandler(episodes *episode.JSONLEpisodeStore, conversations conversation.Store, pending episode.Enqueuer, wikis wikiReader, test bool) http.Handler {
	server := newServer(&episode.QueuedStore{Archive: episodes, Pending: pending}, wikis, test)
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	mux.HandleFunc("POST /capture", newCaptureHandler(episodes, conversations))
	return mux
}
