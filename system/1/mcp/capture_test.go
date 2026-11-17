// ai testing shit. i dont know
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"

	"mem/system/1/core/conversation"
	episode "mem/system/1/core/tools/remember_episode"
	archive "mem/system/2/core/episode"
	"mem/system/2/core/episode/pending"
	"mem/system/2/core/wiki"
)

// Exercise the actual Python adapter and HTTP handler together, without a model.
func TestCodexCaptureAndEpisodeContext(t *testing.T) {
	dir := t.TempDir()
	episodes := &episode.JSONLEpisodeStore{Directory: filepath.Join(dir, "episodes")}
	conversations := &conversation.JSONLStore{Directory: filepath.Join(dir, "conversations")}
	pendingEpisodes := &pending.FileStore{Path: filepath.Join(episodes.Directory, "pending.json"), Episodes: &archive.JSONLStore{Path: filepath.Join(episodes.Directory, "episodes.jsonl")}}
	handler := newHTTPHandler(episodes, conversations, pendingEpisodes, &wiki.FileStore{Directory: filepath.Join(dir, "wikis")}, false)
	var offline atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if offline.Load() {
			http.Error(w, "offline", 503)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	defer server.Close()
	script, err := filepath.Abs("../../../.codex/hooks/capture.py")
	if err != nil {
		t.Fatal(err)
	}
	transcript := filepath.Join(dir, "rollout.jsonl")
	appendRecord := func(kind string, payload any) {
		t.Helper()
		data, err := json.Marshal(map[string]any{"timestamp": "2026-11-14T12:00:00Z", "type": kind, "payload": payload})
		if err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(transcript, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.Write(append(data, '\n')); err != nil {
			t.Fatal(err)
		}
	}
	run := func(event string, fields map[string]any, wantFailure bool) {
		t.Helper()
		hook := map[string]any{"hook_event_name": event, "session_id": "parent-session", "transcript_path": transcript}
		for k, v := range fields {
			hook[k] = v
		}
		input, _ := json.Marshal(hook)
		cmd := exec.Command("python3", "-c", `import importlib.util,json,sys
spec=importlib.util.spec_from_file_location("capture",sys.argv[1]);m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m)
m.capture(json.load(sys.stdin),state_dir=sys.argv[2],endpoint=sys.argv[3])`, script, filepath.Join(dir, "cursor"), server.URL+"/capture")
		cmd.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1")
		cmd.Stdin = bytes.NewReader(input)
		output, err := cmd.CombinedOutput()
		if (err != nil) != wantFailure {
			t.Fatalf("%s: %s %v", event, output, err)
		}
	}
	appendRecord("session_meta", map[string]any{"id": "child-thread"})
	appendRecord("turn_context", map[string]any{"turn_id": "turn-1"})
	// Developer instructions and hidden reasoning are not dialogue.
	appendRecord("response_item", map[string]any{"type": "message", "id": "dev", "role": "developer", "content": "instructions"})
	appendRecord("response_item", map[string]any{"type": "reasoning", "id": "reason", "encrypted_content": "opaque"})
	for _, item := range []map[string]any{
		{"type": "message", "id": "user-1", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": "Morning workouts helped."}}},
		{"type": "message", "id": "assistant-1", "role": "assistant", "content": []any{map[string]any{"type": "output_text", "text": "Let us try it."}}},
		{"type": "function_call", "id": "call-1", "call_id": "tool-1", "name": "demo", "arguments": "{}"},
		{"type": "function_call_output", "id": "output-1", "call_id": "tool-1", "output": "worked"},
	} {
		appendRecord("response_item", item)
	}
	run("PreModelRequest", nil, false)
	// PostModelRequest can capture remember's call before PreToolUse fires.
	appendRecord("response_item", map[string]any{"type": "function_call", "id": "remember-call", "call_id": "remember-1", "name": "mcp__system1__remember", "arguments": "{}"})
	run("PostModelRequest", nil, false)
	fields := map[string]any{"tool_name": "mcp__system1__remember", "tool_use_id": "remember-1"}
	saved, err := (episode.RememberEpisode{Store: episodes}).Execute(context.Background(), episode.RememberEpisodeInput{Content: "Morning workouts helped."})
	if err != nil {
		t.Fatal(err)
	}
	// The post-tool worker can run after newer dialogue, before any pre-tool worker.
	appendRecord("event_msg", map[string]any{"type": "item_completed", "item": map[string]any{
		"type": "McpToolCall", "id": "remember-1", "server": "system1", "tool": "remember", "status": "completed", "result": map[string]any{"structuredContent": saved},
	}})
	appendRecord("response_item", map[string]any{"type": "message", "id": "later-dialogue", "role": "assistant", "content": "A later message."})
	run("PostToolUse", fields, false)
	run("PreModelRequest", nil, false) // An older hook running late must not move the link.
	run("PostToolUse", fields, false)
	appendRecord("response_item", map[string]any{"type": "message", "id": "assistant-2", "role": "assistant", "content": "Keep mornings free < 10."})
	offline.Store(true)
	run("Stop", nil, true)
	offline.Store(false)
	run("Stop", nil, false)
	run("PreCompact", nil, false)
	appendRecord("compacted", map[string]any{"message": "summary"})
	run("Stop", nil, false)
	// A partially written line is left for the next hook, not discarded.
	partial := []byte(`{"type":"response_item","payload":{"type":"message","role":"user","id":"user-2","content":"Next"}}`)
	f, err := os.OpenFile(transcript, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(partial); err != nil {
		t.Fatal(err)
	}
	run("Stop", nil, false)
	if _, err := f.Write([]byte("\n")); err != nil {
		t.Fatal(err)
	}
	f.Close()
	run("Stop", nil, false)
	data, err := os.ReadFile(filepath.Join(conversations.Directory, "codex-child-thread.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	if len(lines) != 8 {
		t.Fatalf("wanted 8 dialogue items without duplicates, got %d", len(lines))
	}
	var first conversation.Message
	for i, line := range lines {
		var message conversation.Message
		if err := json.Unmarshal(line, &message); err != nil {
			t.Fatal(err)
		}
		if message.Sequence != i+1 || message.TurnID != "turn-1" {
			t.Fatalf("lost order or turn: %+v", message)
		}
		if i == 0 {
			first = message
		}
	}
	// Reopening the store and replaying an item is also idempotent.
	reopened := &conversation.JSONLStore{Directory: conversations.Directory}
	if err := reopened.Append(context.Background(), "codex-child-thread", []conversation.Message{first}); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(filepath.Join(episodes.Directory, "episodes.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var linked episode.Episode
	if err := json.Unmarshal(bytes.TrimSpace(data), &linked); err != nil {
		t.Fatal(err)
	}
	if linked.ID != saved.ID || linked.Content != saved.Content || !linked.RecordedAt.Equal(saved.RecordedAt) || linked.ConversationID != "codex-child-thread" || linked.CapturedAfter != "output-1" {
		t.Fatalf("incorrect episode context: %+v", linked)
	}
	// Code-mode calls have a parent transcript call and a separate nested MCP ID.
	nested, err := (episode.RememberEpisode{Store: episodes}).Execute(context.Background(), episode.RememberEpisodeInput{Content: "A nested tool observation."})
	if err != nil {
		t.Fatal(err)
	}
	appendRecord("response_item", map[string]any{"type": "custom_tool_call", "id": "wrapper-call", "call_id": "wrapper-1", "name": "exec", "input": "call remember"})
	appendRecord("event_msg", map[string]any{"type": "item_completed", "item": map[string]any{
		"type": "McpToolCall", "id": "nested-1", "server": "system1", "tool": "remember", "status": "completed", "result": map[string]any{"structuredContent": nested},
	}})
	appendRecord("response_item", map[string]any{"type": "custom_tool_call_output", "id": "wrapper-output", "call_id": "wrapper-1", "output": "done"})
	appendRecord("response_item", map[string]any{"type": "message", "id": "after-nested", "role": "assistant", "content": "Newer dialogue."})
	run("Stop", nil, false) // Linking also works if the post-tool hook never completed.
	data, err = os.ReadFile(filepath.Join(episodes.Directory, "episodes.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	episodeLines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	if len(episodeLines) != 2 {
		t.Fatalf("wanted two episodes, got %d", len(episodeLines))
	}
	if err := json.Unmarshal(episodeLines[1], &linked); err != nil {
		t.Fatal(err)
	}
	if linked.ID != nested.ID || linked.ConversationID != "codex-child-thread" || linked.CapturedAfter != "wrapper-call" {
		t.Fatalf("nested result linked to later dialogue: %+v", linked)
	}
	if _, err := os.Stat(filepath.Join(conversations.Directory, "codex-parent-session.jsonl")); !os.IsNotExist(err) {
		t.Fatal("subagent was conflated with parent")
	}
}
