package pending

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
	"time"

	"mem/system/2/core/episode"

	"github.com/gofrs/flock"
)

func writeEpisodes(t *testing.T, path string, records []episode.Episode, appendOnly bool) {
	t.Helper()
	flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	if appendOnly {
		flags = os.O_CREATE | os.O_WRONLY | os.O_APPEND
	}
	file, err := os.OpenFile(path, flags, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	for _, record := range records {
		if err := json.NewEncoder(file).Encode(record); err != nil {
			t.Fatal(err)
		}
	}
	if err := file.Sync(); err != nil {
		t.Fatal(err)
	}
}

func availableIDs(t *testing.T, store Store, want ...string) {
	t.Helper()
	got, err := store.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(got))
	for _, ref := range got {
		ids = append(ids, ref.EpisodeID)
	}
	if len(want) == 0 {
		want = []string{}
	}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("available IDs: got %v, want %v", ids, want)
	}
}

func TestPendingLifecycleAndRecovery(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "episodes.jsonl")
	at := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	records := []episode.Episode{
		{ID: "new", Content: "Newest evidence.", RecordedAt: at.Add(2 * time.Hour)},
		{ID: "old", Content: "Oldest evidence.", RecordedAt: at},
		{ID: "middle", Content: "Middle evidence.", RecordedAt: at.Add(time.Hour)},
	}
	writeEpisodes(t, path, records, false)
	store := &FileStore{Path: filepath.Join(dir, "pending.json"), Episodes: &episode.JSONLStore{Path: path}}
	availableIDs(t, store, "old", "middle", "new")
	data, err := os.ReadFile(store.Path)
	if err != nil || bytes.Contains(data, []byte("evidence")) || bytes.Contains(data, []byte("content")) {
		t.Fatalf("pending work duplicated episode content: %s %v", data, err)
	}
	// An explicit related set can skip an unrelated episode between its members.
	claim, err := store.Claim(ctx, []string{"old", "new"}, "dreamer", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	availableIDs(t, store, "middle")
	released := claim
	released.EpisodeIDs = []string{"new"}
	if err := store.Release(ctx, released); err != nil {
		t.Fatal(err)
	}
	availableIDs(t, store, "middle", "new")
	finished := claim
	finished.EpisodeIDs = []string{"old"}
	if err := store.Complete(ctx, finished); err != nil {
		t.Fatal(err)
	}
	if err := store.Complete(ctx, finished); err != nil {
		t.Fatalf("completion receipt was not idempotent: %v", err)
	}
	if err := store.Enqueue(ctx, "old"); err != nil {
		t.Fatal(err)
	}
	reopened := &FileStore{Path: store.Path, Episodes: &episode.JSONLStore{Path: path}}
	availableIDs(t, reopened, "middle", "new")

	// Simulate termination after the durable append, before enqueue was called.
	late := episode.Episode{ID: "recovered", Content: "Saved before an interrupted enqueue.", RecordedAt: at.Add(-time.Hour)}
	writeEpisodes(t, path, []episode.Episode{late}, true)
	availableIDs(t, reopened, "recovered", "middle", "new")
	// Provenance rewrites preserve source order and must not resurrect completed IDs.
	records = append(records, late)
	records[1].ConversationID = "conversation"
	records[1].CapturedAfter = "message"
	writeEpisodes(t, path, records, false)
	availableIDs(t, reopened, "recovered", "middle", "new")
	stored, err := (&episode.JSONLStore{Path: path}).Read(ctx, episode.Query{IDs: []string{"old"}})
	if err != nil || len(stored.Episodes) != 1 || stored.Episodes[0].Content != records[1].Content {
		t.Fatalf("completion changed archived evidence: %+v %v", stored, err)
	}
	// Incomplete appends do not advance discovery past the last complete record.
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString(`{"id":"partial"`); err != nil {
		t.Fatal(err)
	}
	file.Close()
	availableIDs(t, reopened, "recovered", "middle", "new")
	// Losing history is not interpreted as an empty, successfully drained queue.
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := reopened.List(ctx); err == nil {
		t.Fatal("source truncation silently discarded work")
	}
}

func TestClaimExpiryRenewalAndStaleReceipts(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "episodes.jsonl")
	at := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	writeEpisodes(t, path, []episode.Episode{{ID: "episode", Content: "Evidence.", RecordedAt: at}}, false)
	now := at
	clock := func() time.Time { return now }
	first := &FileStore{Path: filepath.Join(dir, "pending.json"), Episodes: &episode.JSONLStore{Path: path}, now: clock}
	second := &FileStore{Path: first.Path, Episodes: first.Episodes, now: clock}
	claim, err := first.Claim(ctx, []string{"episode"}, "same-owner", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	now = at.Add(30 * time.Second)
	renewed, err := first.Renew(ctx, claim, time.Minute)
	if err != nil || !renewed.ExpiresAt.Equal(now.Add(time.Minute)) {
		t.Fatalf("renewal failed: %+v %v", renewed, err)
	}
	now = at.Add(61 * time.Second)
	if _, err := second.Claim(ctx, []string{"episode"}, "other", time.Minute); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("renewed claim was stolen: %v", err)
	}
	now = at.Add(91 * time.Second)
	replacement, err := second.Claim(ctx, []string{"episode"}, "same-owner", time.Minute)
	if err != nil || replacement.ID == claim.ID {
		t.Fatalf("expired work did not receive a new claim: %+v %v", replacement, err)
	}
	for _, operation := range []func() error{
		func() error { return first.Complete(ctx, claim) },
		func() error { return first.Release(ctx, claim) },
		func() error { _, err := first.Renew(ctx, claim, time.Minute); return err },
	} {
		if err := operation(); !errors.Is(err, ErrClaimLost) {
			t.Fatalf("stale receipt affected another claim: %v", err)
		}
	}
	availableIDs(t, first)
	if err := second.Complete(ctx, replacement); err != nil {
		t.Fatal(err)
	}
	availableIDs(t, first)
	archived, err := first.Episodes.Read(ctx, episode.Query{})
	if err != nil || len(archived.Episodes) != 1 {
		t.Fatal("completion removed the episode")
	}
}

func TestIndependentStoresClaimWholeSelectionsAtomically(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "episodes.jsonl")
	at := time.Now().UTC()
	writeEpisodes(t, path, []episode.Episode{
		{ID: "a", Content: "A.", RecordedAt: at},
		{ID: "b", Content: "B.", RecordedAt: at},
		{ID: "c", Content: "C.", RecordedAt: at},
	}, false)
	first := &FileStore{Path: filepath.Join(dir, "pending.json"), Episodes: &episode.JSONLStore{Path: path}}
	second := &FileStore{Path: first.Path, Episodes: &episode.JSONLStore{Path: path}}
	start := make(chan struct{})
	type outcome struct {
		claim Claim
		err   error
	}
	results := make(chan outcome, 2)
	var workers sync.WaitGroup
	for _, store := range []*FileStore{first, second} {
		workers.Add(1)
		go func(store *FileStore) {
			defer workers.Done()
			<-start
			claim, err := store.Claim(ctx, []string{"a", "b"}, "dreamer", time.Minute)
			results <- outcome{claim: claim, err: err}
		}(store)
	}
	close(start)
	workers.Wait()
	close(results)
	var winner Claim
	success, blocked := 0, 0
	for result := range results {
		if result.err == nil {
			winner = result.claim
			success++
		} else if errors.Is(result.err, ErrUnavailable) {
			blocked++
		} else {
			t.Fatal(result.err)
		}
	}
	if success != 1 || blocked != 1 {
		t.Fatalf("selection was claimed twice or split: success=%d blocked=%d", success, blocked)
	}
	availableIDs(t, first, "c")
	// A failed mixed selection cannot partially reserve the available member.
	if _, err := second.Claim(ctx, []string{"c", "a"}, "other", time.Minute); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("mixed unavailable selection succeeded: %v", err)
	}
	availableIDs(t, first, "c")
	third, err := second.Claim(ctx, []string{"c"}, "other", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	forged := winner
	forged.EpisodeIDs = []string{"a", "c"}
	if err := first.Complete(ctx, forged); !errors.Is(err, ErrClaimLost) {
		t.Fatalf("mixed ownership completion succeeded: %v", err)
	}
	if _, err := first.Renew(ctx, winner, time.Minute); err != nil {
		t.Fatal("failed completion partially removed owned episodes")
	}
	if err := first.Complete(ctx, winner); err != nil {
		t.Fatal(err)
	}
	if err := second.Release(ctx, third); err != nil {
		t.Fatal(err)
	}
	availableIDs(t, first, "c")
}

func TestPendingValidationAndLockCancellation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "episodes.jsonl")
	store := &FileStore{Path: filepath.Join(dir, "pending.json"), Episodes: &episode.JSONLStore{Path: path}}
	ctx := context.Background()
	for _, call := range []func() error{
		func() error { return store.Enqueue(ctx, "") },
		func() error { _, err := store.Claim(ctx, nil, "owner", time.Minute); return err },
		func() error { _, err := store.Claim(ctx, []string{"episode"}, "", time.Minute); return err },
		func() error { _, err := store.Claim(ctx, []string{"episode"}, "owner", 0); return err },
		func() error { return store.Complete(ctx, Claim{}) },
	} {
		if err := call(); err == nil {
			t.Fatal("invalid operation succeeded")
		}
	}
	if err := store.Enqueue(ctx, "missing"); err == nil {
		t.Fatal("missing episode was enqueued")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := store.List(canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation ignored: %v", err)
	}
	lock := flock.New(store.Path + ".lock")
	if err := lock.Lock(); err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	deadline, stop := context.WithTimeout(ctx, 30*time.Millisecond)
	defer stop()
	if _, err := store.List(deadline); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("lock wait ignored deadline: %v", err)
	}
}
