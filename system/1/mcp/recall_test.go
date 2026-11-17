package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"mem/system/1/core/conversation"
	episode "mem/system/1/core/tools/remember_episode"
	archive "mem/system/2/core/episode"
	getconversation "mem/system/2/core/tools/get_conversation_context"
	getwiki "mem/system/2/core/tools/get_wiki"
	searchwikis "mem/system/2/core/tools/search_wikis"
	"mem/system/2/core/wiki"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestSystem1RecallOverHTTP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dir := t.TempDir()
	wikis := &wiki.FileStore{Directory: filepath.Join(dir, "wikis")}
	episodes := &episode.JSONLEpisodeStore{Directory: filepath.Join(dir, "episodes")}
	conversations := &conversation.JSONLStore{Directory: filepath.Join(dir, "conversations")}
	server := httptest.NewServer(newHTTPHandler(episodes, conversations, failingEnqueuer{}, wikis, false))
	defer server.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "recall-test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: server.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range listed.Tools {
		for _, schema := range []any{tool.InputSchema, tool.OutputSchema} {
			data, err := json.Marshal(schema)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(data, []byte(`"type":[`)) {
				t.Errorf("%s published an array-valued type: %s", tool.Name, data)
			}
		}
	}

	if err := episodes.Save(ctx, episode.Episode{ID: "e1", Content: "Morning workouts improved sleep.", RecordedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	if err := conversations.Append(ctx, "c1", []conversation.Message{
		{ID: "before", Item: json.RawMessage(`{"type":"message","role":"user","content":"I moved my workouts earlier."}`)},
		{ID: "capture", Item: json.RawMessage(`{"type":"message","role":"user","content":"I sleep better now."}`)},
		{ID: "after", Item: json.RawMessage(`{"type":"message","role":"assistant","content":"When do you work out now?"}`)},
	}); err != nil {
		t.Fatal(err)
	}
	if err := episodes.LinkConversation(ctx, "e1", "c1", "capture"); err != nil {
		t.Fatal(err)
	}

	// A wiki written after the client connects must be visible without a restart.
	for _, change := range []wiki.Change{
		{ID: "workouts", Content: "# Morning exercise\n\nMorning workouts improved sleep.[^source]\n\n## Scheduling\n\nSee [[calendar|Meeting hours]].\n\n## References\n\n[^source]: episode:e1\n"},
		{ID: "calendar", Content: "# Meeting hours\n\nMeetings start at ten.[^source]\n\n## References\n\n[^source]: episode:e2\n"},
	} {
		if _, err := wikis.Save(ctx, change); err != nil {
			t.Fatal(err)
		}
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
			t.Fatal(err)
		}
	}

	var found searchwikis.Output
	call("ponder", map[string]any{"query": "sleep"}, &found)
	if found.Method != "keyword" || len(found.Matches) != 1 {
		t.Fatalf("unexpected search result: %+v", found)
	}
	hit := found.Matches[0]
	if hit.Wiki.ID != "workouts" || len(hit.Sections) != 1 || hit.Sections[0].ID != "workouts:(Top)" ||
		len(hit.Wiki.Sections) != 2 || len(hit.Wiki.EpisodeIDs) != 1 || hit.Wiki.EpisodeIDs[0] != "e1" ||
		len(hit.Wiki.Links) != 1 || !hit.Wiki.Links[0].Exists {
		t.Fatalf("search did not return the whole wiki with its match, evidence, and link: %+v", hit)
	}

	var linked getwiki.Output
	call("get_wiki", map[string]any{"ids": []string{hit.Wiki.Links[0].WikiID, "missing"}}, &linked)
	if len(linked.Wikis) != 1 || linked.Wikis[0].Title != "Meeting hours" ||
		len(linked.MissingIDs) != 1 || linked.MissingIDs[0] != "missing" {
		t.Fatalf("could not follow the link or detect a missing page: %+v", linked)
	}
	var source archive.Episode
	call("get_episode", map[string]any{"id": "episode:" + hit.Wiki.EpisodeIDs[0]}, &source)
	if source.ID != "e1" || source.Content != "Morning workouts improved sleep." || source.ConversationID == "" || source.CapturedAfter == "" {
		t.Fatalf("episode did not resolve to archived evidence and provenance: %+v", source)
	}

	var excerpt getconversation.Output
	call("get_conversation", map[string]any{"conversation_id": source.ConversationID, "around_id": source.CapturedAfter, "before": 1}, &excerpt)
	messages := excerpt.Context.Messages
	if len(messages) != 2 || messages[0].ID != "before" || messages[1].ID != "capture" ||
		messages[1].Item["content"] != "I sleep better now." || !excerpt.Context.HasMoreAfter {
		t.Fatalf("capture point did not resolve to the requested transcript window: %+v", excerpt)
	}

	for _, invalid := range []mcp.CallToolParams{
		{Name: "get_wiki", Arguments: map[string]any{"ids": []string{}}},
		{Name: "get_episode", Arguments: map[string]any{"id": "missing"}},
		{Name: "get_episode", Arguments: map[string]any{"id": "episode:"}},
		{Name: "get_conversation", Arguments: map[string]any{"conversation_id": source.ConversationID, "around_id": "missing"}},
	} {
		result, err := session.CallTool(ctx, &invalid)
		if err == nil && !result.IsError {
			t.Errorf("%s accepted invalid input: %v", invalid.Name, invalid.Arguments)
		}
	}
}
