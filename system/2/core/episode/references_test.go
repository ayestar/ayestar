package episode

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEpisodeCitationsResolveAgainstWholeStore(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "episodes.jsonl")
	store := &JSONLStore{Path: path}
	at := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	records := []Episode{
		{ID: "7d5e63d55779527c68c3261b3bcd13b5", Content: "Considering Apple.", RecordedAt: at, ConversationID: "c1"},
		{ID: "406646ed5df97a5caf6c45e4ecb97a51", Content: "Loves Quinn.", RecordedAt: at, ConversationID: "c2"},
		{ID: "deadbeef111111111111111111111111", Content: "First collision.", RecordedAt: at, ConversationID: "c1"},
		{ID: "deadbeef222222222222222222222222", Content: "Second collision.", RecordedAt: at, ConversationID: "c2"},
	}
	var data bytes.Buffer
	for _, record := range records {
		if err := json.NewEncoder(&data).Encode(record); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	apple, err := store.Read(ctx, Query{Query: "Apple", Limit: 1})
	if err != nil || len(apple.Episodes) != 1 || apple.Episodes[0].Citation != "episode:7d5e63d5" || apple.Episodes[0].ID != records[0].ID {
		t.Fatalf("missing usable citation or changed identity: %+v %v", apple, err)
	}
	selected, err := store.Read(ctx, Query{IDs: []string{"7d5e63d5", "406646ed"}})
	if err != nil || len(selected.Episodes) != 2 || len(selected.MissingIDs) != 0 || selected.Episodes[0].ID != records[0].ID || selected.Episodes[1].ID != records[1].ID {
		t.Fatalf("unique prefixes did not resolve: %+v %v", selected, err)
	}
	// Filters and pagination must never turn a globally ambiguous prefix into
	// an apparently unique reference.
	if _, err := store.Read(ctx, Query{IDs: []string{"deadbeef"}, ConversationID: "c1", Limit: 1}); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("ambiguous reference was accepted: %v", err)
	}
	collision, err := store.Read(ctx, Query{Query: "First", Limit: 1})
	if err != nil || len(collision.Episodes) != 1 || collision.Episodes[0].Citation != "episode:"+records[2].ID {
		t.Fatalf("filtered read issued an ambiguous citation: %+v %v", collision, err)
	}
	exact, err := store.Read(ctx, Query{IDs: []string{records[2].ID}})
	if err != nil || len(exact.Episodes) != 1 || exact.Episodes[0].ID != records[2].ID {
		t.Fatalf("full IDs failed after a prefix collision: %+v %v", exact, err)
	}
	wrong := "7d5e63d55797a5caf6c45e4ecb97b5"
	missing, err := store.Read(ctx, Query{IDs: []string{wrong, "7d5e63d5", wrong}})
	if err != nil || len(missing.Episodes) != 1 || len(missing.MissingIDs) != 1 || missing.MissingIDs[0] != wrong {
		t.Fatalf("malformed ID was guessed or hidden: %+v %v", missing, err)
	}
	if tooShort, err := store.Read(ctx, Query{IDs: []string{"7d5"}}); err != nil || len(tooShort.Episodes) != 0 || len(tooShort.MissingIDs) != 1 {
		t.Fatalf("underspecified prefix was accepted: %+v %v", tooShort, err)
	}
	stored, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(stored, data.Bytes()) {
		t.Fatal("issuing citations modified episode storage")
	}
}
