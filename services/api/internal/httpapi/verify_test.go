package httpapi

import (
	"context"
	"regexp"
	"testing"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/mail"
)

var codePattern = regexp.MustCompile(`code is (\d{6})`)

// codeFor reads the 6 digit code out of the newest email sent to an address.
func codeFor(t *testing.T, recorder *mail.Recorder, to string) string {
	t.Helper()
	message, ok := recorder.Last(to)
	if !ok {
		t.Fatalf("no email was sent to %s", to)
	}
	found := codePattern.FindStringSubmatch(message.Body)
	if found == nil {
		t.Fatalf("no code in the email: %q", message.Body)
	}

	return found[1]
}

// A new team gets an email with a code, cannot log in until it enters the code, and is approved by the right code alone.
func TestEmailCodeApprovesTheTeam(t *testing.T) {
	h := start(t, newDatabase(t))
	recorder := &mail.Recorder{}
	h.service.Mailer = recorder
	team := h.newClient()
	email := "verify@example.test"

	status, body, _ := team.call("POST", "/auth/register", validTeam("Verifiers", email))
	expect(t, status, 201, body)
	if recorder.Count(email) != 1 {
		t.Fatalf("expected one email, got %d", recorder.Count(email))
	}
	code := codeFor(t, recorder, email)

	// Not verified yet: the login says why.
	status, body, _ = team.call("POST", "/auth/login", map[string]any{"email": email, "password": "a long enough password"})
	expect(t, status, 403, body)
	if body["code"] != "email_not_verified" {
		t.Fatalf("expected email_not_verified, got %v", body["code"])
	}

	// A wrong code and an unknown email both get the same answer.
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	status, body, _ = team.call("POST", "/auth/verify-email", map[string]any{"email": email, "code": wrong})
	expect(t, status, 422, body)
	if body["code"] != "bad_code" {
		t.Fatalf("expected bad_code, got %v", body["code"])
	}
	status, body, _ = team.call("POST", "/auth/verify-email", map[string]any{"email": "nobody@example.test", "code": code})
	expect(t, status, 422, body)
	if body["code"] != "bad_code" {
		t.Fatalf("an unknown email must look like a wrong code, got %v", body["code"])
	}

	// The right code approves the team, with no organiser involved. Case of the email does not matter.
	status, body, _ = team.call("POST", "/auth/verify-email", map[string]any{"email": "VERIFY@example.test", "code": code})
	expect(t, status, 200, body)
	status, body, _ = team.call("POST", "/auth/login", map[string]any{"email": email, "password": "a long enough password"})
	expect(t, status, 200, body)

	// Entering the code again is harmless.
	status, body, _ = team.call("POST", "/auth/verify-email", map[string]any{"email": email, "code": code})
	expect(t, status, 200, body)
}

// Five wrong guesses kill the code; a new code must be requested. Resends are rate limited and invalidate the old code.
func TestEmailCodeLocksAndResends(t *testing.T) {
	h := start(t, newDatabase(t))
	recorder := &mail.Recorder{}
	h.service.Mailer = recorder
	team := h.newClient()
	email := "lock@example.test"
	status, body, _ := team.call("POST", "/auth/register", validTeam("Lockers", email))
	expect(t, status, 201, body)
	first := codeFor(t, recorder, email)

	wrong := "000000"
	if first == wrong {
		wrong = "111111"
	}
	for attempt := 1; attempt <= 5; attempt++ {
		status, body, _ = team.call("POST", "/auth/verify-email", map[string]any{"email": email, "code": wrong})
		expect(t, status, 422, body)
		want := "bad_code"
		if attempt == 5 {
			want = "code_locked"
		}
		if body["code"] != want {
			t.Fatalf("attempt %d: expected %s, got %v", attempt, want, body["code"])
		}
	}
	// Even the right code is refused once the code is locked.
	status, body, _ = team.call("POST", "/auth/verify-email", map[string]any{"email": email, "code": first})
	expect(t, status, 422, body)
	if body["code"] != "code_locked" {
		t.Fatalf("a locked code stays locked, got %v", body["code"])
	}

	// A resend right away is ignored (one email a minute), and it looks the same to the caller.
	status, body, _ = team.call("POST", "/auth/resend-code", map[string]any{"email": email})
	expect(t, status, 202, body)
	if recorder.Count(email) != 1 {
		t.Fatalf("a resend inside the cooldown must not send, emails: %d", recorder.Count(email))
	}

	// After the cooldown a new code is sent, the old one stops working, and the new one approves the team.
	ctx := context.Background()
	if _, err := h.storage.Pool.Exec(ctx, `UPDATE email_verifications SET sent_at = now() - interval '2 minutes'`); err != nil {
		t.Fatal(err)
	}
	status, body, _ = team.call("POST", "/auth/resend-code", map[string]any{"email": email})
	expect(t, status, 202, body)
	if recorder.Count(email) != 2 {
		t.Fatalf("expected a second email, got %d", recorder.Count(email))
	}
	second := codeFor(t, recorder, email)
	if second != first {
		status, body, _ = team.call("POST", "/auth/verify-email", map[string]any{"email": email, "code": first})
		expect(t, status, 422, body)
	}
	status, body, _ = team.call("POST", "/auth/verify-email", map[string]any{"email": email, "code": second})
	expect(t, status, 200, body)

	// An unknown email gets the same answer as a real one, and no email goes out.
	status, body, _ = team.call("POST", "/auth/resend-code", map[string]any{"email": "ghost@example.test"})
	expect(t, status, 202, body)
	if recorder.Count("ghost@example.test") != 0 {
		t.Fatal("no email may be sent to an unregistered address")
	}
}

// An expired code is refused, and an organiser can still approve a team by hand (for someone whose email never arrives).
func TestEmailCodeExpiresAndOrganiserOverride(t *testing.T) {
	h := start(t, newDatabase(t))
	recorder := &mail.Recorder{}
	h.service.Mailer = recorder
	team := h.newClient()
	email := "late@example.test"
	status, body, _ := team.call("POST", "/auth/register", validTeam("Latecomers", email))
	expect(t, status, 201, body)
	id := body["id"].(string)
	code := codeFor(t, recorder, email)

	if _, err := h.storage.Pool.Exec(context.Background(), `UPDATE email_verifications SET expires_at = now() - interval '1 minute'`); err != nil {
		t.Fatal(err)
	}
	status, body, _ = team.call("POST", "/auth/verify-email", map[string]any{"email": email, "code": code})
	expect(t, status, 422, body)
	if body["code"] != "bad_code" {
		t.Fatalf("an expired code is a bad code, got %v", body["code"])
	}

	admin := h.loginAdmin()
	status, body, _ = admin.call("POST", "/admin/teams/"+id+"/approve", map[string]any{})
	expect(t, status, 200, body)
	status, body, _ = team.call("POST", "/auth/login", map[string]any{"email": email, "password": "a long enough password"})
	expect(t, status, 200, body)
}
