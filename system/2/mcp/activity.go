package main

import (
	"encoding/json"
	"log"
	"mime"
	"net/http"

	"mem/system/2/core/activity"
)

func activityHandler(store activity.Store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /dreamer-events", func(w http.ResponseWriter, r *http.Request) {
		events, err := store.Recent(r.Context(), 100)
		if err != nil {
			log.Printf("read dreamer events: %v", err)
			http.Error(w, "could not read Dreamer activity", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(events)
	})
	mux.HandleFunc("POST /dreamer-events", func(w http.ResponseWriter, r *http.Request) {
		media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if media != "application/json" {
			http.Error(w, "expected JSON", 415)
			return
		}
		var e activity.Event
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&e); err != nil || !e.Valid() {
			http.Error(w, "invalid Dreamer event", 400)
			return
		}
		if err := store.Record(r.Context(), e); err != nil {
			log.Printf("save dreamer event: %v", err)
			http.Error(w, "could not record Dreamer activity", 500)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return mux
}
