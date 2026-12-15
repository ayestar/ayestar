package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"mem/system/2/core/episode"
	"mem/system/2/core/semantic"
	"mem/system/2/core/store"
	"mem/system/2/core/wiki"
)

// These routes use the same network scope as /mcp without giving dreamers
// a wiki deletion tool.
func deleteWikiHandler(wikis store.Wikis) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		version, err := strconv.Unquote(r.Header.Get("If-Match"))
		if err != nil || version == "" || wiki.ValidateID(id) != nil {
			http.Error(w, "invalid wiki or revision", http.StatusBadRequest)
			return
		}
		err = wikis.Delete(r.Context(), id, version)
		switch {
		case errors.Is(err, wiki.ErrConflict):
			http.Error(w, "wiki changed or deleted", http.StatusPreconditionFailed)
		case err != nil:
			http.Error(w, "could not delete wiki", http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

func episodeSearchHandler(searcher store.EpisodeSearch, model semantic.Embedder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input episode.Query
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&input)
		text := strings.TrimSpace(input.Query)
		if err != nil || input.Validate() != nil || text == "" || len(text) > 2000 || input.Limit < 1 || input.Limit > 100 {
			http.Error(w, "invalid search", http.StatusBadRequest)
			return
		}
		// Only explicit filters should constrain the archive read. The question
		// is for ranking, not a requirement that every word appear in the note.
		input.Query = ""
		// Rank the whole question by meaning. Give exact phrases and names
		// an extra signal without requiring any individual word to appear.
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		hits, err := searcher.SearchFiltered(ctx, semantic.NewQuery(ctx, model, text, []string{text}), input)
		if err != nil && strings.HasPrefix(err.Error(), "ambiguous episode reference") {
			http.Error(w, "ambiguous episode reference", http.StatusBadRequest)
			return
		}
		fallback := err != nil
		if fallback && r.Context().Err() == nil {
			hits, err = searcher.SearchFiltered(r.Context(), semantic.NewQuery(r.Context(), nil, "", strings.Fields(text)), input)
		}
		if err != nil {
			http.Error(w, "could not search episodes", http.StatusServiceUnavailable)
			return
		}
		start := min(input.Offset, len(hits))
		end := start + min(input.Limit, len(hits)-start)
		page := episode.Result{Episodes: make([]episode.Episode, 0, end-start), TotalMatching: len(hits), HasMore: end < len(hits)}
		for _, hit := range hits[start:end] {
			page.Episodes = append(page.Episodes, hit.Episode)
		}
		if page.HasMore {
			page.NextOffset = &end
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(struct {
			episode.Result
			Fallback bool `json:"fallback"`
		}{page, fallback})
	}
}
