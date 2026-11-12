// i do not look at test code at all so idk
package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	episode "mem/system/1/core/tools/remember_episode"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRememberEpisodeOverMCP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dir := t.TempDir()
	server := newServer(&episode.JSONLEpisodeStore{Directory: dir}, false)
	st, ct := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, tool := range listed.Tools {
		if tool.Name == episode.RememberEpisodeName {
			found = true
			data, err := json.Marshal(tool.InputSchema)
			if err != nil {
				t.Fatal(err)
			}
			var schema struct {
				Properties map[string]json.RawMessage `json:"properties"`
				Required   []string                   `json:"required"`
			}
			if err := json.Unmarshal(data, &schema); err != nil {
				t.Fatal(err)
			}
			if len(schema.Properties) != 1 || schema.Properties["content"] == nil || len(schema.Required) != 1 || schema.Required[0] != "content" {
				t.Fatalf("tool must accept only content: %s", data)
			}
		}
	}
	if !found {
		t.Fatal("remember_episode is not discoverable")
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: episode.RememberEpisodeName,
		Arguments: map[string]any{
			"content": "Tried the JSON backend; the chunk was saved.",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("tool failed: %+v", result.Content)
	}
	data, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var record episode.Episode
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	stored, err := os.ReadFile(filepath.Join(dir, "episodes.jsonl"))
	if err != nil || !json.Valid(stored) || record.Content == "" || record.RecordedAt.IsZero() {
		t.Fatalf("MCP success did not produce the expected JSONL chunk: %+v, %v", record, err)
	}
	for _, args := range []map[string]any{
		{}, {"content": " "},
	} {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: episode.RememberEpisodeName, Arguments: args})
		if err == nil && !result.IsError {
			t.Fatalf("invalid input succeeded: %v", args)
		}
	}
}
