// Package api wires the HTTP routes and request handlers for /api/v1.
package api

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/time/rate"

	"csmoments.org/backend/internal/config"
	"csmoments.org/backend/internal/storage"
)

type Server struct {
	pool  *pgxpool.Pool
	cfg   *config.Config
	store storage.Storage

	loginLimiter    *ipRateLimiter
	registerLimiter *ipRateLimiter
}

func NewServer(pool *pgxpool.Pool, cfg *config.Config, store storage.Storage) *Server {
	return &Server{
		pool:  pool,
		cfg:   cfg,
		store: store,
		// Generous enough for a real user who mistypes a password a few
		// times, tight enough to make online brute-forcing impractical.
		loginLimiter:    newIPRateLimiter(rate.Every(10*time.Second), 5),
		registerLimiter: newIPRateLimiter(rate.Every(30*time.Second), 3),
	}
}

func (s *Server) Router() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", s.handleHealthz)

	mux.HandleFunc("POST /api/v1/auth/register", s.registerLimiter.middleware(s.handleRegister))
	mux.HandleFunc("POST /api/v1/auth/login", s.loginLimiter.middleware(s.handleLogin))
	mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/v1/auth/me", requireSession(s.pool, s.cfg.SessionCookieName, s.handleMe))

	mux.HandleFunc("POST /api/v1/demos", requireSession(s.pool, s.cfg.SessionCookieName, s.handleUploadDemo))
	mux.HandleFunc("GET /api/v1/demos", requireSession(s.pool, s.cfg.SessionCookieName, s.handleListDemos))
	mux.HandleFunc("GET /api/v1/demos/{id}", requireSession(s.pool, s.cfg.SessionCookieName, s.handleGetDemo))
	mux.HandleFunc("GET /api/v1/demos/{id}/download", requireSession(s.pool, s.cfg.SessionCookieName, s.handleDownloadDemo))
	mux.HandleFunc("GET /api/v1/demos/{id}/log", requireSession(s.pool, s.cfg.SessionCookieName, s.handleDownloadLog))
	mux.HandleFunc("DELETE /api/v1/demos/{id}", requireSession(s.pool, s.cfg.SessionCookieName, s.handleDeleteDemo))

	mux.HandleFunc("GET /api/v1/status", s.handleStatus)

	return mux
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if err := s.pool.Ping(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "db_unavailable", "database ping failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
