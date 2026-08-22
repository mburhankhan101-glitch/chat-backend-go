package httpserver

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"chat-backend/internal/auth"
	"chat-backend/internal/chat"
	"chat-backend/internal/handlers"
	appmw "chat-backend/internal/middleware"
)

type Options struct {
	AllowedOrigins []string
	TrustProxy     bool
	JWTManager     *auth.JWTManager
	AuthService    *auth.Service
	AuthRepo       *auth.Repository

	// New for chat:
	ChatHandler  *handlers.ChatHandler
	UsersHandler *handlers.UsersHandler
	WSHandler    *chat.WSHandler
}

func NewRouter(opts Options) http.Handler {
	r := chi.NewRouter()

	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(chimw.Logger)
	r.Use(chimw.Recoverer)
	r.Use(chimw.Timeout(10 * time.Second))
	r.Use(appmw.SecurityHeaders)
	r.Use(appmw.CORS(opts.AllowedOrigins))

	authHandler := handlers.NewAuthHandler(opts.AuthService, opts.TrustProxy)
	loginLimiter := appmw.NewIPRateLimiter(5, 15*time.Minute, opts.TrustProxy)

	r.Route("/api/v1/auth", func(r chi.Router) {
		r.Post("/register", authHandler.Register)
		r.With(loginLimiter.Middleware).Post("/login", authHandler.Login)
		r.Post("/refresh", authHandler.Refresh)
		r.Post("/logout", authHandler.Logout)
	})

	// Every authenticated REST endpoint hangs here: /me plus the new chat
	// endpoints. All share the same RequireAuth middleware.
	r.Group(func(r chi.Router) {
		r.Use(appmw.RequireAuth(opts.JWTManager))

		r.Get("/api/v1/me", authHandler.Me(opts.AuthRepo))

		r.Get("/api/v1/users", opts.UsersHandler.ListUsers)
		r.Get("/api/v1/conversations", opts.ChatHandler.ListConversations)
		r.Get("/api/v1/conversations/{userID}/messages", opts.ChatHandler.GetMessages)
	})

	// WebSocket upgrade — auth happens inside WSHandler via ?token=, not via
	// the RequireAuth middleware, since browsers/WS clients can't set the
	// Authorization header during the handshake.
	r.Get("/ws", opts.WSHandler.ServeHTTP)

	r.Get("/health", func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	return r
}
