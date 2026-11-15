package episode

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestJSONLReadsSelectionAndLiveUpdates(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "episodes.jsonl")
	store := &JSONLStore{Path: path}
	at := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	records := []Episode{
		{ID: "e1", Content: "Loves Quinn.", RecordedAt: at, ConversationID: "c1", CapturedAfter: "m1"},
		{ID: "e2", Content: "Concerned about NVDA exposure.", RecordedAt: at.Add(time.Hour), ConversationID: "c2"},
		{ID: "e3", Content: "Quinn's birthday is June 12.", RecordedAt: at.Add(2 * time.Hour), ConversationID: "c1"},
	}
	rewrite := func() {
		t.Helper()
		var data []byte
		for _, e := range records {
			b, err := json.Marshal(e)
			if err != nil {
				t.Fatal(err)
			}
			data = append(data, append(b, '\n')...)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	rewrite()
	cases := []struct {
		name    string
		query   Query
		want    []string
		total   int
		more    bool
		missing []string
	}{
		{name: "all without a fixed batch", want: []string{"e1", "e2", "e3"}, total: 3},
		{name: "keywords", query: Query{Query: "BIRTHDAY quinn"}, want: []string{"e3"}, total: 1},
		{name: "conversation", query: Query{ConversationID: "c1"}, want: []string{"e1", "e3"}, total: 2},
		{name: "IDs and missing evidence", query: Query{IDs: []string{"e3", "missing", "e1", "missing"}}, want: []string{"e1", "e3"}, total: 2, missing: []string{"missing"}},
		{name: "inclusive timestamp", query: Query{Since: &records[1].RecordedAt, Until: &records[1].RecordedAt}, want: []string{"e2"}, total: 1},
		{name: "explicit response window", query: Query{Offset: 1, Limit: 1}, want: []string{"e2"}, total: 3, more: true},
		{name: "past end", query: Query{Offset: int(^uint(0) >> 1)}, want: []string{}, total: 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := store.Read(ctx, tc.query)
			if err != nil {
				t.Fatal(err)
			}
			ids := make([]string, 0, len(got.Episodes))
			for _, e := range got.Episodes {
				ids = append(ids, e.ID)
			}
			if !reflect.DeepEqual(ids, tc.want) || got.TotalMatching != tc.total || got.HasMore != tc.more || !reflect.DeepEqual(got.MissingIDs, tc.missing) {
				t.Fatalf("unexpected selection: %+v", got)
			}
			if got.Episodes == nil {
				t.Fatal("empty episode arrays must not become null")
			}
			if tc.more && (got.NextOffset == nil || *got.NextOffset != 2) {
				t.Fatalf("missing continuation: %+v", got)
			}
		})
	}
	// A partially appended final record must remain visible as incomplete coverage.
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"id":"e4"`); err != nil {
		t.Fatal(err)
	}
	f.Close()
	got, err := store.Read(ctx, Query{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Episodes) != 3 || !got.IncompleteTail {
		t.Fatalf("unfinished append was hidden: %+v", got)
	}
	f, err = os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(",\"content\":\"Later experience.\",\"recorded_at\":\"2026-11-15T15:00:00Z\"}\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	got, err = store.Read(ctx, Query{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Episodes) != 4 || got.IncompleteTail {
		t.Fatalf("completed append was not refreshed: %+v", got)
	}
	// Provenance can be filled in by System1 after the episode's initial append.
	records[0].ConversationID = "updated"
	rewrite()
	got, err = store.Read(ctx, Query{IDs: []string{"e1"}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Episodes[0].ConversationID != "updated" {
		t.Fatal("reader cached stale provenance")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := store.Read(canceled, Query{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("ignored cancellation: %v", err)
	}
	for _, q := range []Query{{Limit: -1}, {Offset: -1}, {IDs: []string{" "}}, {Since: &records[2].RecordedAt, Until: &records[0].RecordedAt}} {
		if _, err := store.Read(ctx, q); err == nil {
			t.Fatalf("accepted invalid query: %+v", q)
		}
	}
	if err := os.WriteFile(path, []byte("{not-json}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Read(ctx, Query{}); err == nil {
		t.Fatal("corrupt complete record was silently ignored")
	}
}
