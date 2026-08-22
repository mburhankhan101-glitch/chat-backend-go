package middleware

import "net/http"

// SecurityHeaders sets sane default security headers — the Go hand-rolled
// equivalent of Node's `helmet` (Go has no single canonical port of it).
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		// This is a JSON API, not an HTML-serving app, so a locked-down CSP
		// costs nothing and blocks any accidental HTML/script responses.
		h.Set("Content-Security-Policy", "default-src 'none'")
		h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		next.ServeHTTP(w, r)
	})
}
