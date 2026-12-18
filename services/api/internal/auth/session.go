package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Kinds of login session.
const (
	KindTeam  = "team"
	KindAdmin = "admin"
)

// Lifetimes of a login.
const (
	teamLifetime  = 12 * time.Hour
	adminLifetime = 8 * time.Hour
)

// ErrNoSession means the cookie is missing, unknown or expired.
var ErrNoSession = errors.New("auth: no valid session")

// Session is a logged in team or admin.
type Session struct {
	Kind      string
	TeamID    string
	AdminID   string
	TokenHash []byte
	ExpiresAt time.Time
}

// Sessions stores login sessions in the database. Only a hash of the cookie value is stored.
type Sessions struct {
	pool   *pgxpool.Pool
	secret []byte
}

// NewSessions creates the session store. The secret signs CSRF tokens.
func NewSessions(pool *pgxpool.Pool, secret string) *Sessions {
	return &Sessions{pool: pool, secret: []byte(secret)}
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// Create starts a session and returns the cookie value to hand to the browser.
func (sessions *Sessions) Create(ctx context.Context, kind string, id string) (string, time.Time, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	lifetime := teamLifetime
	if kind == KindAdmin {
		lifetime = adminLifetime
	}
	expires := time.Now().Add(lifetime)

	var err error
	if kind == KindTeam {
		_, err = sessions.pool.Exec(ctx, `INSERT INTO auth_sessions (token_hash, kind, team_id, expires_at) VALUES ($1, 'team', $2, $3)`, hashToken(token), id, expires)
	} else {
		_, err = sessions.pool.Exec(ctx, `INSERT INTO auth_sessions (token_hash, kind, admin_id, expires_at) VALUES ($1, 'admin', $2, $3)`, hashToken(token), id, expires)
	}
	if err != nil {
		return "", time.Time{}, err
	}

	return token, expires, nil
}

// Lookup finds a live session of the wanted kind from a cookie value.
func (sessions *Sessions) Lookup(ctx context.Context, kind string, token string) (*Session, error) {
	if token == "" {
		return nil, ErrNoSession
	}
	hash := hashToken(token)
	session := &Session{Kind: kind, TokenHash: hash}
	var teamID, adminID *string
	err := sessions.pool.QueryRow(ctx, `SELECT team_id::text, admin_id::text, expires_at FROM auth_sessions WHERE token_hash = $1 AND kind = $2 AND expires_at > now()`, hash, kind).Scan(&teamID, &adminID, &session.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoSession
	}
	if err != nil {
		return nil, err
	}
	if teamID != nil {
		session.TeamID = *teamID
	}
	if adminID != nil {
		session.AdminID = *adminID
	}

	return session, nil
}

// Delete ends a session.
func (sessions *Sessions) Delete(ctx context.Context, token string) error {
	_, err := sessions.pool.Exec(ctx, `DELETE FROM auth_sessions WHERE token_hash = $1`, hashToken(token))
	return err
}

// DeleteForTeam ends every session of a team, used when a team is disqualified or its password is reset.
func (sessions *Sessions) DeleteForTeam(ctx context.Context, teamID string) error {
	_, err := sessions.pool.Exec(ctx, `DELETE FROM auth_sessions WHERE team_id = $1`, teamID)
	return err
}

// CSRFToken is derived from the session, so nothing extra is stored. The browser reads it from /me and sends it back
// in X-CSRF-Token on every state changing request.
func (sessions *Sessions) CSRFToken(session *Session) string {
	mac := hmac.New(sha256.New, sessions.secret)
	mac.Write([]byte("csrf:"))
	mac.Write(session.TokenHash)

	return hex.EncodeToString(mac.Sum(nil))
}

// CheckCSRF compares a token from a request with the expected one in constant time.
func (sessions *Sessions) CheckCSRF(session *Session, given string) bool {
	return hmac.Equal([]byte(sessions.CSRFToken(session)), []byte(given))
}

// Seed derives a team's seed for a challenge from the secret, so it cannot be guessed and never changes.
func (sessions *Sessions) Seed(teamID string, challengeID string) int64 {
	mac := hmac.New(sha256.New, sessions.secret)
	mac.Write([]byte("seed:" + teamID + "/" + challengeID))
	sum := mac.Sum(nil)

	return int64(uint64(sum[0])<<56|uint64(sum[1])<<48|uint64(sum[2])<<40|uint64(sum[3])<<32|uint64(sum[4])<<24|uint64(sum[5])<<16|uint64(sum[6])<<8|uint64(sum[7])) & 0x7fffffffffffffff
}

// PurgeExpired deletes old sessions.
func (sessions *Sessions) PurgeExpired(ctx context.Context) error {
	_, err := sessions.pool.Exec(ctx, `DELETE FROM auth_sessions WHERE expires_at < now()`)
	return err
}
