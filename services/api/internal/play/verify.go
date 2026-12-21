package play

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/mail"
)

// How the email code behaves.
const (
	codeLifetime      = 15 * time.Minute
	maxCodeAttempts   = 5                // wrong guesses before the code is dead and a new one is needed
	resendCooldown    = 60 * time.Second // minimum gap between two emails to the same team
	maxSendsPerHour   = 5
	sendTimeout       = 20 * time.Second
	codeDigits        = 6
	codeSpace   int64 = 1000000
)

// Errors for the verification steps. A wrong code, an unknown email and an expired code all look the same to the caller.
var (
	ErrBadCode    = errors.New("play: wrong or expired code")
	ErrCodeLocked = errors.New("play: too many wrong codes, a new one is needed")
)

// newCode returns a random six digit code, with leading zeros kept.
func newCode() (string, error) {
	number, err := rand.Int(rand.Reader, big.NewInt(codeSpace))
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("%0*d", codeDigits, number.Int64()), nil
}

// codeHash is a keyed hash of the code for one team. The key is the server secret, so a copy of the database alone cannot be
// used to find a code by trying all million.
func (service *Service) codeHash(teamID string, code string) []byte {
	mac := hmac.New(sha256.New, []byte(service.Config.SessionSecret))
	mac.Write([]byte("email-code:" + teamID + ":" + code))

	return mac.Sum(nil)
}

// SendVerificationCode emails a fresh code to a team that is still pending. It is limited to one email a minute and five an
// hour for each team; a request over the limit is quietly ignored, so a caller cannot tell whether a team exists.
func (service *Service) SendVerificationCode(ctx context.Context, email string) error {
	var teamID, address, status string
	err := service.Store.Pool.QueryRow(ctx, `SELECT id::text, leader_email, status FROM teams WHERE lower(leader_email) = lower($1)`, strings.TrimSpace(email)).Scan(&teamID, &address, &status)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && status != "pending") {
		return nil
	}
	if err != nil {
		return err
	}

	code, err := newCode()
	if err != nil {
		return err
	}
	allowed := false
	err = service.Store.InTx(ctx, func(tx pgx.Tx) error {
		var sentAt, windowStart time.Time
		var sendCount int
		lookup := tx.QueryRow(ctx, `SELECT sent_at, send_count, window_start FROM email_verifications WHERE team_id = $1 FOR UPDATE`, teamID).Scan(&sentAt, &sendCount, &windowStart)
		now := time.Now()
		switch {
		case errors.Is(lookup, pgx.ErrNoRows):
			sendCount, windowStart = 0, now
		case lookup != nil:
			return lookup
		case now.Sub(sentAt) < resendCooldown:
			return nil
		case now.Sub(windowStart) > time.Hour:
			sendCount, windowStart = 0, now
		}
		if sendCount >= maxSendsPerHour {
			return nil
		}
		allowed = true
		_, err := tx.Exec(ctx, `
			INSERT INTO email_verifications (team_id, code_hash, expires_at, attempts, sent_at, send_count, window_start)
			VALUES ($1, $2, $3, 0, $4, $5, $6)
			ON CONFLICT (team_id) DO UPDATE SET code_hash = $2, expires_at = $3, attempts = 0, sent_at = $4, send_count = $5, window_start = $6`,
			teamID, service.codeHash(teamID, code), now.Add(codeLifetime), now, sendCount+1, windowStart)

		return err
	})
	if err != nil || !allowed {
		return err
	}

	sendContext, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	name := service.Config.Event.Name
	if name == "" {
		name = "The DevOps Hackathon"
	}

	return service.Mailer.Send(sendContext, mail.Message{
		To:      address,
		Subject: fmt.Sprintf("%s is your %s verification code", code, name),
		Body: fmt.Sprintf("Your verification code is %s\n\nEnter it on the registration page to confirm this email address. "+
			"The code works for %d minutes.\n\nIf you did not register a team, ignore this email and nothing will happen.\n\n%s\n",
			code, int(codeLifetime.Minutes()), name),
	})
}

// VerifyEmail checks the code a team leader typed. The right code approves the team. Every wrong answer (unknown email,
// wrong code, expired code, team no longer pending) returns ErrBadCode, except that after five wrong guesses the code is
// locked and ErrCodeLocked says to ask for a new one.
func (service *Service) VerifyEmail(ctx context.Context, email string, code string) error {
	code = strings.TrimSpace(code)
	var teamID, status string
	err := service.Store.Pool.QueryRow(ctx, `SELECT id::text, status FROM teams WHERE lower(leader_email) = lower($1)`, strings.TrimSpace(email)).Scan(&teamID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrBadCode
	}
	if err != nil {
		return err
	}
	if status == "approved" {
		// Already verified (or approved by an organiser): nothing more to do.
		return nil
	}
	if status != "pending" {
		return ErrBadCode
	}

	var result error
	err = service.Store.InTx(ctx, func(tx pgx.Tx) error {
		var stored []byte
		var expires time.Time
		var attempts int
		lookup := tx.QueryRow(ctx, `SELECT code_hash, expires_at, attempts FROM email_verifications WHERE team_id = $1 FOR UPDATE`, teamID).Scan(&stored, &expires, &attempts)
		if errors.Is(lookup, pgx.ErrNoRows) {
			result = ErrBadCode
			return nil
		}
		if lookup != nil {
			return lookup
		}
		if attempts >= maxCodeAttempts {
			result = ErrCodeLocked
			return nil
		}
		if time.Now().After(expires) || len(code) != codeDigits || !hmac.Equal(stored, service.codeHash(teamID, code)) {
			if _, err := tx.Exec(ctx, `UPDATE email_verifications SET attempts = attempts + 1 WHERE team_id = $1`, teamID); err != nil {
				return err
			}
			result = ErrBadCode
			if attempts+1 >= maxCodeAttempts {
				result = ErrCodeLocked
			}

			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE teams SET status = 'approved', email_verified_at = now() WHERE id = $1 AND status = 'pending'`, teamID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM email_verifications WHERE team_id = $1`, teamID)

		return err
	})
	if err != nil {
		return err
	}

	return result
}
