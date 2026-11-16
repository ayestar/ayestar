package rememberepisode

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestArchiveRetriesPreserveProvenanceAndRepairUnfinishedTail(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store := &JSONLEpisodeStore{Directory: dir}
	first := Episode{ID: "first", Content: "Original evidence.", RecordedAt: time.Now().UTC()}
	if err := store.Save(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := store.LinkConversation(ctx, first.ID, "conversation", "message"); err != nil {
		t.Fatal(err)
	}
	if err := (&JSONLEpisodeStore{Directory: dir}).Save(ctx, first); err != nil {
		t.Fatalf("retried archive write failed: %v", err)
	}
	path := filepath.Join(dir, "episodes.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var linked Episode
	if err := json.Unmarshal(bytes.TrimSpace(data), &linked); err != nil || linked.ConversationID != "conversation" || linked.CapturedAfter != "message" {
		t.Fatalf("retry duplicated or changed the linked episode: %+v %v", linked, err)
	}
	conflict := first
	conflict.Content = "Different evidence."
	if err := store.Save(ctx, conflict); err == nil {
		t.Fatal("same ID was allowed to change an experience")
	}
	if err := os.WriteFile(path, append(data, []byte(`{"id":"interrupted"`)...), 0600); err != nil {
		t.Fatal(err)
	}
	second := Episode{ID: "second", Content: "New evidence.", RecordedAt: first.RecordedAt.Add(time.Second)}
	if err := store.Save(ctx, second); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	if len(lines) != 2 || !json.Valid(lines[0]) || !json.Valid(lines[1]) || bytes.Contains(data, []byte("interrupted")) {
		t.Fatalf("unfinished append poisoned later records: %s", data)
	}
	// A complete final record without its newline also remains a distinct record.
	if err := os.WriteFile(path, bytes.TrimSpace(data), 0600); err != nil {
		t.Fatal(err)
	}
	third := Episode{ID: "third", Content: "More evidence.", RecordedAt: second.RecordedAt.Add(time.Second)}
	if err := store.Save(ctx, third); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(path)
	if err != nil || len(bytes.Split(bytes.TrimSpace(data), []byte("\n"))) != 3 {
		t.Fatal("missing newline merged complete records")
	}
}

func TestIndependentArchiveWritersCannotLoseProvenanceOrAppends(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	first := &JSONLEpisodeStore{Directory: dir}
	second := &JSONLEpisodeStore{Directory: dir}
	original := Episode{ID: "original", Content: "Evidence.", RecordedAt: time.Now().UTC()}
	if err := first.Save(ctx, original); err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	for i := range 12 {
		workers.Add(1)
		go func(i int) {
			defer workers.Done()
			if err := first.Save(ctx, Episode{ID: fmt.Sprintf("new-%d", i), Content: "A new experience.", RecordedAt: original.RecordedAt}); err != nil {
				t.Error(err)
			}
		}(i)
		workers.Add(1)
		go func() {
			defer workers.Done()
			if err := second.LinkConversation(ctx, original.ID, "conversation", "message"); err != nil {
				t.Error(err)
			}
		}()
	}
	workers.Wait()
	data, err := os.ReadFile(filepath.Join(dir, "episodes.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	if len(lines) != 13 {
		t.Fatalf("provenance rewrite lost appended episodes: %d", len(lines))
	}
	var linked Episode
	if err := json.Unmarshal(lines[0], &linked); err != nil || linked.ConversationID != "conversation" {
		t.Fatal("concurrent append lost provenance")
	}
}
