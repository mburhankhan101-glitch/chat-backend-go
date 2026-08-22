package handlers

import "net/http"

// writeErr is used by chat_handler.go and list_users_handler.go.
// writeJSON itself already exists in auth_handler.go — not redeclared here.
func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
