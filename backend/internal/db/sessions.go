package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"csmoments.org/backend/internal/models"
)

// CreateSession inserts a new session row for userID, keyed by tokenHash.
func CreateSession(ctx context.Context, pool *pgxpool.Pool, tokenHash []byte, userID string, ttl time.Duration, userAgent, ipAddress string) (*models.Session, error) {
	var s models.Session
	expiresAt := time.Now().Add(ttl)
	err := pool.QueryRow(ctx, `
		INSERT INTO sessions (token_hash, user_id, expires_at, user_agent, ip_address)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING token_hash, user_id, created_at, expires_at, last_seen_at, user_agent, ip_address
	`, tokenHash, userID, expiresAt, userAgent, ipAddress).Scan(
		&s.TokenHash, &s.UserID, &s.CreatedAt, &s.ExpiresAt, &s.LastSeenAt, &s.UserAgent, &s.IPAddress,
	)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// GetSessionUser looks up a live (non-expired) session by tokenHash and
// returns the associated user. Returns ErrNotFound if the session is
// missing or expired. Also bumps last_seen_at.
func GetSessionUser(ctx context.Context, pool *pgxpool.Pool, tokenHash []byte) (*models.User, error) {
	var user models.User
	err := pool.QueryRow(ctx, `
		WITH updated AS (
			UPDATE sessions SET last_seen_at = now()
			WHERE token_hash = $1 AND expires_at > now()
			RETURNING user_id
		)
		SELECT u.id, u.email, u.password_hash, u.display_name, u.created_at, u.updated_at
		FROM updated JOIN users u ON u.id = updated.user_id
	`, tokenHash).Scan(&user.ID, &user.Email, &user.PasswordHash, &user.DisplayName, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &user, nil
}

// DeleteSession removes a session row by tokenHash (logout).
func DeleteSession(ctx context.Context, pool *pgxpool.Pool, tokenHash []byte) error {
	_, err := pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}
