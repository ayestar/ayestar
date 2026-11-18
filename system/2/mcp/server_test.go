package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mem/system/2/core/conversation"
	"mem/system/2/core/dreamer"
	"mem/system/2/core/episode"
	"mem/system/2/core/episode/pending"
	getconversationcontext "mem/system/2/core/tools/get_conversation_context"
	getwiki "mem/system/2/core/tools/get_wiki"
	readepisodes "mem/system/2/core/tools/read_episodes"
	savewiki "mem/system/2/core/tools/save_wiki"
	searchwikis "mem/system/2/core/tools/search_wikis"
	"mem/system/2/core/wiki"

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
	reader := &episode.JSONLStore{Path: episodePath}
	work := &pending.FileStore{Path: filepath.Join(dir, "pending.json"), Episodes: reader}
	server := httptest.NewServer(newHTTPHandler(reader, &conversation.JSONLStore{Directory: dir}, &wiki.FileStore{Directory: filepath.Join(dir, "wikis")}, work, time.Minute))
	defer server.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "dreamer-test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: server.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	// The role must reach clients over MCP, not just exist in a repository file.
	initialized := session.InitializeResult()
	if initialized == nil || initialized.Instructions == "" || initialized.Instructions != dreamer.Instructions || !strings.Contains(initialized.Instructions, wiki.AuthoringGuide) {
		t.Fatal("MCP initialization did not deliver the canonical dreamer instructions")
	}
	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range listed.Tools {
		names[tool.Name] = true
		if tool.Name == savewiki.Name {
			data, err := json.Marshal(tool.InputSchema)
			if err != nil {
				t.Fatal(err)
			}
			var schema struct {
				Properties map[string]any `json:"properties"`
			}
			if err := json.Unmarshal(data, &schema); err != nil {
				t.Fatal(err)
			}
			if len(schema.Properties) != 2 || schema.Properties["id"] == nil || schema.Properties["content"] == nil {
				t.Fatalf("save_wiki exposed backend bookkeeping: %s", data)
			}
		}
		// Pending operations expose only selection and the backend-issued claim ID.
		if tool.Name == "claim_episodes" || tool.Name == "renew_episode_claim" || tool.Name == "complete_episodes" || tool.Name == "release_episodes" {
			encoded, err := json.Marshal(tool.InputSchema)
			if err != nil {
				t.Fatal(err)
			}
			var schema struct {
				Properties map[string]any `json:"properties"`
			}
			if err := json.Unmarshal(encoded, &schema); err != nil {
				t.Fatal(err)
			}
			count := 2
			if tool.Name == "claim_episodes" {
				count = 1
			}
			if len(schema.Properties) != count || schema.Properties["ids"] == nil || (count == 2 && schema.Properties["claim_id"] == nil) {
				t.Fatalf("%s exposes bookkeeping inputs: %s", tool.Name, encoded)
			}
		}
		// Check the actual schemas sent over tools/list, including nested output fields.
		t.Run(tool.Name+" schemas", func(t *testing.T) {
			assertSingleTypes(t, tool.InputSchema)
			assertSingleTypes(t, tool.OutputSchema)
			data, err := json.Marshal(tool.OutputSchema)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(data, []byte(`"fingerprint"`)) || bytes.Contains(data, []byte(`"expected_fingerprint"`)) {
				t.Fatal("model-facing output schema exposes internal hashes")
			}
		})
	}
	if len(names) != 10 || !names["list_pending_episodes"] || !names["claim_episodes"] || !names["renew_episode_claim"] || !names["complete_episodes"] || !names["release_episodes"] || !names[readepisodes.Name] || !names[getconversationcontext.Name] || !names[getwiki.Name] || !names[searchwikis.Name] || !names[savewiki.Name] {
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
	// Create and revise a wiki entirely through MCP, with citations checked
	// against the real episode reader and all hash bookkeeping kept internal.
	content := "# Quinn\n\nQuinn is allergic to shellfish.[^allergy]\n\n## References\n\n[^allergy]: episode:e1\n"
	var saved savewiki.Output
	call(savewiki.Name, map[string]any{"id": "quinn", "content": content}, &saved)
	if !saved.Created || !saved.Changed || saved.Wiki.ID != "quinn" || len(saved.ChangedSections) != 1 {
		t.Fatalf("wiki not created: %+v", saved)
	}
	var fetched getwiki.Output
	call(getwiki.Name, map[string]any{"ids": []string{"quinn", "missing"}}, &fetched)
	if len(fetched.Wikis) != 1 || len(fetched.MissingIDs) != 1 || fetched.Wikis[0].Content != saved.Wiki.Content {
		t.Fatalf("wiki lookup failed: %+v", fetched)
	}
	var found searchwikis.Output
	call(searchwikis.Name, map[string]any{"keywords": []string{"Quinn", "shellfish"}}, &found)
	if found.Method != "keyword" || len(found.Matches) != 1 || found.Matches[0].Wiki.ID != "quinn" || found.Matches[0].Sections[0].ID != "quinn:(Top)" {
		t.Fatalf("wiki search failed: %+v", found)
	}
	modified := strings.Replace(content, "Quinn is allergic to shellfish.", "Quinn has a shellfish allergy.", 1)
	var updated savewiki.Output
	call(savewiki.Name, map[string]any{"id": "quinn", "content": modified}, &updated)
	if updated.Created || !updated.Changed || updated.Wiki.Content != modified {
		t.Fatalf("wiki update failed: %+v", updated)
	}
	for _, args := range []map[string]any{
		{"id": "quinn", "content": content, "expected_fingerprint": saved.Wiki.Fingerprint},
		{"id": "unsupported", "content": "# Unsupported\n\nA claim.[^p]\n\n## References\n\n[^p]: episode:missing\n"},
		{"id": "uncited", "content": "# Uncited\n\nA claim without evidence.\n\n## References\n"},
		{"id": "quinn", "content": strings.Replace(content, "## References\n\n", "", 1)},
		{"id": "quinn", "content": content + "\n## Extra\n\nMisplaced content.\n"},
	} {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: savewiki.Name, Arguments: args})
		if err == nil && !result.IsError {
			t.Fatalf("invalid wiki save succeeded: %+v", args)
		}
	}
	if strings.Count(updated.Wiki.Content, "## ") != 1 || !strings.Contains(updated.Wiki.Content, "## References") || len(updated.Wiki.Sections) != 1 {
		t.Fatal("wiki needs References without redundant content sections")
	}
	var all getwiki.Output
	call(getwiki.Name, map[string]any{}, &all)
	if len(all.Wikis) != 1 || all.Wikis[0].Content != updated.Wiki.Content {
		t.Fatal("failed saves changed persisted pages")
	}

	// Wiki saves leave the original episode and conversation evidence unchanged.
	got, err := os.ReadFile(episodePath)
	if err != nil || !bytes.Equal(got, episodeData) {
		t.Fatal("episode source was modified")
	}
	got, err = os.ReadFile(conversationPath)
	if err != nil || !bytes.Equal(got, conversationData) {
		t.Fatal("conversation source was modified")
	}
}

func TestEpisodeCitationRecoveryOverHTTP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dir := t.TempDir()
	id := "7d5e63d55779527c68c3261b3bcd13b5"
	episodePath := filepath.Join(dir, "episodes.jsonl")
	record := episode.Episode{ID: id, Content: "Considering Apple on father's recommendation.", RecordedAt: time.Now().UTC()}
	data, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(episodePath, append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	wikiDir := filepath.Join(dir, "wikis")
	reader := &episode.JSONLStore{Path: episodePath}
	work := &pending.FileStore{Path: filepath.Join(dir, "pending.json"), Episodes: reader}
	server := httptest.NewServer(newHTTPHandler(reader, &conversation.JSONLStore{Directory: dir}, &wiki.FileStore{Directory: wikiDir}, work, time.Minute))
	defer server.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "citation-test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: server.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	content := "# Investing\n\nConsidering Apple on father's recommendation.[^source]\n\n## References\n\n[^source]: episode:7d5e63d55797a5caf6c45e4ecb97b5\n"
	failed, err := session.CallTool(ctx, &mcp.CallToolParams{Name: savewiki.Name, Arguments: map[string]any{"id": "investing", "content": content}})
	if err != nil || !failed.IsError {
		t.Fatalf("malformed episode reference did not fail: %+v %v", failed, err)
	}
	failure, err := json.Marshal(failed.Content)
	if err != nil || !bytes.Contains(failure, []byte("read_episodes")) || !bytes.Contains(failure, []byte("No wiki was saved")) {
		t.Fatalf("MCP client did not receive recovery guidance: %s %v", failure, err)
	}
	if _, err := os.Stat(filepath.Join(wikiDir, "investing.wiki")); !os.IsNotExist(err) {
		t.Fatalf("failed save wrote a wiki: %v", err)
	}
	// Follow the tool's recovery path using only the exposed MCP operations.
	read, err := session.CallTool(ctx, &mcp.CallToolParams{Name: readepisodes.Name, Arguments: map[string]any{"query": "Apple"}})
	if err != nil || read.IsError {
		t.Fatalf("source retrieval failed: %+v %v", read, err)
	}
	encoded, err := json.Marshal(read.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var episodes readepisodes.Output
	if err := json.Unmarshal(encoded, &episodes); err != nil || len(episodes.Episodes) != 1 || episodes.Episodes[0].Citation != "episode:7d5e63d5" {
		t.Fatalf("read did not expose a usable short citation: %s %v", encoded, err)
	}
	content = strings.Replace(content, "episode:7d5e63d55797a5caf6c45e4ecb97b5", episodes.Episodes[0].Citation, 1)
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: savewiki.Name, Arguments: map[string]any{"id": "investing", "content": content}})
	if err != nil || result.IsError {
		t.Fatalf("short citation did not save: %+v %v", result, err)
	}
	encoded, err = json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var saved savewiki.Output
	if err := json.Unmarshal(encoded, &saved); err != nil || !saved.Created || len(saved.Wiki.EpisodeIDs) != 1 || saved.Wiki.EpisodeIDs[0] != id {
		t.Fatalf("canonical evidence identity was lost: %s %v", encoded, err)
	}
	stored, err := os.ReadFile(filepath.Join(wikiDir, "investing.wiki"))
	if err != nil || !bytes.Contains(stored, []byte("[^source]: episode:"+id)) {
		t.Fatalf("full episode ID was not persisted: %s %v", stored, err)
	}
}
