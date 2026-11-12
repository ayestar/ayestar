// i do not look at test code at all so idk
package rememberepisode

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
)

type storeFunc func(context.Context, Episode) error

func (f storeFunc) Save(ctx context.Context, e Episode) error { return f(ctx, e) }

func TestRememberEpisodePersistence(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "episodes")
	store := &JSONLEpisodeStore{Directory: dir}
	tool := RememberEpisode{Store: store}
	input := RememberEpisodeInput{
		Content: "Tried a smaller batch; latency fell from 90ms to 30ms. Keep it for this workload.",
	}
	first, err := tool.Execute(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	// Reopening the store must append to the existing log.
	tool.Store = &JSONLEpisodeStore{Directory: dir}
	second, err := tool.Execute(context.Background(), RememberEpisodeInput{
		Content: "The smaller batch still works under load.",
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == "" || first.ID == second.ID {
		t.Fatal("each call must create a new chunk with its own ID")
	}
	if first.RecordedAt.IsZero() || second.RecordedAt.IsZero() {
		t.Fatal("recording time must be generated automatically")
	}
	data, err := os.ReadFile(filepath.Join(dir, "episodes.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(data, []byte("\n")) {
		t.Fatal("JSONL records must end with a newline")
	}
	lines := bytes.Split(bytes.TrimSuffix(data, []byte("\n")), []byte("\n"))
	if len(lines) != 2 {
		t.Fatalf("expected two appended lines, got %d", len(lines))
	}
	for i, want := range []Episode{first, second} {
		var got Episode
		if err := json.Unmarshal(lines[i], &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("persisted record differs: got %+v, want %+v", got, want)
		}
	}
}

func TestRememberEpisodeFailures(t *testing.T) {
	calls := 0
	failure := errors.New("backend unavailable")
	tool := RememberEpisode{Store: storeFunc(func(context.Context, Episode) error {
		calls++
		return failure
	})}
	for _, input := range []RememberEpisodeInput{
		{}, {Content: " \n\t"},
	} {
		if _, err := tool.Execute(context.Background(), input); err == nil {
			t.Fatal("expected validation error")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := tool.Execute(ctx, RememberEpisodeInput{Content: "An observation"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation: %v", err)
	}
	if calls != 0 {
		t.Fatal("invalid or canceled input reached storage")
	}
	record, err := tool.Execute(context.Background(), RememberEpisodeInput{Content: "An observation"})
	if !errors.Is(err, failure) || record.ID != "" || calls != 1 {
		t.Fatalf("storage failure must not produce a success receipt: %+v, %v", record, err)
	}
}

func TestJSONLEpisodeStoreConcurrentWrites(t *testing.T) {
	dir := t.TempDir()
	tool := RememberEpisode{Store: &JSONLEpisodeStore{Directory: dir}}
	var wg sync.WaitGroup
	for range 24 {
		wg.Go(func() {
			if _, err := tool.Execute(context.Background(), RememberEpisodeInput{Content: "A concurrent observation\nwith a second line"}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "episodes.jsonl" {
		t.Fatalf("expected one JSONL file, got %v", entries)
	}
	data, err := os.ReadFile(filepath.Join(dir, "episodes.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSuffix(data, []byte("\n")), []byte("\n"))
	if len(lines) != 24 {
		t.Fatalf("expected 24 complete JSONL records, got %d", len(lines))
	}
	ids := make(map[string]bool)
	for _, line := range lines {
		var record Episode
		if err := json.Unmarshal(line, &record); err != nil {
			t.Fatal(err)
		}
		if record.Content != "A concurrent observation\nwith a second line" || record.ID == "" || ids[record.ID] {
			t.Fatalf("corrupted or duplicate record: %+v", record)
		}
		ids[record.ID] = true
	}
}
