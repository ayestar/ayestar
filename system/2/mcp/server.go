package main

import (
	"context"
	"net/http"
	"time"

	"mem/system/2/core/conversation"
	"mem/system/2/core/dreamer"
	"mem/system/2/core/episode"
	"mem/system/2/core/episode/pending"
	claimepisodes "mem/system/2/core/tools/claim_episodes"
	completeepisodes "mem/system/2/core/tools/complete_episodes"
	getconversationcontext "mem/system/2/core/tools/get_conversation_context"
	getwiki "mem/system/2/core/tools/get_wiki"
	listpendingepisodes "mem/system/2/core/tools/list_pending_episodes"
	"mem/system/2/core/tools/mcpschema"
	readepisodes "mem/system/2/core/tools/read_episodes"
	releaseepisodes "mem/system/2/core/tools/release_episodes"
	renewepisodeclaim "mem/system/2/core/tools/renew_episode_claim"
	savewiki "mem/system/2/core/tools/save_wiki"
	searchwikis "mem/system/2/core/tools/search_wikis"
	"mem/system/2/core/wiki"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// create new mcp server with tool
func newServer(episodes episode.Reader, conversations conversation.Reader, wikis wiki.Store, work pending.Store, claimLifetime time.Duration) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "system2-dreamer", Version: "0.5.0"}, &mcp.ServerOptions{Instructions: dreamer.Instructions})
	read := readepisodes.Tool{Episodes: episodes, Conversations: conversations}

	// add read_episodes tool
	mcp.AddTool(server, &mcp.Tool{
		Name: readepisodes.Name, Description: readepisodes.Description,
		InputSchema: mcpschema.For[readepisodes.Input](), OutputSchema: mcpschema.For[readepisodes.Output](),
	},
		func(ctx context.Context, _ *mcp.CallToolRequest, input readepisodes.Input) (*mcp.CallToolResult, readepisodes.Output, error) {
			output, err := read.Execute(ctx, input)
			return nil, output, err
		})
	contextTool := getconversationcontext.Tool{Conversations: conversations}

	// add get_conv_context tool
	mcp.AddTool(server, &mcp.Tool{
		Name: getconversationcontext.Name, Description: getconversationcontext.Description,
		InputSchema: mcpschema.For[getconversationcontext.Input](), OutputSchema: mcpschema.For[getconversationcontext.Output](),
	},
		func(ctx context.Context, _ *mcp.CallToolRequest, input getconversationcontext.Input) (*mcp.CallToolResult, getconversationcontext.Output, error) {
			output, err := contextTool.Execute(ctx, input)
			return nil, output, err
		})
	get := getwiki.Tool{Wikis: wikis}

	// add get_wiki tool
	mcp.AddTool(server, &mcp.Tool{Name: getwiki.Name, Description: getwiki.Description,
		InputSchema: mcpschema.For[getwiki.Input](), OutputSchema: mcpschema.For[getwiki.Output]()},
		func(ctx context.Context, _ *mcp.CallToolRequest, input getwiki.Input) (*mcp.CallToolResult, getwiki.Output, error) {
			output, err := get.Execute(ctx, input)
			return nil, output, err
		})
	search := searchwikis.Tool{Wikis: wikis}

	// add search_wikis tool
	mcp.AddTool(server, &mcp.Tool{Name: searchwikis.Name, Description: searchwikis.Description,
		InputSchema: mcpschema.For[searchwikis.Input](), OutputSchema: mcpschema.For[searchwikis.Output]()},
		func(ctx context.Context, _ *mcp.CallToolRequest, input searchwikis.Input) (*mcp.CallToolResult, searchwikis.Output, error) {
			output, err := search.Execute(ctx, input)
			return nil, output, err
		})
	save := savewiki.Tool{Wikis: wikis, Episodes: episodes}

	// add save_wiki tool
	mcp.AddTool(server, &mcp.Tool{Name: savewiki.Name, Description: savewiki.Description,
		InputSchema: mcpschema.For[savewiki.Input](), OutputSchema: mcpschema.For[savewiki.Output]()},
		func(ctx context.Context, _ *mcp.CallToolRequest, input savewiki.Input) (*mcp.CallToolResult, savewiki.Output, error) {
			output, err := save.Execute(ctx, input)
			return nil, output, err
		})
	list := listpendingepisodes.Tool{Pending: work}
	mcp.AddTool(server, &mcp.Tool{Name: listpendingepisodes.Name, Description: listpendingepisodes.Description,
		InputSchema: mcpschema.For[listpendingepisodes.Input](), OutputSchema: mcpschema.For[listpendingepisodes.Output]()},
		func(ctx context.Context, _ *mcp.CallToolRequest, input listpendingepisodes.Input) (*mcp.CallToolResult, listpendingepisodes.Output, error) {
			output, err := list.Execute(ctx, input)
			return nil, output, err
		})
	// Owner is a server label; the backend-issued claim ID distinguishes workers.
	const owner = "dreamer"
	claim := claimepisodes.Tool{Pending: work, Owner: owner, Lifetime: claimLifetime}
	mcp.AddTool(server, &mcp.Tool{Name: claimepisodes.Name, Description: claimepisodes.Description,
		InputSchema: mcpschema.For[claimepisodes.Input](), OutputSchema: mcpschema.For[claimepisodes.Output]()},
		func(ctx context.Context, _ *mcp.CallToolRequest, input claimepisodes.Input) (*mcp.CallToolResult, claimepisodes.Output, error) {
			output, err := claim.Execute(ctx, input)
			return nil, output, err
		})
	renew := renewepisodeclaim.Tool{Pending: work, Owner: owner, Lifetime: claimLifetime}
	mcp.AddTool(server, &mcp.Tool{Name: renewepisodeclaim.Name, Description: renewepisodeclaim.Description,
		InputSchema: mcpschema.For[renewepisodeclaim.Input](), OutputSchema: mcpschema.For[renewepisodeclaim.Output]()},
		func(ctx context.Context, _ *mcp.CallToolRequest, input renewepisodeclaim.Input) (*mcp.CallToolResult, renewepisodeclaim.Output, error) {
			output, err := renew.Execute(ctx, input)
			return nil, output, err
		})
	complete := completeepisodes.Tool{Pending: work, Owner: owner}
	mcp.AddTool(server, &mcp.Tool{Name: completeepisodes.Name, Description: completeepisodes.Description,
		InputSchema: mcpschema.For[completeepisodes.Input](), OutputSchema: mcpschema.For[completeepisodes.Output]()},
		func(ctx context.Context, _ *mcp.CallToolRequest, input completeepisodes.Input) (*mcp.CallToolResult, completeepisodes.Output, error) {
			output, err := complete.Execute(ctx, input)
			return nil, output, err
		})
	release := releaseepisodes.Tool{Pending: work, Owner: owner}
	mcp.AddTool(server, &mcp.Tool{Name: releaseepisodes.Name, Description: releaseepisodes.Description,
		InputSchema: mcpschema.For[releaseepisodes.Input](), OutputSchema: mcpschema.For[releaseepisodes.Output]()},
		func(ctx context.Context, _ *mcp.CallToolRequest, input releaseepisodes.Input) (*mcp.CallToolResult, releaseepisodes.Output, error) {
			output, err := release.Execute(ctx, input)
			return nil, output, err
		})
	return server
}

// creates a mcp server wrapped in an http handler
func newHTTPHandler(episodes episode.Reader, conversations conversation.Reader, wikis wiki.Store, work pending.Store, claimLifetime time.Duration) http.Handler {
	server := newServer(episodes, conversations, wikis, work, claimLifetime)
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	return mux
}
