package play

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/mail"
)

// How an emailed code behaves.
const (
	codeLifetime      = 15 * time.Minute
	maxCodeAttempts   = 5                // wrong guesses before the code is dead and a new one is needed
	resendCooldown    = 60 * time.Second // minimum gap between two emails of one kind to the same team
	maxSendsPerHour   = 5
	sendTimeout       = 20 * time.Second
	codeDigits        = 6
	codeSpace   int64 = 1000000
)

// What a code is for.
const (
	purposeVerify = "verify" // confirms the leader's email at registration and approves the team
	purposeReset  = "reset"  // proves control of the email before a forgotten password is replaced
)

// Errors for the code steps. A wrong code, an unknown email, an expired code and a team in the wrong state all look the same
// to the caller, so the answers cannot be used to find out which emails are registered.
var (
	ErrBadCode          = errors.New("play: wrong or expired code")
	ErrCodeLocked       = errors.New("play: too many wrong codes, a new one is needed")
	ErrMailBusy         = errors.New("play: too many emails are being sent right now")
	ErrRegistrationFull = errors.New("play: the event has reached its team limit")
)

// hourlyBudget counts emails sent in the last hour across the whole api.
type hourlyBudget struct {
	mu    sync.Mutex
	limit int
	sent  []time.Time
}

func (budget *hourlyBudget) prune(now time.Time) {
	cutoff := now.Add(-time.Hour)
	keep := budget.sent[:0]
	for _, at := range budget.sent {
		if at.After(cutoff) {
			keep = append(keep, at)
		}
	}
	budget.sent = keep
}

// hasRoom reports whether another email may go out.
func (budget *hourlyBudget) hasRoom() bool {
	budget.mu.Lock()
	defer budget.mu.Unlock()
	budget.prune(time.Now())

	return budget.limit <= 0 || len(budget.sent) < budget.limit
}

// take records one email.
func (budget *hourlyBudget) take() {
	budget.mu.Lock()
	defer budget.mu.Unlock()
	now := time.Now()
	budget.prune(now)
	budget.sent = append(budget.sent, now)
}

// newCode returns a random six digit code, with leading zeros kept.
func newCode() (string, error) {
	number, err := rand.Int(rand.Reader, big.NewInt(codeSpace))
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("%0*d", codeDigits, number.Int64()), nil
}

// codeHash is a keyed hash of the code for one team and purpose. The key is the server secret, so a copy of the database
// alone cannot be used to find a code by trying all million.
func (service *Service) codeHash(teamID string, purpose string, code string) []byte {
	mac := hmac.New(sha256.New, []byte(service.Config.SessionSecret))
	mac.Write([]byte("email-code:" + purpose + ":" + teamID + ":" + code))

	return mac.Sum(nil)
}

// sendMail delivers a message in the background, so a slow mail server never holds up a request and the time a request takes
// does not show whether an email was sent.
func (service *Service) sendMail(message mail.Message) {
	service.mailWait.Add(1)
	go func() {
		defer service.mailWait.Done()
		ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
		defer cancel()
		if err := service.Mailer.Send(ctx, message); err != nil {
			slog.Error("could not send an email", "error", err)
		}
	}()
}

// WaitMail blocks until every email queued so far has been handed to the mail server. Tests use it.
func (service *Service) WaitMail() { service.mailWait.Wait() }

// linkTo is the portal address of a page for an email, behind a lead-in word such as " at", or nothing when the address is unknown.
func (service *Service) linkTo(path string, leadIn string) string {
	if service.Config.Event.PortalURL == "" {
		return ""
	}

	return leadIn + ": " + service.Config.Event.PortalURL + path
}

func (service *Service) eventName() string {
	if service.Config.Event.Name == "" {
		return "The DevOps Hackathon"
	}

	return service.Config.Event.Name
}

// issueCode stores a fresh code for a team and queues the email. It is limited to one email a minute and five an hour for each
// team and purpose; a request over the limit is quietly ignored, so a caller cannot tell whether a team exists.
func (service *Service) issueCode(ctx context.Context, teamID string, address string, purpose string) error {
	code, err := newCode()
	if err != nil {
		return err
	}
	allowed := false
	err = service.Store.InTx(ctx, func(tx pgx.Tx) error {
		var sentAt, windowStart time.Time
		var sendCount int
		lookup := tx.QueryRow(ctx, `SELECT sent_at, send_count, window_start FROM email_verifications WHERE team_id = $1 AND purpose = $2 FOR UPDATE`, teamID, purpose).Scan(&sentAt, &sendCount, &windowStart)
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
			INSERT INTO email_verifications (team_id, purpose, code_hash, expires_at, attempts, sent_at, send_count, window_start)
			VALUES ($1, $2, $3, $4, 0, $5, $6, $7)
			ON CONFLICT (team_id, purpose) DO UPDATE SET code_hash = $3, expires_at = $4, attempts = 0, sent_at = $5, send_count = $6, window_start = $7`,
			teamID, purpose, service.codeHash(teamID, purpose, code), now.Add(codeLifetime), now, sendCount+1, windowStart)

		return err
	})
	if err != nil || !allowed {
		return err
	}
	service.mailBudget.take()

	name := service.eventName()
	message := mail.Message{To: address}
	// Plain, friendly wording, and the code is at the end of the subject: a subject that starts with a number looks like spam.
	switch purpose {
	case purposeReset:
		message.Subject = fmt.Sprintf("Reset your password for %s: %s", name, code)
		message.Body = fmt.Sprintf("Hello,\n\n"+
			"We received a request to reset your team's password for %s.\n\n"+
			"Your code is %s\n\n"+
			"To choose a new password, enter the code on the password reset page%s\n\n"+
			"The code works for %d minutes.\n\n"+
			"If you did not ask for this, you can ignore this email. Your password stays the same.\n\n"+
			"Thank you,\n%s\n",
			name, code, service.linkTo("/forgot", ""), int(codeLifetime.Minutes()), name)
	default:
		message.Subject = fmt.Sprintf("Your code for %s: %s", name, code)
		message.Body = fmt.Sprintf("Hello,\n\n"+
			"Thank you for registering your team for %s. There is one step left: please confirm your email address.\n\n"+
			"Your code is %s\n\n"+
			"Enter it on the confirmation page%s\n\n"+
			"The code works for %d minutes. If it runs out, you can ask for a new one on the same page.\n\n"+
			"If you did not register a team, you can ignore this email.\n\n"+
			"See you there,\n%s\n",
			name, code, service.linkTo("/verify", ""), int(codeLifetime.Minutes()), name)
	}
	service.sendMail(message)

	return nil
}

// SendVerificationCode emails a fresh verification code to a team that is still pending. ErrMailBusy means the hourly email
// budget of the whole api is used up; it is the same answer for everyone, so it reveals nothing about any one email.
func (service *Service) SendVerificationCode(ctx context.Context, email string) error {
	return service.sendCodeFor(ctx, email, purposeVerify, "pending")
}

// SendResetCode emails a password reset code to an approved team.
func (service *Service) SendResetCode(ctx context.Context, email string) error {
	return service.sendCodeFor(ctx, email, purposeReset, "approved")
}

func (service *Service) sendCodeFor(ctx context.Context, email string, purpose string, wantStatus string) error {
	if !service.mailBudget.hasRoom() {
		return ErrMailBusy
	}
	var teamID, address, status string
	err := service.Store.Pool.QueryRow(ctx, `SELECT id::text, leader_email, status FROM teams WHERE lower(leader_email) = lower($1)`, strings.TrimSpace(email)).Scan(&teamID, &address, &status)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && status != wantStatus) {
		return nil
	}
	if err != nil {
		return err
	}

	return service.issueCode(ctx, teamID, address, purpose)
}

// checkCode tests a typed code against the stored one inside a transaction. It returns nil when the code is right. A wrong
// guess is counted; after five the code is locked. The caller finishes the work (approve the team, set the password) in the
// same transaction and the code row is deleted with it.
func (service *Service) checkCode(ctx context.Context, tx pgx.Tx, teamID string, purpose string, code string) (verdict error, err error) {
	var stored []byte
	var expires time.Time
	var attempts int
	lookup := tx.QueryRow(ctx, `SELECT code_hash, expires_at, attempts FROM email_verifications WHERE team_id = $1 AND purpose = $2 FOR UPDATE`, teamID, purpose).Scan(&stored, &expires, &attempts)
	if errors.Is(lookup, pgx.ErrNoRows) {
		return ErrBadCode, nil
	}
	if lookup != nil {
		return nil, lookup
	}
	if attempts >= maxCodeAttempts {
		return ErrCodeLocked, nil
	}
	if time.Now().After(expires) || len(code) != codeDigits || !hmac.Equal(stored, service.codeHash(teamID, purpose, code)) {
		if _, err := tx.Exec(ctx, `UPDATE email_verifications SET attempts = attempts + 1 WHERE team_id = $1 AND purpose = $2`, teamID, purpose); err != nil {
			return nil, err
		}
		if attempts+1 >= maxCodeAttempts {
			return ErrCodeLocked, nil
		}

		return ErrBadCode, nil
	}
	if _, err := tx.Exec(ctx, `DELETE FROM email_verifications WHERE team_id = $1 AND purpose = $2`, teamID, purpose); err != nil {
		return nil, err
	}

	return nil, nil
}

// VerifyEmail checks the code a team leader typed. The right code approves the team, unless the event already has its full
// number of teams. Every wrong answer (unknown email, wrong code, expired code, a team that is not pending) returns
// ErrBadCode, except that after five wrong guesses the code is locked and ErrCodeLocked says to ask for a new one.
func (service *Service) VerifyEmail(ctx context.Context, email string, code string) error {
	code = strings.TrimSpace(code)
	var teamID, status string
	err := service.Store.Pool.QueryRow(ctx, `SELECT id::text, status FROM teams WHERE lower(leader_email) = lower($1)`, strings.TrimSpace(email)).Scan(&teamID, &status)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && status != "pending") {
		return ErrBadCode
	}
	if err != nil {
		return err
	}

	var result error
	err = service.Store.InTx(ctx, func(tx pgx.Tx) error {
		verdict, err := service.checkCode(ctx, tx, teamID, purposeVerify, code)
		if err != nil {
			return err
		}
		if verdict != nil {
			result = verdict
			return nil
		}
		// The right code. Approve the team if there is still room, counting only teams that have proved their email.
		if limit := service.Config.Event.MaxTeams; limit > 0 {
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7001)`); err != nil {
				return err
			}
			var approved int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM teams WHERE status = 'approved'`).Scan(&approved); err != nil {
				return err
			}
			if approved >= limit {
				result = ErrRegistrationFull
				return errRollbackKeepCode
			}
		}
		_, err = tx.Exec(ctx, `UPDATE teams SET status = 'approved', email_verified_at = now() WHERE id = $1 AND status = 'pending'`, teamID)

		return err
	})
	if errors.Is(err, errRollbackKeepCode) {
		return result
	}
	if err != nil {
		return err
	}

	return result
}

// errRollbackKeepCode undoes the transaction (so the code is not used up) while the caller still returns the real reason.
var errRollbackKeepCode = errors.New("play: roll back")

// ResetPassword replaces a forgotten password when the leader proves control of the registered email with the emailed code.
// Every other login of the team ends. Wrong answers all look the same, as in VerifyEmail.
func (service *Service) ResetPassword(ctx context.Context, email string, code string, newPassword string) error {
	if len(newPassword) < 10 || len(newPassword) > 200 {
		return FieldErrors{"newPassword": "Use at least 10 characters."}
	}
	code = strings.TrimSpace(code)
	var teamID, status string
	err := service.Store.Pool.QueryRow(ctx, `SELECT id::text, status FROM teams WHERE lower(leader_email) = lower($1)`, strings.TrimSpace(email)).Scan(&teamID, &status)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && status != "approved") {
		return ErrBadCode
	}
	if err != nil {
		return err
	}
	hash, err := service.Hasher.Hash(newPassword)
	if err != nil {
		return err
	}

	var result error
	err = service.Store.InTx(ctx, func(tx pgx.Tx) error {
		verdict, err := service.checkCode(ctx, tx, teamID, purposeReset, code)
		if err != nil {
			return err
		}
		if verdict != nil {
			result = verdict
			return nil
		}
		_, err = tx.Exec(ctx, `UPDATE teams SET password_hash = $2, must_change_password = false WHERE id = $1`, teamID, hash)

		return err
	})
	if err != nil {
		return err
	}
	if result == nil {
		_ = service.Sessions.DeleteForTeam(ctx, teamID)
	}

	return result
}

// PurgeStaleTeams deletes teams that never confirmed their email within a day, which frees their name and emails.
func (service *Service) PurgeStaleTeams(ctx context.Context) (int64, error) {
	tag, err := service.Store.Pool.Exec(ctx, `DELETE FROM teams WHERE status = 'pending' AND created_at < now() - interval '24 hours'`)

	return tag.RowsAffected(), err
}
