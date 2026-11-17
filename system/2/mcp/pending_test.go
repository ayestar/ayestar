package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"mem/system/2/core/conversation"
	"mem/system/2/core/episode"
	"mem/system/2/core/episode/pending"
	claimepisodes "mem/system/2/core/tools/claim_episodes"
	getwiki "mem/system/2/core/tools/get_wiki"
	listpendingepisodes "mem/system/2/core/tools/list_pending_episodes"
	readepisodes "mem/system/2/core/tools/read_episodes"
	renewepisodeclaim "mem/system/2/core/tools/renew_episode_claim"
	savewiki "mem/system/2/core/tools/save_wiki"
	"mem/system/2/core/wiki"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestDreamerPendingLifecycleOverHTTP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dir := t.TempDir()
	path := filepath.Join(dir, "episodes.jsonl")
	data := []byte(`{"id":"new","content":"Keeping morning workouts.","recorded_at":"2026-11-16T12:02:00Z"}
{"id":"old","content":"Morning workouts improved sleep.","recorded_at":"2026-11-16T12:00:00Z"}
{"id":"middle","content":"Considering a different project.","recorded_at":"2026-11-16T12:01:00Z"}
`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	reader := &episode.JSONLStore{Path: path}
	work := &pending.FileStore{Path: filepath.Join(dir, "pending.json"), Episodes: reader}
	server := httptest.NewServer(newHTTPHandler(reader, &conversation.JSONLStore{Directory: dir}, &wiki.FileStore{Directory: filepath.Join(dir, "wikis")}, work, time.Minute))
	defer server.Close()
	connect := func() *mcp.ClientSession {
		t.Helper()
		client := mcp.NewClient(&mcp.Implementation{Name: "dreamer", Version: "1"}, nil)
		session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: server.URL + "/mcp"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = session.Close() })
		return session
	}
	first, second := connect(), connect()
	call := func(session *mcp.ClientSession, name string, args map[string]any, output any) {
		t.Helper()
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || result.IsError {
			t.Fatalf("%s failed: %+v %v", name, result, err)
		}
		if output != nil {
			encoded, err := json.Marshal(result.StructuredContent)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(encoded, output); err != nil {
				t.Fatalf("%s output: %s %v", name, encoded, err)
			}
		}
	}
	fails := func(session *mcp.ClientSession, name string, args map[string]any) {
		t.Helper()
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err == nil && !result.IsError {
			t.Fatalf("%s unexpectedly succeeded: %v", name, args)
		}
	}
	available := func(want ...string) {
		t.Helper()
		var output listpendingepisodes.Output
		call(first, "list_pending_episodes", map[string]any{}, &output)
		got := make([]string, 0, len(output.References))
		for _, ref := range output.References {
			got = append(got, ref.EpisodeID)
		}
		if len(want) == 0 {
			want = []string{}
		}
		if !reflect.DeepEqual(got, want) || output.CurrentTime.IsZero() {
			t.Fatalf("pending order: got %v, want %v", got, want)
		}
	}
	available("old", "middle", "new")
	var claim claimepisodes.Output
	call(first, "claim_episodes", map[string]any{"ids": []string{"old", "new"}}, &claim)
	if claim.ClaimID == "" || !claim.ExpiresAt.After(claim.CurrentTime) || claim.ExpiresAt.Sub(claim.CurrentTime) > time.Minute {
		t.Fatalf("server did not supply a live claim: %+v", claim)
	}
	available("middle")
	fails(second, "claim_episodes", map[string]any{"ids": []string{"old"}})
	fails(second, "claim_episodes", map[string]any{"ids": []string{"middle", "old"}})
	available("middle") // A mixed unavailable selection cannot partially claim work.
	var renewed renewepisodeclaim.Output
	call(first, "renew_episode_claim", map[string]any{"claim_id": claim.ClaimID, "ids": claim.EpisodeIDs}, &renewed)
	if renewed.ClaimID != claim.ClaimID || renewed.ExpiresAt.Before(claim.ExpiresAt) {
		t.Fatalf("renewal did not preserve the claim: %+v", renewed)
	}
	call(first, "release_episodes", map[string]any{"claim_id": claim.ClaimID, "ids": []string{"new"}}, nil)
	available("middle", "new")

	var source readepisodes.Output
	call(first, "read_episodes", map[string]any{"ids": []string{"old"}}, &source)
	if len(source.Episodes) != 1 {
		t.Fatal("claimed evidence was not retrievable")
	}
	content := "# Morning exercise\n\nMorning workouts improved sleep.[^sleep]\n\n## References\n\n[^sleep]: " + source.Episodes[0].Citation + "\n"
	var saved savewiki.Output
	call(first, "save_wiki", map[string]any{"id": "morning-exercise", "content": content}, &saved)
	// Saving alone must not finish the episode: its live claim remains renewable.
	call(first, "renew_episode_claim", map[string]any{"claim_id": claim.ClaimID, "ids": []string{"old"}}, nil)
	call(first, "complete_episodes", map[string]any{"claim_id": claim.ClaimID, "ids": []string{"old"}}, nil)
	available("middle", "new")
	var archived readepisodes.Output
	call(second, "read_episodes", map[string]any{"ids": []string{"old"}}, &archived)
	if len(archived.Episodes) != 1 || archived.Episodes[0].Content != source.Episodes[0].Content {
		t.Fatal("completion removed or changed historical evidence")
	}
	var page getwiki.Output
	call(second, "get_wiki", map[string]any{"ids": []string{"morning-exercise"}}, &page)
	if len(page.Wikis) != 1 || page.Wikis[0].Content != saved.Wiki.Content {
		t.Fatal("completion changed the saved wiki")
	}

	var replacement claimepisodes.Output
	call(second, "claim_episodes", map[string]any{"ids": []string{"new"}}, &replacement)
	if replacement.ClaimID == claim.ClaimID {
		t.Fatal("new reservation reused the old claim ID")
	}
	for _, name := range []string{"renew_episode_claim", "release_episodes", "complete_episodes"} {
		fails(first, name, map[string]any{"claim_id": claim.ClaimID, "ids": []string{"new"}})
	}
	call(second, "release_episodes", map[string]any{"claim_id": replacement.ClaimID, "ids": replacement.EpisodeIDs}, nil)
	available("middle", "new")
	// A considered no-change result can complete without manufacturing a wiki.
	var noChange claimepisodes.Output
	call(first, "claim_episodes", map[string]any{"ids": []string{"middle"}}, &noChange)
	call(first, "complete_episodes", map[string]any{"claim_id": noChange.ClaimID, "ids": noChange.EpisodeIDs}, nil)
	available("new")
	for _, invalid := range []struct {
		name string
		args map[string]any
	}{
		{"claim_episodes", map[string]any{"ids": []string{}}},
		{"claim_episodes", map[string]any{"ids": []string{"new"}, "owner": "invented"}},
		{"claim_episodes", map[string]any{"ids": []string{"new"}, "lifetime": 999}},
		{"complete_episodes", map[string]any{"ids": []string{"new"}}},
		{"renew_episode_claim", map[string]any{"claim_id": "missing", "ids": []string{"new"}}},
	} {
		fails(first, invalid.name, invalid.args)
	}
	available("new")
	stored, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(stored, data) {
		t.Fatal("pending lifecycle modified the episode archive")
	}
}
