package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mem/system/2/core/conversation"
	"mem/system/2/core/dreamer"
	"mem/system/2/core/episode"
	getconversationcontext "mem/system/2/core/tools/get_conversation_context"
	readepisodes "mem/system/2/core/tools/read_episodes"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestDreamerToolsOverHTTP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dir := t.TempDir()
	episodePath := filepath.Join(dir, "episodes.jsonl")
	conversationPath := filepath.Join(dir, "c1.jsonl")
	episodeData := []byte(`{"id":"e1","content":"Quinn is allergic to shellfish.","recorded_at":"2026-11-15T12:00:00Z","conversation_id":"c1","captured_after":"call"}
{"id":"e2","content":"Concerned about NVDA exposure.","recorded_at":"2026-11-15T12:01:00Z","conversation_id":"missing"}
`)
	conversationData := []byte(`{"id":"user","sequence":1,"recorded_at":"2026-11-15T11:59:00Z","item":{"type":"message","role":"user","content":[{"type":"input_text","text":"Quinn is allergic to shellfish."}]}}
{"id":"call","sequence":2,"recorded_at":"2026-11-15T12:00:00Z","item":{"type":"custom_tool_call","name":"exec","call_id":"call-1","input":"remember"}}
{"id":"result","sequence":3,"recorded_at":"2026-11-15T12:00:01Z","item":{"type":"custom_tool_call_output","call_id":"call-1","output":"saved"}}
`)
	if err := os.WriteFile(episodePath, episodeData, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(conversationPath, conversationData, 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(newHTTPHandler(&episode.JSONLStore{Path: episodePath}, &conversation.JSONLStore{Directory: dir}))
	defer server.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "dreamer-test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: server.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	// The role must reach clients over MCP, not just exist in a repository file.
	initialized := session.InitializeResult()
	if initialized == nil || initialized.Instructions == "" || initialized.Instructions != dreamer.Instructions {
		t.Fatal("MCP initialization did not deliver the canonical dreamer instructions")
	}
	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range listed.Tools {
		names[tool.Name] = true
		// Check the actual schemas sent over tools/list, including nested output fields.
		t.Run(tool.Name+" schemas", func(t *testing.T) {
			assertSingleTypes(t, tool.InputSchema)
			assertSingleTypes(t, tool.OutputSchema)
		})
	}
	if len(names) != 2 || !names[readepisodes.Name] || !names[getconversationcontext.Name] {
		t.Fatalf("wrong tool registration: %v", names)
	}
	call := func(name string, args map[string]any, output any) {
		t.Helper()
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		if result.IsError {
			t.Fatalf("%s failed: %+v", name, result.Content)
		}
		data, err := json.Marshal(result.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, output); err != nil {
			t.Fatalf("%s invalid output: %s %v", name, data, err)
		}
	}
	var episodes readepisodes.Output
	call(readepisodes.Name, map[string]any{}, &episodes)
	if len(episodes.Episodes) != 2 || episodes.TotalMatching != 2 || episodes.HasMore || episodes.CurrentTime.IsZero() {
		t.Fatalf("incomplete browse: %+v", episodes)
	}
	if !episodes.ConversationActivity["c1"].Available || episodes.ConversationActivity["c1"].TotalItems != 3 || episodes.ConversationActivity["missing"].Available {
		t.Fatalf("wrong source activity: %+v", episodes.ConversationActivity)
	}
	var nullable readepisodes.Output
	call(readepisodes.Name, map[string]any{"ids": nil, "since": nil, "until": nil}, &nullable)
	if len(nullable.Episodes) != 2 {
		t.Fatal("schema conversion changed explicit-null input behavior")
	}
	var page readepisodes.Output
	call(readepisodes.Name, map[string]any{"limit": 1}, &page)
	if len(page.Episodes) != 1 || page.TotalMatching != 2 || !page.HasMore || page.NextOffset == nil || *page.NextOffset != 1 {
		t.Fatalf("response limit hid coverage: %+v", page)
	}
	var selected readepisodes.Output
	call(readepisodes.Name, map[string]any{"query": "QUINN shellfish", "since": "2026-11-15T12:00:00Z", "until": "2026-11-15T12:00:00Z"}, &selected)
	if len(selected.Episodes) != 1 || selected.Episodes[0].ID != "e1" {
		t.Fatalf("wrong filtered read: %+v", selected)
	}
	evidence := selected.Episodes[0]
	var contextOutput getconversationcontext.Output
	call(getconversationcontext.Name, map[string]any{"conversation_id": evidence.ConversationID, "around_id": evidence.CapturedAfter, "before": 1, "after": 1}, &contextOutput)
	messages := contextOutput.Context.Messages
	if len(messages) != 3 || messages[1].ID != "call" || contextOutput.Context.Activity.TotalItems != 3 || contextOutput.CurrentTime.IsZero() {
		t.Fatalf("episode reference did not resolve: %+v", contextOutput)
	}
	for _, bad := range []struct {
		name string
		args map[string]any
	}{
		{readepisodes.Name, map[string]any{"limit": -1}},
		{getconversationcontext.Name, map[string]any{}},
		{getconversationcontext.Name, map[string]any{"conversation_id": "../outside"}},
		{getconversationcontext.Name, map[string]any{"conversation_id": "c1", "around_id": "absent"}},
	} {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: bad.name, Arguments: bad.args})
		if err == nil && !result.IsError {
			t.Fatalf("invalid input succeeded: %+v", bad)
		}
	}
	// Tool calls are strictly read-only, including original tool payloads.
	got, err := os.ReadFile(episodePath)
	if err != nil || !bytes.Equal(got, episodeData) {
		t.Fatal("episode source was modified")
	}
	got, err = os.ReadFile(conversationPath)
	if err != nil || !bytes.Equal(got, conversationData) {
		t.Fatal("conversation source was modified")
	}
}
