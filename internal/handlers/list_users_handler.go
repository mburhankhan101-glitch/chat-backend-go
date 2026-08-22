package handlers

import (
	"net/http"

	"chat-backend/internal/auth"
)

// UsersHandler wraps the auth repository for the single "list contacts"
// endpoint. Kept separate from auth_handler.go (register/login/refresh/etc.)
// since it's chat-driven, not identity-driven, even though it reads from
// the same users table.
type UsersHandler struct {
	repo *auth.Repository
}

func NewUsersHandler(repo *auth.Repository) *UsersHandler {
	return &UsersHandler{repo: repo}
}

// GET /api/v1/users — every user except the caller, for the contact list.
func (h *UsersHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	users, err := h.repo.ListUsersExcluding(r.Context(), userID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to load users")
		return
	}
	if users == nil {
		users = []auth.PublicUser{}
	}
	writeJSON(w, http.StatusOK, users)
}
