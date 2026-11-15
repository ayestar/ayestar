package main

import (
	"encoding/json"
	"net/http"

	"mem/system/1/core/conversation"
	episode "mem/system/1/core/tools/remember_episode"
)

func newCaptureHandler(episodes *episode.JSONLEpisodeStore, conversations conversation.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			ConversationID string                 `json:"conversation_id"`
			Messages       []conversation.Message `json:"messages"`
			EpisodeID      string                 `json:"episode_id,omitempty"`
			CapturedAfter  string                 `json:"captured_after,omitempty"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<20)).Decode(&input); err != nil {
			http.Error(w, "invalid capture", http.StatusBadRequest)
			return
		}
		if err := conversations.Append(r.Context(), input.ConversationID, input.Messages); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if input.EpisodeID != "" {
			found, err := conversations.Contains(r.Context(), input.ConversationID, input.CapturedAfter)
			if err != nil || !found {
				http.Error(w, "capture point not found", http.StatusBadRequest)
				return
			}
			if err := episodes.LinkConversation(r.Context(), input.EpisodeID, input.ConversationID, input.CapturedAfter); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
