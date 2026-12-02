// i do not look at test code at all so idk
package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"mem/system/1/core/conversation"
	episode "mem/system/1/core/tools/remember_episode"
	transcripts "mem/system/2/core/conversation"
	archive "mem/system/2/core/episode"
	"mem/system/2/core/episode/pending"
	"mem/system/2/core/wiki"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRememberEpisodeOverMCP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dir := t.TempDir()
	server := newServer(
		&episode.JSONLEpisodeStore{Directory: dir},
		&wiki.FileStore{Directory: filepath.Join(dir, "wikis")},
		archive.SearchStore{Reader: &archive.JSONLStore{Path: filepath.Join(dir, "episodes.jsonl")}}, nil,
		&transcripts.JSONLStore{Directory: dir},
		false,
	)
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

type failingEnqueuer struct{}

func (failingEnqueuer) Enqueue(context.Context, string) error {
	return errors.New("pending temporarily unavailable")
}

func TestRememberHTTPQueuesEvidenceAndRecoversInterruptedEnqueue(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dir := t.TempDir()
	episodes := &episode.JSONLEpisodeStore{Directory: filepath.Join(dir, "episodes")}
	reader := &archive.JSONLStore{Path: filepath.Join(episodes.Directory, "episodes.jsonl")}
	queue := &pending.FileStore{Path: filepath.Join(episodes.Directory, "pending.json"), Episodes: reader}
	conversations := &conversation.JSONLStore{Directory: filepath.Join(dir, "conversations")}
	connect := func(enqueuer episode.Enqueuer) *mcp.ClientSession {
		t.Helper()
		server := httptest.NewServer(newHTTPHandler(episodes, conversations, enqueuer, &wiki.FileStore{Directory: filepath.Join(dir, "wikis")}, false))
		t.Cleanup(server.Close)
		client := mcp.NewClient(&mcp.Implementation{Name: "pending-test", Version: "1"}, nil)
		session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: server.URL + "/mcp"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = session.Close() })
		return session
	}
	session := connect(queue)
	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range listed.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"get_conversation", "get_episode", "get_wiki", "recall", "remember"}) {
		t.Fatalf("unexpected System1 tools: %v", names)
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "remember", Arguments: map[string]any{"content": "A stored and queued observation."}})
	if err != nil || result.IsError {
		t.Fatalf("remember failed: %+v %v", result, err)
	}
	data, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var saved episode.Episode
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	refs, err := queue.List(ctx)
	if err != nil || len(refs) != 1 || refs[0].EpisodeID != saved.ID || !refs[0].RecordedAt.Equal(saved.RecordedAt) {
		t.Fatalf("successful remember was not queued: %+v %v", refs, err)
	}
	claim, err := queue.Claim(ctx, []string{saved.ID}, "dreamer", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if err := queue.Complete(ctx, claim); err != nil {
		t.Fatal(err)
	}
	archived, err := reader.Read(ctx, archive.Query{IDs: []string{saved.ID}})
	if err != nil || len(archived.Episodes) != 1 || archived.Episodes[0].Content != saved.Content {
		t.Fatalf("completion removed the source: %+v %v", archived, err)
	}
	// The failure is after the durable archive write, before enqueue succeeds.
	broken := connect(failingEnqueuer{})
	failed, err := broken.CallTool(ctx, &mcp.CallToolParams{Name: "remember", Arguments: map[string]any{"content": "Evidence saved before enqueue failed."}})
	if err != nil || !failed.IsError {
		t.Fatalf("enqueue failure was reported as success: %+v %v", failed, err)
	}
	reopened := &pending.FileStore{Path: queue.Path, Episodes: reader}
	recovered, err := reopened.List(ctx)
	if err != nil || len(recovered) != 1 || recovered[0].EpisodeID == saved.ID {
		t.Fatalf("unprocessed evidence was lost or completed evidence resurrected: %+v %v", recovered, err)
	}
	all, err := reader.Read(ctx, archive.Query{})
	if err != nil || len(all.Episodes) != 2 || all.Episodes[1].ID != recovered[0].EpisodeID {
		t.Fatalf("recovery changed archived episodes: %+v %v", all, err)
	}
}
