package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"chat-backend/internal/chat"
	appmw "chat-backend/internal/middleware"
)

// ChatHandler groups the REST (non-WS) chat endpoints.
type ChatHandler struct {
	service *chat.Service
}

func NewChatHandler(service *chat.Service) *ChatHandler {
	return &ChatHandler{service: service}
}

// userIDFromContext reads the authenticated user id that
// middleware.RequireAuth already places on the request context.
func userIDFromContext(r *http.Request) (uuid.UUID, bool) {
	return appmw.UserIDFromContext(r.Context())
}

// writeJSON / writeErr are already defined in auth_handler.go (same
// package) — reused here, not redeclared.

// GET /api/v1/conversations
func (h *ChatHandler) ListConversations(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	summaries, err := h.service.ListConversations(r.Context(), userID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to load conversations")
		return
	}
	if summaries == nil {
		summaries = []chat.ConversationSummary{}
	}
	writeJSON(w, http.StatusOK, summaries)
}

// GET /api/v1/conversations/{userID}/messages?before=<RFC3339>&limit=<n>
func (h *ChatHandler) GetMessages(w http.ResponseWriter, r *http.Request) {
	requester, ok := userIDFromContext(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	otherUserID, err := uuid.Parse(chi.URLParam(r, "userID"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid userID")
		return
	}

	var before *time.Time
	if raw := r.URL.Query().Get("before"); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "before must be RFC3339")
			return
		}
		before = &t
	}

	limit := chat.DefaultHistoryLimit
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			writeErr(w, http.StatusBadRequest, "limit must be a positive integer")
			return
		}
		limit = n
	}

	msgs, err := h.service.GetHistory(r.Context(), requester, otherUserID, before, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to load messages")
		return
	}
	if msgs == nil {
		msgs = []chat.Message{}
	}
	writeJSON(w, http.StatusOK, msgs)
}
