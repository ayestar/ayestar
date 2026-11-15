package main

import (
	"context"
	"net/http"

	"mem/system/2/core/conversation"
	"mem/system/2/core/dreamer"
	"mem/system/2/core/episode"
	getconversationcontext "mem/system/2/core/tools/get_conversation_context"
	readepisodes "mem/system/2/core/tools/read_episodes"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func newServer(episodes episode.Reader, conversations conversation.Reader) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "system2-dreamer", Version: "0.1.2"}, &mcp.ServerOptions{Instructions: dreamer.Instructions})
	read := readepisodes.Tool{Episodes: episodes, Conversations: conversations}
	mcp.AddTool(server, &mcp.Tool{
		Name: readepisodes.Name, Description: readepisodes.Description,
		InputSchema: toolSchema[readepisodes.Input](), OutputSchema: toolSchema[readepisodes.Output](),
	},
		func(ctx context.Context, _ *mcp.CallToolRequest, input readepisodes.Input) (*mcp.CallToolResult, readepisodes.Output, error) {
			output, err := read.Execute(ctx, input)
			return nil, output, err
		})
	contextTool := getconversationcontext.Tool{Conversations: conversations}
	mcp.AddTool(server, &mcp.Tool{
		Name: getconversationcontext.Name, Description: getconversationcontext.Description,
		InputSchema: toolSchema[getconversationcontext.Input](), OutputSchema: toolSchema[getconversationcontext.Output](),
	},
		func(ctx context.Context, _ *mcp.CallToolRequest, input getconversationcontext.Input) (*mcp.CallToolResult, getconversationcontext.Output, error) {
			output, err := contextTool.Execute(ctx, input)
			return nil, output, err
		})
	return server
}

func newHTTPHandler(episodes episode.Reader, conversations conversation.Reader) http.Handler {
	server := newServer(episodes, conversations)
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	return mux
}
