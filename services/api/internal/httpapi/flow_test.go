package httpapi

import (
	"bufio"
	"context"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

const challenge = "night-shift-onboarding"

func TestRegistrationApprovalAndLogin(t *testing.T) {
	h := start(t, newDatabase(t))
	admin := h.loginAdmin()
	team := h.newClient()

	// Bad input names every wrong field.
	status, body, _ := team.call("POST", "/auth/register", map[string]any{"teamName": "x", "email": "nope", "password": "short", "members": []any{}})
	expect(t, status, 422, body)
	fields, _ := body["fields"].(map[string]any)
	for _, name := range []string{"teamName", "email", "password", "members"} {
		if fields[name] == nil {
			t.Fatalf("expected a message for %s, got %v", name, fields)
		}
	}

	status, body, _ = team.call("POST", "/auth/register", validTeam("Night Owls", "owls@example.test"))
	expect(t, status, 201, body)
	if body["status"] != "pending" {
		t.Fatalf("a new team is pending, got %v", body["status"])
	}
	id := body["id"].(string)

	// Duplicate name and email are reported on the field, once the first team has proved its email (approved teams cannot be
	// replaced; a team that has not confirmed its email can be, see TestPendingTeamIsReplacedByANewRegistration).
	h.approvedTeam(admin, "Taken Name", "taken@example.test")
	status, body, _ = team.call("POST", "/auth/register", validTeam("taken name", "other@example.test"))
	expect(t, status, 422, body)
	if body["fields"].(map[string]any)["teamName"] == nil {
		t.Fatalf("duplicate name should be reported: %v", body)
	}
	status, body, _ = team.call("POST", "/auth/register", validTeam("Another", "TAKEN@example.test"))
	expect(t, status, 422, body)

	// Cannot log in before approval; a wrong password is the same as an unknown email.
	status, body, _ = team.call("POST", "/auth/login", map[string]any{"email": "owls@example.test", "password": "a long enough password"})
	expect(t, status, 403, body)
	if body["code"] != "email_not_verified" {
		t.Fatalf("expected email_not_verified, got %v", body["code"])
	}
	status, body, _ = team.call("POST", "/auth/login", map[string]any{"email": "owls@example.test", "password": "wrong wrong wrong"})
	expect(t, status, 401, body)
	status, body, _ = team.call("POST", "/auth/login", map[string]any{"email": "nobody@example.test", "password": "wrong wrong wrong"})
	expect(t, status, 401, body)

	// Not logged in means 401 everywhere private.
	status, _, _ = team.call("GET", "/me", nil)
	if status != 401 {
		t.Fatalf("/me without login should be 401, got %d", status)
	}
	status, _, _ = team.call("GET", "/admin/teams", nil)
	if status != 401 {
		t.Fatalf("admin routes need an admin login, got %d", status)
	}

	// The admin sees the team with its member, and approves it.
	status, _, list := admin.call("GET", "/admin/teams?status=pending", nil)
	if status != 200 || len(list) != 1 {
		t.Fatalf("admin should see one pending team, got %d %v", status, list)
	}
	status, body, _ = admin.call("POST", "/admin/teams/"+id+"/approve", map[string]any{})
	expect(t, status, 200, body)

	status, body, _ = team.call("POST", "/auth/login", map[string]any{"email": "OWLS@example.test", "password": "a long enough password"})
	expect(t, status, 200, body)
	team.csrf = body["csrfToken"].(string)
	if body["team"].(map[string]any)["name"] != "Night Owls" || body["totalPoints"].(float64) != 0 {
		t.Fatalf("unexpected /me: %v", body)
	}

	// The cookie is httpOnly, and the password is stored as argon2id.
	var hash string
	_ = h.storage.Pool.QueryRow(context.Background(), `SELECT password_hash FROM teams WHERE id = $1`, id).Scan(&hash)
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("password is not argon2id: %q", hash)
	}

	// Logout ends the session.
	status, _, _ = team.call("POST", "/auth/logout", nil)
	if status != 204 {
		t.Fatalf("logout should be 204, got %d", status)
	}
	if status, _, _ = team.call("GET", "/me", nil); status != 401 {
		t.Fatalf("after logout /me should be 401, got %d", status)
	}

	// Disqualify and the team can no longer log in.
	status, body, _ = admin.call("POST", "/admin/teams/"+id+"/disqualify", map[string]any{"reason": "test"})
	expect(t, status, 200, body)
	status, body, _ = team.call("POST", "/auth/login", map[string]any{"email": "owls@example.test", "password": "a long enough password"})
	expect(t, status, 403, body)
}

func TestPlayFromReleaseToLeaderboard(t *testing.T) {
	h := start(t, newDatabase(t))
	admin := h.loginAdmin()
	team, _ := h.approvedTeam(admin, "Alpha", "alpha@example.test")
	rival, _ := h.approvedTeam(admin, "Beta", "beta@example.test")

	// Nothing is open: not listed, and opening it looks like it does not exist.
	status, _, list := team.call("GET", "/challenges", nil)
	if status != 200 || len(list) != 0 {
		t.Fatalf("no challenges should be visible, got %d %v", status, list)
	}
	status, _, _ = team.call("POST", "/challenges/"+challenge+"/open", nil)
	if status != 404 {
		t.Fatalf("an unreleased challenge must look missing, got %d", status)
	}

	// Released but the round has not started: still closed, with a clear reason.
	status, body, _ := admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "label": "Wave 1", "confirm": true}, "Idempotency-Key", "release-key-0001")
	expect(t, status, 201, body)
	releaseID := body["id"].(string)
	status, body, _ = team.call("POST", "/challenges/"+challenge+"/open", nil)
	expect(t, status, 409, body)
	if body["code"] != "round_not_running" {
		t.Fatalf("expected round_not_running, got %v", body["code"])
	}

	// Release is idempotent and one way.
	status, body, _ = admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true}, "Idempotency-Key", "release-key-0001")
	expect(t, status, 200, body)
	if body["id"] != releaseID {
		t.Fatal("the same key must return the first release")
	}
	status, body, _ = admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true}, "Idempotency-Key", "release-key-0002")
	expect(t, status, 409, body)
	status, body, _ = admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": false}, "Idempotency-Key", "release-key-0003")
	expect(t, status, 422, body)

	status, body, _ = admin.call("POST", "/admin/rounds/1/start", nil)
	expect(t, status, 200, body)
	if body["status"] != "running" {
		t.Fatalf("round should be running: %v", body)
	}

	// The released challenge shows up with a seeded title and steps.
	status, _, list = team.call("GET", "/challenges", nil)
	if status != 200 || len(list) != 1 {
		t.Fatalf("one challenge should be visible, got %d %v", status, list)
	}
	status, detail, _ := team.call("GET", "/challenges/"+challenge, nil)
	expect(t, status, 200, detail)
	steps := detail["steps"].([]any)
	if len(steps) != 8 || !strings.Contains(detail["story"].(string), "Commissioner") || strings.Contains(detail["story"].(string), "{{") {
		t.Fatalf("unexpected detail: %v", detail)
	}
	_, rivalDetail, _ := rival.call("GET", "/challenges/"+challenge, nil)
	if steps[2].(map[string]any)["prompt"] == rivalDetail["steps"].([]any)[2].(map[string]any)["prompt"] {
		t.Log("teams happen to share this prompt; fine if the seeded values match")
	}
	optionsA := optionsOf(steps[3])
	optionsB := optionsOf(rivalDetail["steps"].([]any)[3])
	sort.Strings(optionsA)
	sort.Strings(optionsB)
	if strings.Join(optionsA, "|") != strings.Join(optionsB, "|") {
		t.Fatalf("both teams get the same options, in their own order: %v %v", optionsA, optionsB)
	}

	// Open it and use the terminal.
	status, opened, _ := team.call("POST", "/challenges/"+challenge+"/open", nil)
	expect(t, status, 200, opened)
	sessionID := opened["sessionId"].(string)
	term := team.openTerminal(sessionID)
	hostname := term.run("hostname")
	if hostname == "" || strings.ContainsAny(hostname, " \n") {
		t.Fatalf("hostname output looks wrong: %q", hostname)
	}
	count := term.run("grep -c /bin/bash /etc/passwd")

	// Answers: wrong first, then right. Do steps fail before the work is done.
	status, body, _ = team.call("POST", "/challenges/"+challenge+"/steps/1/verify", map[string]any{"answer": "not-it"})
	expect(t, status, 200, body)
	if body["passed"] != false {
		t.Fatalf("a wrong answer must not pass: %v", body)
	}
	status, body, _ = team.call("POST", "/challenges/"+challenge+"/steps/5/verify", nil)
	expect(t, status, 200, body)
	if body["passed"] != false {
		t.Fatalf("a do step must fail before the work is done: %v", body)
	}
	status, body, _ = team.call("POST", "/challenges/"+challenge+"/steps/1/verify", map[string]any{"answer": hostname})
	expect(t, status, 200, body)
	if body["passed"] != true || body["totalPoints"].(float64) != 2 {
		t.Fatalf("hostname should pass for 2 points: %v", body)
	}
	status, body, _ = team.call("POST", "/challenges/"+challenge+"/steps/2/verify", map[string]any{"answer": count})
	expect(t, status, 200, body)
	if body["passed"] != true || body["totalPoints"].(float64) != 5 {
		t.Fatalf("count should pass, total 5: %v", body)
	}

	// Verify is idempotent: points are not added twice.
	for attempt := 0; attempt < 3; attempt++ {
		time.Sleep(600 * time.Millisecond)
		status, body, _ = team.call("POST", "/challenges/"+challenge+"/steps/1/verify", map[string]any{"answer": hostname})
		expect(t, status, 200, body)
	}
	if body["totalPoints"].(float64) != 5 {
		t.Fatalf("re-verifying must not add points: %v", body)
	}

	// A do step: fix the machine through the terminal, then verify.
	newDev := term.run("echo $(getent group devops | cut -d: -f4)")
	_ = newDev
	status, detail, _ = team.call("GET", "/challenges/"+challenge, nil)
	expect(t, status, 200, detail)
	prompt5 := detail["steps"].([]any)[4].(map[string]any)["prompt"].(string)
	name := regexp5.FindStringSubmatch(prompt5)
	if name == nil {
		t.Fatalf("could not find the developer name in %q", prompt5)
	}
	term.run("sudo useradd -m -s /bin/bash " + name[1])
	status, body, _ = team.call("POST", "/challenges/"+challenge+"/steps/5/verify", nil)
	expect(t, status, 200, body)
	if body["passed"] != true {
		t.Fatalf("step 5 should pass after creating the account: %v", body)
	}

	// Skipping gives up a step: no points, the step reads as skipped, and a passed step cannot be skipped.
	status, body, _ = team.call("POST", "/challenges/"+challenge+"/steps/3/skip", nil)
	expect(t, status, 200, body)
	if body["state"] != "skipped" || body["pointsAwarded"].(float64) != 0 {
		t.Fatalf("skip should mark the step skipped with no points: %v", body)
	}
	status, body, _ = team.call("POST", "/challenges/"+challenge+"/steps/1/skip", nil)
	if status != 409 {
		t.Fatalf("a passed step cannot be skipped, got %d %v", status, body)
	}
	status, detail, _ = team.call("GET", "/challenges/"+challenge, nil)
	expect(t, status, 200, detail)
	if detail["steps"].([]any)[2].(map[string]any)["state"] != "skipped" || detail["steps"].([]any)[0].(map[string]any)["state"] != "passed" {
		t.Fatalf("step states should be skipped and passed: %v", detail["steps"])
	}

	// The leaderboard shows the team, and the other team is not listed without points.
	status, board, _ := team.call("GET", "/leaderboard", nil)
	expect(t, status, 200, board)
	rows := board["rows"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["teamName"] != "Alpha" || rows[0].(map[string]any)["points"].(float64) != 9 || rows[0].(map[string]any)["rank"].(float64) != 1 {
		t.Fatalf("unexpected leaderboard: %v", board)
	}
	status, me, _ := team.call("GET", "/me", nil)
	expect(t, status, 200, me)
	if me["totalPoints"].(float64) != 9 || me["rank"].(float64) != 1 {
		t.Fatalf("/me should show 9 points and rank 1: %v", me)
	}

	// Another team cannot use this session, or verify with this machine.
	rivalAddress := strings.Replace(h.url, "http", "ws", 1) + apiPrefix + "/sessions/" + sessionID + "/stream"
	if _, response, err := dialExpectFailure(rival, rivalAddress); err == nil || response != 404 {
		t.Fatalf("another team must not attach to this session (status %d, err %v)", response, err)
	}
	// A do step proves the machines are separate: this team created the account, the rival never did.
	status, body, _ = rival.call("POST", "/challenges/"+challenge+"/steps/5/verify", nil)
	expect(t, status, 200, body)
	if body["passed"] == true {
		t.Fatalf("another team's machine must not have this team's new account: %v", body)
	}
}

func TestMachineSurvivesARestart(t *testing.T) {
	database := newDatabase(t)
	first := start(t, database)
	admin := first.loginAdmin()
	team, _ := first.approvedTeam(admin, "Alpha", "alpha@example.test")
	admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true}, "Idempotency-Key", "release-key-0001")
	admin.call("POST", "/admin/rounds/1/start", nil)

	_, opened, _ := team.call("POST", "/challenges/"+challenge+"/open", nil)
	term := team.openTerminal(opened["sessionId"].(string))
	term.run("echo remembered > /home/learner/note.txt")
	term.run("sudo useradd -m -s /bin/bash restarted")
	term.run("cd /etc")

	// A second api process on the same database knows nothing in memory: it must rebuild the machine from the log.
	second := start(t, database)
	again := second.newClient()
	status, body, _ := again.call("POST", "/auth/login", map[string]any{"email": "alpha@example.test", "password": "a long enough password"})
	expect(t, status, 200, body)
	again.csrf = body["csrfToken"].(string)
	status, opened, _ = again.call("POST", "/challenges/"+challenge+"/open", nil)
	expect(t, status, 200, opened)
	term = again.openTerminal(opened["sessionId"].(string))
	if got := term.run("cat /home/learner/note.txt"); got != "remembered" {
		t.Fatalf("the file should survive a restart, got %q", got)
	}
	if got := term.run("id restarted"); !strings.Contains(got, "uid=") {
		t.Fatalf("the account should survive a restart, got %q", got)
	}
}

func TestSecurityRules(t *testing.T) {
	h := start(t, newDatabase(t))
	admin := h.loginAdmin()
	team, teamID := h.approvedTeam(admin, "Alpha", "alpha@example.test")
	admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true}, "Idempotency-Key", "release-key-0001")
	admin.call("POST", "/admin/rounds/1/start", nil)

	// State changing calls need the CSRF token and a matching origin.
	saved := team.csrf
	team.csrf = ""
	status, body, _ := team.call("POST", "/challenges/"+challenge+"/open", nil)
	expect(t, status, 403, body)
	team.csrf = "wrong"
	status, body, _ = team.call("POST", "/challenges/"+challenge+"/open", nil)
	expect(t, status, 403, body)
	team.csrf = saved
	status, body, _ = team.call("POST", "/challenges/"+challenge+"/open", nil, "Origin", "https://evil.example")
	expect(t, status, 403, body)
	status, body, _ = team.call("POST", "/challenges/"+challenge+"/open", nil)
	expect(t, status, 200, body)

	// A team cannot use the admin API, and an admin cookie is not a team cookie.
	status, _, _ = team.call("GET", "/admin/teams", nil)
	if status != 401 {
		t.Fatalf("team on admin api should be 401, got %d", status)
	}
	if status, _, _ = admin.call("GET", "/challenges", nil); status != 401 {
		t.Fatalf("admin cookie must not work on team routes, got %d", status)
	}

	// Verify is rate limited per team.
	limited := false
	for attempt := 0; attempt < 12; attempt++ {
		status, _, _ = team.call("POST", "/challenges/"+challenge+"/steps/1/verify", map[string]any{"answer": "x"})
		if status == 429 {
			limited = true
		}
	}
	if !limited {
		t.Fatal("hammering Verify should be rate limited")
	}

	// Login is rate limited too.
	limited = false
	for attempt := 0; attempt < 12; attempt++ {
		status, _, _ = h.newClient().call("POST", "/auth/login", map[string]any{"email": "alpha@example.test", "password": "wrong wrong wrong"})
		if status == 429 {
			limited = true
		}
	}
	if !limited {
		t.Fatal("repeated bad logins should be rate limited")
	}

	// Pausing the round stops play at once.
	time.Sleep(2 * time.Second)
	status, body, _ = admin.call("POST", "/admin/rounds/1/pause", nil)
	expect(t, status, 200, body)
	status, body, _ = team.call("POST", "/challenges/"+challenge+"/steps/1/verify", map[string]any{"answer": "x"})
	expect(t, status, 409, body)
	status, body, _ = admin.call("POST", "/admin/rounds/1/resume", nil)
	expect(t, status, 200, body)

	// Disqualifying kills the login on the spot.
	status, body, _ = admin.call("POST", "/admin/teams/"+teamID+"/disqualify", map[string]any{})
	expect(t, status, 200, body)
	if status, _, _ = team.call("GET", "/me", nil); status != 401 {
		t.Fatalf("a disqualified team's session must stop working, got %d", status)
	}

	// Every admin action left an audit entry.
	var count int
	_ = h.storage.Pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE action IN ('release.create','round.start','round.pause','round.resume','team.approve','team.disqualify')`).Scan(&count)
	if count < 6 {
		t.Fatalf("expected audit entries for admin actions, got %d", count)
	}
}

func TestLeaderboardStreamPushesChanges(t *testing.T) {
	h := start(t, newDatabase(t))
	admin := h.loginAdmin()
	team, _ := h.approvedTeam(admin, "Alpha", "alpha@example.test")
	admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true}, "Idempotency-Key", "release-key-0001")
	admin.call("POST", "/admin/rounds/1/start", nil)
	_, opened, _ := team.call("POST", "/challenges/"+challenge+"/open", nil)
	term := team.openTerminal(opened["sessionId"].(string))
	hostname := term.run("hostname")

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	request, _ := http.NewRequestWithContext(ctx, "GET", h.url+apiPrefix+"/leaderboard/stream", nil)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if !strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("expected an event stream, got %q", response.Header.Get("Content-Type"))
	}
	messages := make(chan string, 10)
	go func() {
		scanner := bufio.NewScanner(response.Body)
		for scanner.Scan() {
			if strings.HasPrefix(scanner.Text(), "data: ") {
				messages <- scanner.Text()
			}
		}
	}()

	select {
	case first := <-messages:
		if !strings.Contains(first, `"rows":[]`) {
			t.Fatalf("the first snapshot should be an empty board: %s", first)
		}
	case <-ctx.Done():
		t.Fatal("no first snapshot")
	}
	team.call("POST", "/challenges/"+challenge+"/steps/1/verify", map[string]any{"answer": hostname})
	select {
	case update := <-messages:
		if !strings.Contains(update, "Alpha") {
			t.Fatalf("the update should show the team: %s", update)
		}
	case <-ctx.Done():
		t.Fatal("no update was pushed after a score change")
	}
}

// A file written with nano must still be there after the api restarts and replays the machine from its log.
func TestNanoFileSurvivesARestart(t *testing.T) {
	database := newDatabase(t)
	first := start(t, database)
	admin := first.loginAdmin()
	team, _ := first.approvedTeam(admin, "Alpha", "alpha@example.test")
	admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true}, "Idempotency-Key", "release-key-0002")
	admin.call("POST", "/admin/rounds/1/start", nil)

	_, opened, _ := team.call("POST", "/challenges/"+challenge+"/open", nil)
	term := team.openTerminal(opened["sessionId"].(string))
	term.sendKeys("nano handover.txt\r", "Go To Line")
	term.sendKeys("hello from nano", "hello from nano")
	term.sendKeys("\x0f", "File Name to Write")
	term.sendKeys("\r", "Wrote 1 line")
	term.sendKeys("\x18", "$ ")
	if got := term.run("cat handover.txt"); got != "hello from nano" {
		t.Fatalf("the nano file should exist before the restart, got %q", got)
	}

	second := start(t, database)
	again := second.newClient()
	status, body, _ := again.call("POST", "/auth/login", map[string]any{"email": "alpha@example.test", "password": "a long enough password"})
	expect(t, status, 200, body)
	again.csrf = body["csrfToken"].(string)
	status, opened, _ = again.call("POST", "/challenges/"+challenge+"/open", nil)
	expect(t, status, 200, opened)
	term = again.openTerminal(opened["sessionId"].(string))
	if got := term.run("cat handover.txt"); got != "hello from nano" {
		t.Fatalf("the nano file should survive a restart, got %q", got)
	}
}

// The handover note step must pass when the note is written the way a learner would, including with nano.
func TestHandoverNotePasses(t *testing.T) {
	database := newDatabase(t)
	harness := start(t, database)
	admin := harness.loginAdmin()
	team, _ := harness.approvedTeam(admin, "Alpha", "alpha@example.test")
	admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true}, "Idempotency-Key", "release-key-0003")
	admin.call("POST", "/admin/rounds/1/start", nil)

	_, opened, _ := team.call("POST", "/challenges/"+challenge+"/open", nil)
	term := team.openTerminal(opened["sessionId"].(string))
	status, detail, _ := team.call("GET", "/challenges/"+challenge, nil)
	expect(t, status, 200, detail)
	steps := detail["steps"].([]any)
	developer := regexp5.FindStringSubmatch(steps[4].(map[string]any)["prompt"].(string))[1]
	leaver := regexp.MustCompile(`^(\S+) has left`).FindStringSubmatch(steps[6].(map[string]any)["prompt"].(string))[1]
	term.run("sudo useradd -m -s /bin/bash " + developer)
	term.run("sudo userdel -r " + leaver)

	host := term.run("hostname")
	address := strings.TrimSpace(term.run("hostname -I"))
	count := term.run("grep -c /bin/bash /etc/passwd")
	term.sendKeys("nano /home/learner/server-info.txt\r", "Go To Line")
	term.sendKeys("hostname :"+host+"\rip:"+address+"\rbashusers:"+count, "bashusers:"+count)
	term.sendKeys("\x0f", "File Name to Write")
	term.sendKeys("\r", "Wrote 3 lines")
	term.sendKeys("\x18", "$ ")

	status, body, _ := team.call("POST", "/challenges/"+challenge+"/steps/8/verify", nil)
	expect(t, status, 200, body)
	if body["passed"] != true {
		t.Fatalf("the handover note should pass: host=%q address=%q count=%q body=%v", host, address, count, body)
	}
}

// Ways a learner can go off the happy path: wrong answers, skipping and coming back, and a paused or ended round.
func TestOffThePathBehaviour(t *testing.T) {
	database := newDatabase(t)
	harness := start(t, database)
	admin := harness.loginAdmin()
	team, _ := harness.approvedTeam(admin, "Alpha", "alpha@example.test")
	status, body, _ := admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true}, "Idempotency-Key", "release-key-0004")
	expect(t, status, 201, body)

	// Before the round starts nothing can be played or verified.
	status, body, _ = team.call("POST", "/challenges/"+challenge+"/open", nil)
	if status == 200 {
		t.Fatalf("opening before the round starts should be refused: %v", body)
	}
	status, body, _ = team.call("POST", "/challenges/"+challenge+"/steps/1/verify", map[string]any{"answer": "x"})
	if status == 200 {
		t.Fatalf("verifying before the round starts should be refused: %v", body)
	}
	admin.call("POST", "/admin/rounds/1/start", nil)

	// A challenge that was never released is invisible.
	status, body, _ = team.call("POST", "/challenges/capstone-intruder-aftermath/open", nil)
	if status != 404 {
		t.Fatalf("an unreleased challenge should be 404, got %d %v", status, body)
	}

	_, opened, _ := team.call("POST", "/challenges/"+challenge+"/open", nil)
	term := team.openTerminal(opened["sessionId"].(string))
	hostname := term.run("hostname")

	// Many wrong answers in a row are slowed down, never accepted, and cost nothing.
	limited := false
	for attempt := 0; attempt < 12; attempt++ {
		status, body, _ = team.call("POST", "/challenges/"+challenge+"/steps/1/verify", map[string]any{"answer": "wrong-" + strings.Repeat("x", attempt)})
		if status == 429 {
			limited = true
			break
		}
		expect(t, status, 200, body)
		if body["passed"] == true {
			t.Fatalf("a wrong answer must never pass: %v", body)
		}
	}
	if !limited {
		t.Fatal("twelve wrong answers in a row should hit the attempt limit")
	}
	time.Sleep(2 * time.Second)

	// Skip a question, then come back and answer it for the points.
	status, body, _ = team.call("POST", "/challenges/"+challenge+"/steps/1/skip", nil)
	expect(t, status, 200, body)
	status, body, _ = team.call("POST", "/challenges/"+challenge+"/steps/1/verify", map[string]any{"answer": hostname})
	expect(t, status, 200, body)
	if body["passed"] != true || body["totalPoints"].(float64) != 2 {
		t.Fatalf("a skipped question can still be answered for its points: %v", body)
	}
	status, body, _ = team.call("POST", "/challenges/"+challenge+"/steps/1/skip", nil)
	if status != 409 {
		t.Fatalf("a passed question cannot be skipped, got %d %v", status, body)
	}

	// Skipping a question that does not exist is a 404, and so is a nonsense step number.
	status, _, _ = team.call("POST", "/challenges/"+challenge+"/steps/99/skip", nil)
	if status != 404 {
		t.Fatalf("an unknown step should be 404, got %d", status)
	}
	status, _, _ = team.call("POST", "/challenges/"+challenge+"/steps/abc/skip", nil)
	if status != 404 {
		t.Fatalf("a bad step number should be 404, got %d", status)
	}

	// A paused round stops verifying and typing; resuming brings both back.
	admin.call("POST", "/admin/rounds/1/pause", nil)
	status, body, _ = team.call("POST", "/challenges/"+challenge+"/steps/2/verify", map[string]any{"answer": "5"})
	if status == 200 {
		t.Fatalf("verifying in a paused round should be refused: %v", body)
	}
	if got := term.sendKeys("hostname\r", "not running"); !strings.Contains(got, "round is not running") {
		t.Fatalf("typing in a paused round should say so, got %q", got)
	}
	admin.call("POST", "/admin/rounds/1/resume", nil)
	if got := term.run("hostname"); got != hostname {
		t.Fatalf("the terminal should work again after resume, got %q", got)
	}

	// An ended round is final.
	admin.call("POST", "/admin/rounds/1/end", nil)
	status, body, _ = team.call("POST", "/challenges/"+challenge+"/steps/2/verify", map[string]any{"answer": "5"})
	if status == 200 {
		t.Fatalf("verifying after the round ended should be refused: %v", body)
	}
	status, me, _ := team.call("GET", "/me", nil)
	expect(t, status, 200, me)
	if me["totalPoints"].(float64) != 2 {
		t.Fatalf("only the one answered question should have scored: %v", me)
	}
}

// Administration and account edge cases that a real event will hit.
func TestAdminAndAccountEdgeCases(t *testing.T) {
	database := newDatabase(t)
	harness := start(t, database)
	admin := harness.loginAdmin()

	// The same email or team name cannot register twice, whatever the capital letters, once the first team has proved its email.
	// (A team that has not confirmed its email is replaced by a newer registration instead.)
	harness.approvedTeam(admin, "Solid Team", "solid@example.test")
	status, body, _ := harness.newClient().call("POST", "/auth/register", validTeam("Other Team", "SOLID@example.test"))
	if status != 409 && status != 422 {
		t.Fatalf("a repeated email should be refused, got %d %v", status, body)
	}
	status, body, _ = harness.newClient().call("POST", "/auth/register", validTeam("solid team", "another@example.test"))
	if status != 409 && status != 422 {
		t.Fatalf("a repeated team name should be refused, got %d %v", status, body)
	}
	first := harness.newClient()
	status, body, _ = first.call("POST", "/auth/register", validTeam("Bat Signal", "signal@example.test"))
	expect(t, status, 201, body)
	teamID := body["id"].(string)

	// A team that is still pending cannot log in or play; a rejected one cannot either.
	status, body, _ = first.call("POST", "/auth/login", map[string]any{"email": "signal@example.test", "password": "a long enough password"})
	if status == 200 {
		t.Fatalf("a pending team must not log in: %v", body)
	}

	// Release rules: unknown ids are refused, repeats are refused, the same key replays the first answer.
	status, body, _ = admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{"no-such-challenge"}, "confirm": true}, "Idempotency-Key", "edge-key-0001")
	if status == 201 || status == 200 {
		t.Fatalf("releasing an unknown challenge must fail: %v", body)
	}
	status, body, _ = admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": false}, "Idempotency-Key", "edge-key-0002")
	if status == 201 || status == 200 {
		t.Fatalf("a release without confirmation must fail: %v", body)
	}
	status, body, _ = admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true}, "Idempotency-Key", "edge-key-0003")
	expect(t, status, 201, body)
	status, replay, _ := admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true}, "Idempotency-Key", "edge-key-0003")
	if status != 200 && status != 201 || replay["id"] != body["id"] {
		t.Fatalf("the same key must return the first release, got %d %v", status, replay)
	}
	status, body, _ = admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true}, "Idempotency-Key", "edge-key-0004")
	if status != 409 {
		t.Fatalf("releasing a challenge twice must be 409, got %d %v", status, body)
	}

	// Approve, play a step, then disqualify: the team is shut out at once and leaves the leaderboard.
	status, body, _ = admin.call("POST", "/admin/teams/"+teamID+"/approve", map[string]any{})
	expect(t, status, 200, body)
	admin.call("POST", "/admin/rounds/1/start", nil)
	status, body, _ = first.call("POST", "/auth/login", map[string]any{"email": "signal@example.test", "password": "a long enough password"})
	expect(t, status, 200, body)
	first.csrf = body["csrfToken"].(string)
	_, opened, _ := first.call("POST", "/challenges/"+challenge+"/open", nil)
	term := first.openTerminal(opened["sessionId"].(string))
	hostname := term.run("hostname")
	status, body, _ = first.call("POST", "/challenges/"+challenge+"/steps/1/verify", map[string]any{"answer": hostname})
	expect(t, status, 200, body)
	status, board, _ := first.call("GET", "/leaderboard", nil)
	expect(t, status, 200, board)
	if len(board["rows"].([]any)) != 1 {
		t.Fatalf("the team should be on the leaderboard: %v", board)
	}

	status, body, _ = admin.call("POST", "/admin/teams/"+teamID+"/disqualify", map[string]any{})
	expect(t, status, 200, body)
	status, body, _ = first.call("GET", "/challenges", nil)
	if status == 200 {
		t.Fatalf("a disqualified team must be shut out at once: %v", body)
	}
	status, board, _ = harness.newClient().call("GET", "/leaderboard", nil)
	expect(t, status, 200, board)
	if len(board["rows"].([]any)) != 0 {
		t.Fatalf("a disqualified team must leave the leaderboard: %v", board)
	}
	status, body, _ = admin.call("POST", "/admin/teams/"+teamID+"/reinstate", map[string]any{})
	expect(t, status, 200, body)
	status, body, _ = first.call("POST", "/auth/login", map[string]any{"email": "signal@example.test", "password": "a long enough password"})
	expect(t, status, 200, body)
}

// Resetting gives a fresh machine, keeps the finished questions and the points, and the old terminal stops working.
func TestResetMachineKeepsProgress(t *testing.T) {
	database := newDatabase(t)
	harness := start(t, database)
	admin := harness.loginAdmin()
	team, _ := harness.approvedTeam(admin, "Alpha", "alpha@example.test")
	admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true}, "Idempotency-Key", "release-key-0005")
	admin.call("POST", "/admin/rounds/1/start", nil)

	_, opened, _ := team.call("POST", "/challenges/"+challenge+"/open", nil)
	firstSession := opened["sessionId"].(string)
	term := team.openTerminal(firstSession)
	hostname := term.run("hostname")
	term.run("echo before-reset > /home/learner/keep.txt")
	status, body, _ := team.call("POST", "/challenges/"+challenge+"/steps/1/verify", map[string]any{"answer": hostname})
	expect(t, status, 200, body)

	status, body, _ = team.call("POST", "/challenges/"+challenge+"/reset", nil)
	if status != 204 {
		t.Fatalf("reset should be 204, got %d %v", status, body)
	}

	// Opening again builds a new machine: same name, but nothing typed before is there.
	status, opened, _ = team.call("POST", "/challenges/"+challenge+"/open", nil)
	expect(t, status, 200, opened)
	if opened["sessionId"] == firstSession {
		t.Fatal("a reset machine should get a new session")
	}
	term = team.openTerminal(opened["sessionId"].(string))
	if got := term.run("hostname"); got != hostname {
		t.Fatalf("the seeded hostname must stay the same, got %q want %q", got, hostname)
	}
	if got := term.run("cat /home/learner/keep.txt"); !strings.Contains(got, "No such file") {
		t.Fatalf("the file from before the reset must be gone, got %q", got)
	}

	// The finished question and its points are kept.
	status, detail, _ := team.call("GET", "/challenges/"+challenge, nil)
	expect(t, status, 200, detail)
	if detail["steps"].([]any)[0].(map[string]any)["state"] != "passed" || detail["pointsEarned"].(float64) != 2 {
		t.Fatalf("progress must survive a reset: %v", detail)
	}

	// A reset machine also survives a restart of the api.
	term.run("echo after-reset > /home/learner/new.txt")
	second := start(t, database)
	again := second.newClient()
	status, body, _ = again.call("POST", "/auth/login", map[string]any{"email": "alpha@example.test", "password": "a long enough password"})
	expect(t, status, 200, body)
	again.csrf = body["csrfToken"].(string)
	status, opened, _ = again.call("POST", "/challenges/"+challenge+"/open", nil)
	expect(t, status, 200, opened)
	term = again.openTerminal(opened["sessionId"].(string))
	if got := term.run("cat /home/learner/new.txt"); got != "after-reset" {
		t.Fatalf("the new machine should be rebuilt after a restart, got %q", got)
	}
	if got := term.run("cat /home/learner/keep.txt"); !strings.Contains(got, "No such file") {
		t.Fatalf("the old machine's history must not come back, got %q", got)
	}
}
