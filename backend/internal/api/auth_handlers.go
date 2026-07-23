package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/mail"
	"strings"

	"csmoments.org/backend/internal/auth"
	"csmoments.org/backend/internal/db"
)

// dummyPasswordHash is verified against on a login attempt for an email that
// doesn't exist, purely so that path costs about the same as a real wrong-password
// check — otherwise "unknown email" would return measurably faster than "wrong
// password", letting an attacker enumerate registered addresses by timing alone.
var dummyPasswordHash = mustHashDummyPassword()

func mustHashDummyPassword() string {
	hash, err := auth.HashPassword("dummy-password-for-timing-safety")
	if err != nil {
		panic(fmt.Sprintf("precomputing dummy password hash: %v", err))
	}
	return hash
}

type registerRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userResponse struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
}

const (
	minPasswordLength = 8
	// maxPasswordLength bounds argon2's hashing cost — without a cap, a client
	// could submit a multi-megabyte "password" and force expensive hashing on
	// every attempt (a cheap DoS lever otherwise).
	maxPasswordLength    = 256
	maxDisplayNameLength = 100
	// maxAuthBodyBytes caps the raw request body for the small JSON auth
	// endpoints, so a client can't force the server to buffer an arbitrarily
	// large body just to parse a two-field JSON object.
	maxAuthBodyBytes = 16 * 1024
)

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxAuthBodyBytes)

	var req registerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "malformed or oversized JSON body")
		return
	}

	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if _, err := mail.ParseAddress(req.Email); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_email", "email is not a valid address")
		return
	}
	if len(req.Password) < minPasswordLength || len(req.Password) > maxPasswordLength {
		writeError(w, http.StatusBadRequest, "weak_password", "password must be between 8 and 256 characters")
		return
	}
	req.DisplayName = strings.TrimSpace(req.DisplayName)
	if len(req.DisplayName) > maxDisplayNameLength {
		writeError(w, http.StatusBadRequest, "invalid_display_name", "display name is too long")
		return
	}
	if req.DisplayName == "" {
		req.DisplayName = req.Email
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to hash password")
		return
	}

	user, err := db.CreateUser(r.Context(), s.pool, req.Email, hash, req.DisplayName)
	if err != nil {
		if err == db.ErrEmailTaken {
			writeError(w, http.StatusConflict, "email_taken", "an account with this email already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to create user")
		return
	}

	if err := s.startSession(w, r, user.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to start session")
		return
	}

	writeJSON(w, http.StatusCreated, userResponse{ID: user.ID, Email: user.Email, DisplayName: user.DisplayName})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxAuthBodyBytes)

	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "malformed or oversized JSON body")
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))

	// Hash a dummy password even when the account doesn't exist, so this
	// request takes roughly the same time either way — a login endpoint that
	// returns faster for unknown emails than for a wrong password is a timing
	// side-channel for enumerating registered addresses.
	user, err := db.GetUserByEmail(r.Context(), s.pool, req.Email)
	if err != nil {
		_, _ = auth.VerifyPassword(req.Password, dummyPasswordHash)
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
		return
	}

	ok, err := auth.VerifyPassword(req.Password, user.PasswordHash)
	if err != nil || !ok {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
		return
	}

	if err := s.startSession(w, r, user.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to start session")
		return
	}

	writeJSON(w, http.StatusOK, userResponse{ID: user.ID, Email: user.Email, DisplayName: user.DisplayName})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(s.cfg.SessionCookieName)
	if err == nil && cookie.Value != "" {
		_ = db.DeleteSession(r.Context(), s.pool, auth.HashSessionToken(cookie.Value))
	}
	http.SetCookie(w, s.expiredCookie())
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	writeJSON(w, http.StatusOK, userResponse{ID: user.ID, Email: user.Email, DisplayName: user.DisplayName})
}

// startSession creates a session row for userID and sets the session cookie on the response.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, userID string) error {
	rawToken, tokenHash, err := auth.NewSessionToken()
	if err != nil {
		return err
	}
	if _, err := db.CreateSession(r.Context(), s.pool, tokenHash, userID, s.cfg.SessionTTL, r.UserAgent(), clientIP(r)); err != nil {
		return err
	}
	http.SetCookie(w, s.sessionCookie(rawToken))
	return nil
}

func (s *Server) sessionCookie(rawToken string) *http.Cookie {
	return &http.Cookie{
		Name:     s.cfg.SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.SessionCookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(s.cfg.SessionTTL.Seconds()),
	}
}

func (s *Server) expiredCookie() *http.Cookie {
	return &http.Cookie{
		Name:     s.cfg.SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.SessionCookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	}
}

func clientIP(r *http.Request) string {
	host := r.RemoteAddr
	if idx := strings.LastIndex(host, ":"); idx != -1 {
		return host[:idx]
	}
	return host
}
