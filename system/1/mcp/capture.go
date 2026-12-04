package main

import (
	"context"
	"encoding/json"
	"net/http"

	"mem/system/2/core/conversation"
)

type conversationLinker interface {
	LinkConversation(ctx context.Context, episodeID, conversationID, capturedAfter string) error
}

func newCaptureHandler(episodes conversationLinker, conversations conversation.Writer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			ConversationID string                `json:"conversation_id"`
			Messages       []conversation.Upload `json:"messages"`
			EpisodeID      string                `json:"episode_id,omitempty"`
			CapturedAfter  string                `json:"captured_after,omitempty"`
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
