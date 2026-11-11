// i do not look at test code at all so idk
package rememberepisode

import (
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
	store := &JSONEpisodeStore{Directory: dir}
	tool := RememberEpisode{Store: store}
	input := RememberEpisodeInput{
		Content: "Tried a smaller batch; latency fell from 90ms to 30ms. Keep it for this workload.",
	}
	first, err := tool.Execute(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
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
	for _, want := range []Episode{first, second} {
		data, err := os.ReadFile(filepath.Join(dir, want.ID+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var got Episode
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("persisted record differs: got %+v, want %+v", got, want)
		}
	}
	if err := store.Save(context.Background(), first); !errors.Is(err, os.ErrExist) {
		t.Fatalf("existing chunk must not be overwritten: %v", err)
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

func TestJSONEpisodeStoreConcurrentWrites(t *testing.T) {
	dir := t.TempDir()
	tool := RememberEpisode{Store: &JSONEpisodeStore{Directory: dir}}
	var wg sync.WaitGroup
	for range 24 {
		wg.Go(func() {
			if _, err := tool.Execute(context.Background(), RememberEpisodeInput{Content: "A concurrent observation"}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 24 {
		t.Fatalf("expected 24 complete chunks and no temporary files, got %d", len(entries))
	}
	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil || !json.Valid(data) || filepath.Ext(entry.Name()) != ".json" {
			t.Fatalf("invalid stored chunk %s: %v", entry.Name(), err)
		}
	}
}

func TestJSONEpisodeStoreRejectsInvalidID(t *testing.T) {
	dir := t.TempDir()
	store := &JSONEpisodeStore{Directory: dir}
	for _, id := range []string{"", "../escaped", "/tmp/escaped", "not-hex"} {
		if err := store.Save(context.Background(), Episode{ID: id}); err == nil {
			t.Fatalf("accepted unsafe ID %q", id)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("invalid records wrote files: %v", err)
	}
}
