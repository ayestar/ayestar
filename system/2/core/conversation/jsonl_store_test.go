package conversation

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestContextWindowsAndActivity(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store := &JSONLStore{Directory: dir}
	path := filepath.Join(dir, "c1.jsonl")
	at := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	ids := []string{"user", "assistant", "call", "result", "user-2", "assistant-2"}
	var data []byte
	for i, id := range ids {
		recorded := at.Add(time.Duration(i) * time.Second)
		message := Message{ID: id, Sequence: i + 9, RecordedAt: &recorded, Item: map[string]any{"type": "message", "role": "user", "content": "context"}}
		b, err := json.Marshal(message)
		if err != nil {
			t.Fatal(err)
		}
		data = append(data, append(b, '\n')...)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	got, err := store.ReadContext(ctx, Query{ConversationID: "c1", AroundID: "call", Before: 1, After: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Messages) != 3 || got.Messages[0].ID != "assistant" || got.Messages[1].ID != "call" || got.Messages[2].ID != "result" || !got.HasMoreBefore || !got.HasMoreAfter {
		t.Fatalf("wrong context window: %+v", got)
	}
	if got.Messages[1].Sequence != 11 {
		t.Fatal("item position was confused with a potentially sparse stored sequence")
	}
	if got.Activity.TotalItems != 6 || got.Activity.LastItemID != "assistant-2" || got.Activity.LastRecordedAt == nil || !got.Activity.LastRecordedAt.Equal(at.Add(5*time.Second)) {
		t.Fatalf("activity described only the returned window: %+v", got.Activity)
	}
	whole, err := store.ReadContext(ctx, Query{ConversationID: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(whole.Messages) != 6 || whole.HasMoreBefore || whole.HasMoreAfter {
		t.Fatalf("wrong full conversation: %+v", whole)
	}
	maxInt := int(^uint(0) >> 1)
	expanded, err := store.ReadContext(ctx, Query{ConversationID: "c1", AroundID: "call", Before: maxInt, After: maxInt})
	if err != nil {
		t.Fatal(err)
	}
	if len(expanded.Messages) != 6 {
		t.Fatal("large window did not safely clamp to available context")
	}
	activity, err := store.Activity(ctx, []string{"c1", "missing", "c1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(activity) != 2 || !activity["c1"].Available || activity["missing"].Available {
		t.Fatalf("wrong availability: %+v", activity)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"id":"later","sequence":15,"recorded_at":"2026-11-15T12:01:00Z","item":{"type":"message","role":"assistant","content":"new"}}` + "\n" + `{"id":`); err != nil {
		t.Fatal(err)
	}
	f.Close()
	activity, err = store.Activity(ctx, []string{"c1"})
	if err != nil {
		t.Fatal(err)
	}
	if activity["c1"].TotalItems != 7 || activity["c1"].LastItemID != "later" || !activity["c1"].IncompleteTail {
		t.Fatalf("live activity was stale or concealed partial data: %+v", activity)
	}
	for _, q := range []Query{{ConversationID: "../outside"}, {ConversationID: "c1", Before: -1}, {ConversationID: "c1", After: 1}} {
		if _, err := store.ReadContext(ctx, q); err == nil {
			t.Fatalf("accepted invalid request: %+v", q)
		}
	}
	if _, err := store.ReadContext(ctx, Query{ConversationID: "missing"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing conversation: %v", err)
	}
	if _, err := store.ReadContext(ctx, Query{ConversationID: "c1", AroundID: "missing"}); !errors.Is(err, ErrItemNotFound) {
		t.Fatalf("missing anchor: %v", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := store.ReadContext(canceled, Query{ConversationID: "c1"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("ignored cancellation: %v", err)
	}
}
