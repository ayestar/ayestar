package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	listpending "mem/system/2/core/tools/list_pending_episodes"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func listPending(ctx context.Context, client *mcp.Client, endpoint string) (listpending.Output, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: endpoint}, nil)
	if err != nil {
		return listpending.Output{}, err
	}
	defer session.Close()

	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: listpending.Name, Arguments: listpending.Input{}})
	if err != nil {
		return listpending.Output{}, err
	}
	if result.IsError {
		return listpending.Output{}, fmt.Errorf("%s failed: %v", listpending.Name, result.Content)
	}
	var out listpending.Output
	data, err := json.Marshal(result.StructuredContent)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return out, err
	}
	if out.CurrentTime.IsZero() || out.References == nil {
		return out, fmt.Errorf("incomplete %s response", listpending.Name)
	}
	log.Printf("pending episode count: %d", len(out.References))
	return out, nil
}
