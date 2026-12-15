package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"mem/system/2/core/episode"
	"mem/system/2/core/store"
	savewiki "mem/system/2/core/tools/save_wiki"
)

// Deterministic vectors let a question match a note with no words in common.
type testModel struct{}

func (testModel) Key() string { return "test" }
func (testModel) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, text := range texts {
		out[i] = []float32{1, 0}
		if text == "Lunch" {
			out[i] = []float32{0, 1}
		}
	}
	return out, nil
}

func portalStore(t *testing.T) *store.Backend {
	t.Helper()
	db, err := store.Open(t.Context(), store.Config{DataDir: t.TempDir(), Network: "test", Embeddings: testModel{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	for i, text := range []string{"Lunch", "Booked a flight", "Purchased a ticket"} {
		note := episode.Episode{ID: "original" + strconv.Itoa(i), Content: text, RecordedAt: time.Unix(int64(i+1), 0)}
		if err := db.Episodes.Save(t.Context(), note); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func TestPortalSearch(t *testing.T) {
	db := portalStore(t)
	search := episodeSearchHandler(db.EpisodeSearch, testModel{})
	for i, expected := range []string{"Booked a flight", "Purchased a ticket"} {
		body := `{"query":"travel plans","limit":1,"offset":` + strconv.Itoa(i) + `}`
		w := httptest.NewRecorder()
		search(w, httptest.NewRequest("POST", "/episode-search", strings.NewReader(body)))
		var page episode.Result
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || page.TotalMatching != 2 ||
			len(page.Episodes) != 1 || page.Episodes[0].Content != expected || page.HasMore != (i == 0) {
			t.Fatalf("unexpected results: %s", w.Body.String())
		}
	}
	w := httptest.NewRecorder()
	episodeSearchHandler(db.EpisodeSearch, nil)(w, httptest.NewRequest("POST", "/episode-search", strings.NewReader(`{"query":"flight","limit":1}`)))
	if !strings.Contains(w.Body.String(), `"fallback":true`) || !strings.Contains(w.Body.String(), "Booked a flight") {
		t.Fatal(w.Body.String())
	}
}

func TestPortalSearchFiltersBeforePagination(t *testing.T) {
	db := portalStore(t)
	search := episodeSearchHandler(db.EpisodeSearch, testModel{})
	for _, filter := range []string{
		`"since":"1970-01-01T00:00:03Z"`,
		`"phrase":"PURCHASED a"`,
		`"ids":["original2"]`,
	} {
		body := `{"query":"travel plans","limit":1,` + filter + `}`
		w := httptest.NewRecorder()
		search(w, httptest.NewRequest("POST", "/episode-search", strings.NewReader(body)))
		var page episode.Result
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || page.TotalMatching != 1 ||
			len(page.Episodes) != 1 || page.Episodes[0].ID != "original2" || page.HasMore {
			t.Fatalf("filter %s: %s", filter, w.Body.String())
		}
	}
}

func TestPortalDelete(t *testing.T) {
	db := portalStore(t)
	ctx := t.Context()
	save := savewiki.Tool{Wikis: db.Wikis, Episodes: db.Episodes}
	input := savewiki.Input{ID: "travel", Content: "# Travel\n\nTickets[^1]\n\n## References\n\n[^1]: episode:original1"}
	first, err := save.Execute(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	input.Content = strings.Replace(input.Content, "Travel", "Trip", 1)
	input.ExpectedFingerprint = first.Wiki.Fingerprint
	current, err := save.Execute(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("DELETE /wikis/{id}", deleteWikiHandler(db.Wikis))
	check := func(version string, want int) {
		t.Helper()
		req := httptest.NewRequest("DELETE", "/wikis/travel", nil)
		req.Header.Set("If-Match", strconv.Quote(version))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("got %d, want %d", w.Code, want)
		}
	}
	check("", 400)
	check(first.Wiki.Fingerprint, 412)
	check(current.Wiki.Fingerprint, 204)
	pages, err := db.Wikis.Get(ctx, nil)
	if err != nil || len(pages.Wikis) != 0 {
		t.Fatalf("wiki still present: %v %v", pages, err)
	}
	notes, err := db.Episodes.Read(ctx, episode.Query{NewestFirst: true, Limit: 1})
	if err != nil || notes.TotalMatching != 3 || notes.Episodes[0].ID != "original2" {
		t.Fatalf("unexpected archive: %v %v", notes, err)
	}
}
