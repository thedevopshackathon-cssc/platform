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
	h.service.WaitMail()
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

	// Once verified, the same answer as a wrong code: the endpoint must not confirm that an email is registered.
	status, body, _ = team.call("POST", "/auth/verify-email", map[string]any{"email": email, "code": code})
	expect(t, status, 422, body)
	if body["code"] != "bad_code" {
		t.Fatalf("an approved team must look like any other wrong code, got %v", body["code"])
	}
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
	h.service.WaitMail()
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
	h.service.WaitMail()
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
	h.service.WaitMail()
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
	h.service.WaitMail()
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
	h.service.WaitMail()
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

// Registration rules: it must be open, the team has the right size, everyone has a phone, emails belong to one team only,
// consent is required, and a team that has not confirmed its email never blocks a newer registration.
func teamOf(name string, leaderEmail string, others ...string) map[string]any {
	members := []map[string]any{{"name": "Leader " + name, "email": leaderEmail, "university": "SLIIT", "year": 2, "phone": "0771234567"}}
	for index, email := range others {
		members = append(members, map[string]any{"name": "Mate " + name + string(rune('A'+index)), "email": email, "university": "SLIIT", "year": 3, "phone": "077 765 4321"})
	}

	return map[string]any{"teamName": name, "email": leaderEmail, "password": "a long enough password", "consent": true, "members": members}
}

func TestRegistrationRules(t *testing.T) {
	h := start(t, newDatabase(t))
	h.service.Config.Event.TeamMinSize = 2
	h.service.Config.Event.TeamMaxSize = 3
	team := h.newClient()
	admin := h.loginAdmin()

	// Closed until an organiser opens it.
	status, body, _ := admin.call("POST", "/admin/registration", map[string]any{"open": false})
	expect(t, status, 200, body)
	status, body, _ = team.call("POST", "/auth/register", teamOf("Closed", "c@example.test", "c1@example.test"))
	expect(t, status, 403, body)
	if body["code"] != "registration_closed" {
		t.Fatalf("expected registration_closed, got %v", body["code"])
	}
	status, body, _ = team.call("GET", "/event", nil)
	expect(t, status, 200, body)
	if open := body["registration"].(map[string]any)["open"]; open != false {
		t.Fatalf("the public event must say registration is closed, got %v", open)
	}
	status, body, _ = admin.call("POST", "/admin/registration", map[string]any{"open": true})
	expect(t, status, 200, body)

	// Too few and too many people.
	status, body, _ = team.call("POST", "/auth/register", teamOf("Small", "s@example.test"))
	expect(t, status, 422, body)
	if body["fields"].(map[string]any)["members"] == nil {
		t.Fatalf("a team of one is too small: %v", body)
	}
	status, body, _ = team.call("POST", "/auth/register", teamOf("Big", "b@example.test", "b1@example.test", "b2@example.test", "b3@example.test"))
	expect(t, status, 422, body)

	// A missing or bad phone, a missing consent, and two members with one email.
	bad := teamOf("Bad", "bad@example.test", "bad1@example.test", "bad2@example.test")
	bad["consent"] = false
	bad["members"].([]map[string]any)[1]["phone"] = ""
	bad["members"].([]map[string]any)[2]["email"] = "BAD1@example.test"
	status, body, _ = team.call("POST", "/auth/register", bad)
	expect(t, status, 422, body)
	fields := body["fields"].(map[string]any)
	for _, name := range []string{"consent", "members.1.phone", "members.2.email"} {
		if fields[name] == nil {
			t.Fatalf("expected a message for %s, got %v", name, fields)
		}
	}

	// A good team. The leader's member row always carries the login email, whatever the form said.
	good := teamOf("Good Team", "lead@example.test", "m1@example.test", "m2@example.test")
	good["members"].([]map[string]any)[0]["email"] = "ignored@example.test"
	status, body, _ = team.call("POST", "/auth/register", good)
	expect(t, status, 201, body)
	var leaderRowEmail string
	if err := h.storage.Pool.QueryRow(context.Background(), `SELECT email FROM members WHERE is_leader`).Scan(&leaderRowEmail); err != nil || leaderRowEmail != "lead@example.test" {
		t.Fatalf("the leader's member email must be the login email, got %q (%v)", leaderRowEmail, err)
	}
}

// A person can be on one team only; an approved team cannot be displaced, an unconfirmed one can.
func TestPendingTeamIsReplacedByANewRegistration(t *testing.T) {
	h := start(t, newDatabase(t))
	h.service.Config.Event.TeamMinSize = 2
	team := h.newClient()
	admin := h.loginAdmin()

	// A squatter registers a victim's email and a good team name first.
	status, body, _ := team.call("POST", "/auth/register", teamOf("Night Owls", "victim@example.test", "friend@example.test"))
	expect(t, status, 201, body)
	first := body["id"].(string)

	// The real owner registers the same name and emails: the unconfirmed team is replaced.
	status, body, _ = team.call("POST", "/auth/register", teamOf("night owls", "victim@example.test", "friend@example.test"))
	expect(t, status, 201, body)
	if body["id"] == first {
		t.Fatal("expected a new team")
	}
	var teams int
	if err := h.storage.Pool.QueryRow(context.Background(), `SELECT count(*) FROM teams`).Scan(&teams); err != nil || teams != 1 {
		t.Fatalf("the unconfirmed team must be gone, teams: %d (%v)", teams, err)
	}

	// Once approved, nobody can take the name or any member email, and the field says which email is taken.
	status, body, _ = admin.call("POST", "/admin/teams/"+body["id"].(string)+"/approve", map[string]any{})
	expect(t, status, 200, body)
	status, body, _ = team.call("POST", "/auth/register", teamOf("Intruders", "intruder@example.test", "FRIEND@example.test"))
	expect(t, status, 422, body)
	if body["fields"].(map[string]any)["members.1.email"] == nil {
		t.Fatalf("the taken member email must be reported on its field: %v", body)
	}
	status, body, _ = team.call("POST", "/auth/register", teamOf("NIGHT OWLS", "other@example.test", "o1@example.test"))
	expect(t, status, 422, body)
}

// The event holds a limited number of teams; the one that does not fit cannot be verified, and keeps its code.
func TestTeamLimitStopsVerification(t *testing.T) {
	h := start(t, newDatabase(t))
	h.service.Config.Event.MaxTeams = 1
	recorder := &mail.Recorder{}
	h.service.Mailer = recorder
	admin := h.loginAdmin()
	h.approvedTeam(admin, "First", "first@example.test")

	team := h.newClient()
	status, body, _ := team.call("POST", "/auth/register", validTeam("Second", "second@example.test"))
	expect(t, status, 201, body)
	h.service.WaitMail()
	code := codeFor(t, recorder, "second@example.test")
	status, body, _ = team.call("POST", "/auth/verify-email", map[string]any{"email": "second@example.test", "code": code})
	expect(t, status, 409, body)
	if body["code"] != "event_full" {
		t.Fatalf("expected event_full, got %v", body["code"])
	}
}

// A forgotten password is reset with an emailed code; every old login of the team ends; unregistered emails look the same.
func TestPasswordResetByEmailCode(t *testing.T) {
	h := start(t, newDatabase(t))
	recorder := &mail.Recorder{}
	h.service.Mailer = recorder
	admin := h.loginAdmin()
	team, _ := h.approvedTeam(admin, "Forgetful", "forget@example.test")
	other := h.newClient()

	// A pending or unknown email gets the same answer and no email.
	status, body, _ := other.call("POST", "/auth/forgot-password", map[string]any{"email": "ghost@example.test"})
	expect(t, status, 202, body)
	h.service.WaitMail()
	before := recorder.Count("ghost@example.test")
	if before != 0 {
		t.Fatal("no email to an unknown address")
	}

	status, body, _ = other.call("POST", "/auth/forgot-password", map[string]any{"email": "forget@example.test"})
	expect(t, status, 202, body)
	h.service.WaitMail()
	code := codeFor(t, recorder, "forget@example.test")

	status, body, _ = other.call("POST", "/auth/reset-password", map[string]any{"email": "forget@example.test", "code": "000000", "newPassword": "a brand new password"})
	expect(t, status, 422, body)
	status, body, _ = other.call("POST", "/auth/reset-password", map[string]any{"email": "forget@example.test", "code": code, "newPassword": "short"})
	expect(t, status, 422, body)
	status, body, _ = other.call("POST", "/auth/reset-password", map[string]any{"email": "forget@example.test", "code": code, "newPassword": "a brand new password"})
	expect(t, status, 200, body)

	// The old login ended, the old password is dead, the new one works.
	status, _, _ = team.call("GET", "/me", nil)
	if status != 401 {
		t.Fatalf("the old session must end, got %d", status)
	}
	status, body, _ = other.call("POST", "/auth/login", map[string]any{"email": "forget@example.test", "password": "a long enough password"})
	expect(t, status, 401, body)
	status, body, _ = other.call("POST", "/auth/login", map[string]any{"email": "forget@example.test", "password": "a brand new password"})
	expect(t, status, 200, body)

	// The code was used up.
	status, body, _ = other.call("POST", "/auth/reset-password", map[string]any{"email": "forget@example.test", "code": code, "newPassword": "yet another password"})
	expect(t, status, 422, body)
}

// A leader who mistyped the email is stuck: an organiser corrects it, a new code goes to the right address, and a team that
// should not exist can be deleted while it has no points.
func TestAdminFixesATypoAndDeletesATeam(t *testing.T) {
	h := start(t, newDatabase(t))
	recorder := &mail.Recorder{}
	h.service.Mailer = recorder
	admin := h.loginAdmin()
	team := h.newClient()

	status, body, _ := team.call("POST", "/auth/register", validTeam("Typo Team", "tpyo@example.test"))
	expect(t, status, 201, body)
	id := body["id"].(string)
	h.service.WaitMail()

	status, body, _ = admin.call("PATCH", "/admin/teams/"+id, map[string]any{"teamName": "Typo Team", "email": "typo@example.test"})
	expect(t, status, 200, body)
	h.service.WaitMail()
	code := codeFor(t, recorder, "typo@example.test")
	status, body, _ = team.call("POST", "/auth/verify-email", map[string]any{"email": "typo@example.test", "code": code})
	expect(t, status, 200, body)

	// Member details can be corrected too; a bad phone is refused.
	status, _, list := admin.call("GET", "/admin/teams", nil)
	expect(t, status, 200, nil)
	member := list[0].(map[string]any)["members"].([]any)[0].(map[string]any)
	status, body, _ = admin.call("PATCH", "/admin/teams/"+id, map[string]any{"members": []any{map[string]any{"id": member["id"], "name": "New Name", "email": "ignored@example.test", "university": "SLIIT", "year": 3, "phone": "123"}}})
	expect(t, status, 422, body)
	status, body, _ = admin.call("PATCH", "/admin/teams/"+id, map[string]any{"members": []any{map[string]any{"id": member["id"], "name": "New Name", "email": "ignored@example.test", "university": "SLIIT", "year": 3, "phone": "0711112222"}}})
	expect(t, status, 200, body)
	var leaderEmail, leaderName string
	if err := h.storage.Pool.QueryRow(context.Background(), `SELECT email, name FROM members WHERE team_id = $1 AND is_leader`, id).Scan(&leaderEmail, &leaderName); err != nil || leaderEmail != "typo@example.test" || leaderName != "New Name" {
		t.Fatalf("the leader's member email follows the login email and the name changed, got %q %q (%v)", leaderEmail, leaderName, err)
	}

	status, body, _ = admin.call("DELETE", "/admin/teams/"+id, nil)
	if status != 204 {
		t.Fatalf("delete should answer 204, got %d %v", status, body)
	}
	status, _, list = admin.call("GET", "/admin/teams", nil)
	if status != 200 || len(list) != 0 {
		t.Fatalf("the team must be gone, got %d teams", len(list))
	}
}

// A round freezes the board when only the freeze window is left, and ends by itself when its time is up, with no organiser
// pressing anything; a round an organiser has not started is left alone.
func TestRoundFreezesAndEndsByItself(t *testing.T) {
	h := start(t, newDatabase(t))
	ctx := context.Background()
	h.service.Config.Event.Round1.DurationHours = 1
	h.service.Config.Event.Scoring.LeaderboardFreezeMinutes = 10
	admin := h.loginAdmin()

	state := func() (string, bool) {
		var status string
		var frozen bool
		if err := h.storage.Pool.QueryRow(ctx, `SELECT status, frozen FROM round_state WHERE round = 1`).Scan(&status, &frozen); err != nil {
			t.Fatal(err)
		}
		return status, frozen
	}

	// Not started: nothing happens.
	if err := h.service.TickRounds(ctx); err != nil {
		t.Fatal(err)
	}
	if status, frozen := state(); status != "not_started" || frozen {
		t.Fatalf("an unstarted round must be left alone, got %s frozen=%v", status, frozen)
	}

	status, body, _ := admin.call("POST", "/admin/rounds/1/start", map[string]any{})
	expect(t, status, 200, body)

	// 30 minutes in, 30 left: running, not frozen.
	if _, err := h.storage.Pool.Exec(ctx, `UPDATE round_state SET started_at = now() - interval '30 minutes' WHERE round = 1`); err != nil {
		t.Fatal(err)
	}
	if err := h.service.TickRounds(ctx); err != nil {
		t.Fatal(err)
	}
	if status, frozen := state(); status != "running" || frozen {
		t.Fatalf("expected running and not frozen, got %s frozen=%v", status, frozen)
	}

	// 55 minutes in, 5 left (inside the 10 minute freeze window): frozen, still running.
	if _, err := h.storage.Pool.Exec(ctx, `UPDATE round_state SET started_at = now() - interval '55 minutes' WHERE round = 1`); err != nil {
		t.Fatal(err)
	}
	if err := h.service.TickRounds(ctx); err != nil {
		t.Fatal(err)
	}
	if status, frozen := state(); status != "running" || !frozen {
		t.Fatalf("expected running and frozen, got %s frozen=%v", status, frozen)
	}

	// An organiser unfreezes: the next tick does not freeze it again.
	status, body, _ = admin.call("POST", "/admin/rounds/1/unfreeze", map[string]any{})
	expect(t, status, 200, body)
	if err := h.service.TickRounds(ctx); err != nil {
		t.Fatal(err)
	}
	if _, frozen := state(); frozen {
		t.Fatal("an organiser's unfreeze must stand")
	}

	// 61 minutes in: the round ends by itself, and the action is in the audit log with no admin.
	if _, err := h.storage.Pool.Exec(ctx, `UPDATE round_state SET started_at = now() - interval '61 minutes' WHERE round = 1`); err != nil {
		t.Fatal(err)
	}
	if err := h.service.TickRounds(ctx); err != nil {
		t.Fatal(err)
	}
	if status, _ := state(); status != "ended" {
		t.Fatalf("expected ended, got %s", status)
	}
	var systemEntries int
	if err := h.storage.Pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = 'round.end' AND admin_id IS NULL`).Scan(&systemEntries); err != nil || systemEntries != 1 {
		t.Fatalf("the automatic end must be logged without an admin, got %d (%v)", systemEntries, err)
	}
}

// An organiser can put an ended round back to "not started" to rehearse it again. The clock, the freeze and the waiting scene
// are cleared; teams and the score ledger are not touched, and the round can be started once more.
func TestResetRoundPutsItBackToNotStarted(t *testing.T) {
	h := start(t, newDatabase(t))
	ctx := context.Background()
	admin := h.loginAdmin()
	h.approvedTeam(admin, "Keeps", "keeps@example.test")

	status, body, _ := admin.call("POST", "/admin/rounds/1/start", map[string]any{})
	expect(t, status, 200, body)
	status, body, _ = admin.call("POST", "/admin/rounds/1/freeze", map[string]any{})
	expect(t, status, 200, body)
	status, body, _ = admin.call("POST", "/admin/rounds/1/prepare", map[string]any{})
	expect(t, status, 200, body)
	status, body, _ = admin.call("POST", "/admin/rounds/1/end", map[string]any{})
	expect(t, status, 200, body)

	// An ended round cannot be started: this is why reset exists.
	status, body, _ = admin.call("POST", "/admin/rounds/1/start", map[string]any{})
	expect(t, status, 409, body)

	status, body, _ = admin.call("POST", "/admin/rounds/1/reset", map[string]any{})
	expect(t, status, 200, body)

	var roundStatus string
	var frozen, preparing, clockCleared bool
	if err := h.storage.Pool.QueryRow(ctx, `SELECT status, frozen, preparing, started_at IS NULL AND ended_at IS NULL FROM round_state WHERE round = 1`).Scan(&roundStatus, &frozen, &preparing, &clockCleared); err != nil {
		t.Fatal(err)
	}
	if roundStatus != "not_started" || frozen || preparing || !clockCleared {
		t.Fatalf("reset must clear the status, freeze, waiting scene and clock, got %s frozen=%v preparing=%v clockCleared=%v", roundStatus, frozen, preparing, clockCleared)
	}

	// Round 2 is not affected by resetting round 1.
	var otherStatus string
	if err := h.storage.Pool.QueryRow(ctx, `SELECT status FROM round_state WHERE round = 2`).Scan(&otherStatus); err != nil || otherStatus != "not_started" {
		t.Fatalf("round 2 must be untouched, got %q (%v)", otherStatus, err)
	}

	// The team is still there, and the round can run again.
	var teams int
	if err := h.storage.Pool.QueryRow(ctx, `SELECT count(*) FROM teams WHERE name = 'Keeps'`).Scan(&teams); err != nil || teams != 1 {
		t.Fatalf("reset must keep teams, got %d (%v)", teams, err)
	}
	status, body, _ = admin.call("POST", "/admin/rounds/1/start", map[string]any{})
	expect(t, status, 200, body)

	// The reset is in the audit log with the admin who did it.
	var logged int
	if err := h.storage.Pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = 'round.reset' AND admin_id IS NOT NULL`).Scan(&logged); err != nil || logged != 1 {
		t.Fatalf("the reset must be logged with the admin, got %d (%v)", logged, err)
	}
}

// Once a round has ended a team sees no challenges and can do nothing in one: the list is empty, a challenge page is not found,
// and opening, checking, skipping and typing are all refused.
func TestEndedRoundShowsNoChallengesAndAllowsNoPlay(t *testing.T) {
	h := start(t, newDatabase(t))
	admin := h.loginAdmin()
	team, _ := h.approvedTeam(admin, "Late", "late@example.test")

	status, body, _ := admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true}, "Idempotency-Key", "ended-release-01")
	expect(t, status, 201, body)
	status, body, _ = admin.call("POST", "/admin/rounds/1/start", nil)
	expect(t, status, 200, body)

	// While the round runs the team sees the challenge and can open it.
	status, _, list := team.call("GET", "/challenges", nil)
	if status != 200 || len(list) != 1 {
		t.Fatalf("the running round must list its challenge, got %d with %d", status, len(list))
	}
	status, body, _ = team.call("POST", "/challenges/"+challenge+"/open", nil)
	expect(t, status, 200, body)

	status, body, _ = admin.call("POST", "/admin/rounds/1/end", nil)
	expect(t, status, 200, body)

	// Ended: nothing is listed, the page is not found, and every action is refused.
	status, _, list = team.call("GET", "/challenges", nil)
	if status != 200 || len(list) != 0 {
		t.Fatalf("an ended round must list no challenges, got %d with %d", status, len(list))
	}
	status, body, _ = team.call("GET", "/challenges/"+challenge, nil)
	expect(t, status, 404, body)
	for _, path := range []string{
		"/challenges/" + challenge + "/open",
		"/challenges/" + challenge + "/steps/1/verify",
		"/challenges/" + challenge + "/steps/1/skip",
		"/challenges/" + challenge + "/reset",
	} {
		status, body, _ = team.call("POST", path, map[string]any{})
		if status == 200 || status == 201 {
			t.Fatalf("%s must be refused after the round has ended, got %d %v", path, status, body)
		}
	}

	// The round state says "ended", which is what the portal reads to show its message.
	status, body, _ = team.call("GET", "/event", nil)
	expect(t, status, 200, body)
	rounds, _ := body["rounds"].([]any)
	ended := false
	for _, item := range rounds {
		if round, ok := item.(map[string]any); ok && round["round"] == float64(1) {
			ended = round["status"] == "ended"
		}
	}
	if !ended {
		t.Fatalf("the event must report round 1 as ended, got %v", body["rounds"])
	}
}

// Two people on one team: the first to open a question drives it, the other is told to wait and cannot type, check, skip or
// reset, and gets it when the driver leaves.
func TestOnePersonDrivesAQuestion(t *testing.T) {
	h := start(t, newDatabase(t))
	admin := h.loginAdmin()
	alice, _ := h.approvedTeam(admin, "Pair", "pair@example.test")
	bob := h.newClient()
	status, body, _ := bob.call("POST", "/auth/login", map[string]any{"email": "pair@example.test", "password": "a long enough password"})
	expect(t, status, 200, body)
	bob.csrf, _ = body["csrfToken"].(string)

	status, body, _ = admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true}, "Idempotency-Key", "driver-release-01")
	expect(t, status, 201, body)
	status, body, _ = admin.call("POST", "/admin/rounds/1/start", nil)
	expect(t, status, 200, body)

	// Alice opens it first and drives; bob is turned away with the plain message.
	status, body, _ = alice.call("POST", "/challenges/"+challenge+"/open", nil)
	expect(t, status, 200, body)
	status, body, _ = bob.call("POST", "/challenges/"+challenge+"/open", nil)
	expect(t, status, 423, body)
	if body["code"] != "challenge_busy" {
		t.Fatalf("expected challenge_busy, got %v", body["code"])
	}

	// The list shows it as in use for bob, and not for alice.
	inUse := func(c *client) bool {
		_, _, list := c.call("GET", "/challenges", nil)
		for _, item := range list {
			if entry := item.(map[string]any); entry["id"] == challenge {
				return entry["inUse"] == true
			}
		}
		t.Fatal("challenge missing from the list")
		return false
	}
	if !inUse(bob) || inUse(alice) {
		t.Fatal("the question must show as in use for bob only")
	}

	// Bob waits; he cannot take over a driver who is right there; none of his buttons work.
	status, body, _ = bob.call("POST", "/challenges/"+challenge+"/lock", map[string]any{})
	expect(t, status, 200, body)
	if body["driver"] != false || body["canTakeOver"] != false {
		t.Fatalf("bob must wait, got %v", body)
	}
	status, body, _ = bob.call("POST", "/challenges/"+challenge+"/lock", map[string]any{"takeOver": true})
	expect(t, status, 200, body)
	if body["driver"] != false {
		t.Fatal("a driver with an open page cannot be taken over")
	}
	for _, call := range []struct{ path, name string }{
		{"/challenges/" + challenge + "/steps/1/verify", "check"},
		{"/challenges/" + challenge + "/steps/1/skip", "skip"},
		{"/challenges/" + challenge + "/reset", "reset"},
	} {
		status, body, _ = bob.call("POST", call.path, map[string]any{})
		if status != 423 {
			t.Fatalf("bob's %s must be refused with 423, got %d %v", call.name, status, body)
		}
	}
	// Alice's own check goes through (she may get "not yet", but not "busy").
	status, body, _ = alice.call("POST", "/challenges/"+challenge+"/steps/1/verify", map[string]any{})
	if status == 423 {
		t.Fatalf("the driver must not be refused: %v", body)
	}

	// She leaves; bob gets it, and now alice is the one who waits.
	status, _, _ = alice.call("POST", "/challenges/"+challenge+"/lock/release", map[string]any{})
	if status != 204 {
		t.Fatalf("release should answer 204, got %d", status)
	}
	status, body, _ = bob.call("POST", "/challenges/"+challenge+"/open", nil)
	expect(t, status, 200, body)
	status, body, _ = alice.call("POST", "/challenges/"+challenge+"/open", nil)
	expect(t, status, 423, body)

}
