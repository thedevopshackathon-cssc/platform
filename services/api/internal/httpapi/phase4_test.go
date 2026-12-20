package httpapi

import (
	"strings"
	"testing"
	"time"
)

func pointsOf(t *testing.T, team *client) float64 {
	t.Helper()
	status, me, _ := team.call("GET", "/me", nil)
	expect(t, status, 200, me)

	return me["totalPoints"].(float64)
}

func boardOf(t *testing.T, viewer *client) []any {
	t.Helper()
	status, board, _ := viewer.call("GET", "/leaderboard", nil)
	expect(t, status, 200, board)

	return board["rows"].([]any)
}

// The first team to finish a challenge gets the bonus, the second does not, and the bonus appears in the totals.
func TestFirstSolverBonusGoesToTheFirstFinisher(t *testing.T) {
	relaxLimits = true
	t.Cleanup(func() { relaxLimits = false })
	database := newDatabase(t)
	harness := start(t, database)
	admin := harness.loginAdmin()
	solution := loadSolution(t, challenge)
	status, body, _ := admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true}, "Idempotency-Key", "release-key-bonus")
	expect(t, status, 201, body)
	admin.call("POST", "/admin/rounds/1/start", nil)

	first := newAPIPlayer(t, harness, admin, challenge, "First", "first@example.test")
	first.perform(solution.Solution)
	second := newAPIPlayer(t, harness, admin, challenge, "Second", "second@example.test")
	second.perform(solution.Solution)

	// 25 points for the steps. The first finisher also gets 20% of 25 = 5, a moment after release.
	if got := pointsOf(t, first.team); got != 30 {
		t.Fatalf("the first team should have 25 + 5 bonus, got %v", got)
	}
	if got := pointsOf(t, second.team); got != 25 {
		t.Fatalf("the second team gets no bonus, got %v", got)
	}
	rows := boardOf(t, harness.newClient())
	if len(rows) == 2 && rows[0].(map[string]any)["university"] != "SLIIT" {
		t.Fatalf("each row should name the leader's university: %v", rows[0])
	}
	if len(rows) != 2 || rows[0].(map[string]any)["teamName"] != "First" || rows[0].(map[string]any)["points"].(float64) != 30 {
		t.Fatalf("the leaderboard should show First on 30 points: %v", rows)
	}

	// Finishing again changes nothing: the bonus is paid once.
	first.verify(8, "")
	if got := pointsOf(t, first.team); got != 30 {
		t.Fatalf("verifying again must not pay the bonus twice, got %v", got)
	}
}

func TestPasswordResetAndChange(t *testing.T) {
	database := newDatabase(t)
	harness := start(t, database)
	admin := harness.loginAdmin()
	team, teamID := harness.approvedTeam(admin, "Alpha", "alpha@example.test")

	// An organiser reset gives a one-time password and signs the team out.
	status, body, _ := admin.call("POST", "/admin/teams/"+teamID+"/reset-password", map[string]any{})
	expect(t, status, 200, body)
	temporary, _ := body["temporaryPassword"].(string)
	if len(temporary) < 12 {
		t.Fatalf("a temporary password should come back: %v", body)
	}
	status, _, _ = team.call("GET", "/me", nil)
	if status != 401 {
		t.Fatalf("the old session must end after a reset, got %d", status)
	}
	again := harness.newClient()
	status, body, _ = again.call("POST", "/auth/login", map[string]any{"email": "alpha@example.test", "password": "a long enough password"})
	if status == 200 {
		t.Fatalf("the old password must stop working: %v", body)
	}
	status, body, _ = again.call("POST", "/auth/login", map[string]any{"email": "alpha@example.test", "password": temporary})
	expect(t, status, 200, body)
	again.csrf = body["csrfToken"].(string)
	status, me, _ := again.call("GET", "/me", nil)
	expect(t, status, 200, me)
	if me["mustChangePassword"] != true || me["loginEmail"] != "alpha@example.test" {
		t.Fatalf("the team must be told to change it, and see its login email: %v", me)
	}

	// Choosing a new password: the wrong current one and a short new one are refused.
	status, body, _ = again.call("POST", "/auth/change-password", map[string]any{"currentPassword": "wrong-one-here", "newPassword": "a brand new password"})
	if status != 422 {
		t.Fatalf("a wrong current password should be 422, got %d %v", status, body)
	}
	status, body, _ = again.call("POST", "/auth/change-password", map[string]any{"currentPassword": temporary, "newPassword": "short"})
	if status != 422 {
		t.Fatalf("a short new password should be 422, got %d %v", status, body)
	}
	status, body, _ = again.call("POST", "/auth/change-password", map[string]any{"currentPassword": temporary, "newPassword": "a brand new password"})
	if status != 204 {
		t.Fatalf("changing the password should be 204, got %d %v", status, body)
	}
	status, me, _ = again.call("GET", "/me", nil)
	expect(t, status, 200, me)
	if me["mustChangePassword"] != false {
		t.Fatalf("the reminder should clear after the change: %v", me)
	}
	final := harness.newClient()
	status, body, _ = final.call("POST", "/auth/login", map[string]any{"email": "alpha@example.test", "password": "a brand new password"})
	expect(t, status, 200, body)

	// A team that does not exist is a 404.
	status, _, _ = admin.call("POST", "/admin/teams/00000000-0000-0000-0000-000000000000/reset-password", map[string]any{})
	if status != 404 {
		t.Fatalf("an unknown team should be 404, got %d", status)
	}
}

func TestAnnouncementsAndCorrectionsAndAudit(t *testing.T) {
	database := newDatabase(t)
	harness := start(t, database)
	admin := harness.loginAdmin()
	team, teamID := harness.approvedTeam(admin, "Alpha", "alpha@example.test")

	// Announcements: an empty one is refused; a real one shows to every team, newest first.
	status, body, _ := admin.call("POST", "/admin/announcements", map[string]any{"body": "   "})
	if status != 422 {
		t.Fatalf("an empty announcement should be 422, got %d %v", status, body)
	}
	status, body, _ = admin.call("POST", "/admin/announcements", map[string]any{"body": "Wave 2 opens in five minutes."})
	expect(t, status, 201, body)
	admin.call("POST", "/admin/announcements", map[string]any{"body": "Lunch is ready."})
	status, _, list := team.call("GET", "/announcements", nil)
	if status != 200 || len(list) != 2 || list[0].(map[string]any)["body"] != "Lunch is ready." {
		t.Fatalf("the team should see both, newest first: %d %v", status, list)
	}
	status, _, adminList := admin.call("GET", "/admin/announcements", nil)
	if status != 200 || len(adminList) != 2 {
		t.Fatalf("the admin should see both too: %d %v", status, adminList)
	}
	status, _, _ = harness.newClient().call("GET", "/announcements", nil)
	if status != 401 {
		t.Fatalf("announcements are for logged in teams, got %d", status)
	}

	// Corrections are new ledger rows with a reason, and they change the total.
	status, body, _ = admin.call("POST", "/admin/score-corrections", map[string]any{"teamId": teamID, "points": 7, "reason": "Judge awarded a manual bonus"})
	expect(t, status, 201, body)
	if got := pointsOf(t, team); got != 7 {
		t.Fatalf("the correction should add 7 points, got %v", got)
	}
	status, body, _ = admin.call("POST", "/admin/score-corrections", map[string]any{"teamId": teamID, "points": -3, "reason": "Shared an answer"})
	expect(t, status, 201, body)
	if got := pointsOf(t, team); got != 4 {
		t.Fatalf("a negative correction should take points off, got %v", got)
	}
	for _, bad := range []map[string]any{
		{"teamId": teamID, "points": 0, "reason": "Nothing changes here"},
		{"teamId": teamID, "points": 5, "reason": "no"},
		{"teamId": teamID, "points": 99999, "reason": "Too many points"},
	} {
		status, body, _ = admin.call("POST", "/admin/score-corrections", bad)
		if status != 422 {
			t.Fatalf("%v should be 422, got %d %v", bad, status, body)
		}
	}
	status, _, _ = admin.call("POST", "/admin/score-corrections", map[string]any{"teamId": "00000000-0000-0000-0000-000000000000", "points": 5, "reason": "Unknown team here"})
	if status != 404 {
		t.Fatalf("an unknown team should be 404, got %d", status)
	}

	// Everything an organiser did is in the audit log, newest first, and teams cannot read it.
	status, _, audit := admin.call("GET", "/admin/audit-log?limit=50", nil)
	if status != 200 {
		t.Fatalf("the audit log should load, got %d", status)
	}
	actions := []string{}
	for _, entry := range audit {
		actions = append(actions, entry.(map[string]any)["action"].(string))
	}
	joined := strings.Join(actions, ",")
	for _, want := range []string{"announcement.create", "score.correction", "team.approve"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("the audit log should list %s, got %s", want, joined)
		}
	}
	status, _, _ = team.call("GET", "/admin/audit-log", nil)
	if status != 401 && status != 403 && status != 404 {
		t.Fatalf("a team must not read the audit log, got %d", status)
	}
}

// While the board is frozen everyone sees the standings from the moment of the freeze, and the admin can reveal them again.
func TestFreezeHidesChangesUntilRevealed(t *testing.T) {
	database := newDatabase(t)
	harness := start(t, database)
	admin := harness.loginAdmin()
	team, teamID := harness.approvedTeam(admin, "Alpha", "alpha@example.test")
	admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true}, "Idempotency-Key", "release-key-freeze")
	admin.call("POST", "/admin/rounds/1/start", nil)

	// Seven points before the freeze.
	status, body, _ := admin.call("POST", "/admin/score-corrections", map[string]any{"teamId": teamID, "points": 7, "reason": "Starting points for the test"})
	expect(t, status, 201, body)
	viewer := harness.newClient()
	rows := boardOf(t, viewer)
	if len(rows) != 1 || rows[0].(map[string]any)["points"].(float64) != 7 {
		t.Fatalf("seven points before the freeze: %v", rows)
	}

	status, body, _ = admin.call("POST", "/admin/rounds/1/freeze", nil)
	expect(t, status, 200, body)
	admin.call("POST", "/admin/score-corrections", map[string]any{"teamId": teamID, "points": 10, "reason": "Scored during the freeze"})
	time.Sleep(1200 * time.Millisecond)
	status, board, _ := viewer.call("GET", "/leaderboard", nil)
	expect(t, status, 200, board)
	if board["frozen"] != true || board["rows"].([]any)[0].(map[string]any)["points"].(float64) != 7 {
		t.Fatalf("a frozen board must keep showing 7 points: %v", board)
	}

	status, body, _ = admin.call("POST", "/admin/rounds/1/unfreeze", nil)
	expect(t, status, 200, body)
	time.Sleep(1200 * time.Millisecond)
	status, board, _ = viewer.call("GET", "/leaderboard", nil)
	expect(t, status, 200, board)
	if board["frozen"] != false || board["rows"].([]any)[0].(map[string]any)["points"].(float64) != 17 {
		t.Fatalf("after the reveal the board must show 17 points: %v", board)
	}
	_ = team
}

// An organiser can give a team fresh machines without touching its points.
func TestAdminResetsMachinesButKeepsPoints(t *testing.T) {
	database := newDatabase(t)
	harness := start(t, database)
	admin := harness.loginAdmin()
	team, teamID := harness.approvedTeam(admin, "Alpha", "alpha@example.test")
	admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true}, "Idempotency-Key", "release-key-adminreset")
	admin.call("POST", "/admin/rounds/1/start", nil)

	_, opened, _ := team.call("POST", "/challenges/"+challenge+"/open", nil)
	term := team.openTerminal(opened["sessionId"].(string))
	hostname := term.run("hostname")
	term.run("echo here > /home/learner/marker.txt")
	status, body, _ := team.call("POST", "/challenges/"+challenge+"/steps/1/verify", map[string]any{"answer": hostname})
	expect(t, status, 200, body)

	status, body, _ = admin.call("POST", "/admin/teams/"+teamID+"/reset-progress", map[string]any{})
	expect(t, status, 200, body)

	status, opened, _ = team.call("POST", "/challenges/"+challenge+"/open", nil)
	expect(t, status, 200, opened)
	term = team.openTerminal(opened["sessionId"].(string))
	if got := term.run("cat /home/learner/marker.txt"); !strings.Contains(got, "No such file") {
		t.Fatalf("the machine should be fresh, got %q", got)
	}
	if got := pointsOf(t, team); got != 2 {
		t.Fatalf("points must stay, got %v", got)
	}
}

// The countdown screen needs the time left. It comes from the start, the round length in config/event.yaml and every pause,
// and it is public, so the leaderboard host can show it.
func TestRoundClockShowsTheEndAndMovesWhilePaused(t *testing.T) {
	database := newDatabase(t)
	harness := start(t, database)
	admin := harness.loginAdmin()
	viewer := harness.newClient()

	roundOf := func() map[string]any {
		status, body, _ := viewer.call("GET", "/event", nil)
		expect(t, status, 200, body)

		return body["rounds"].([]any)[0].(map[string]any)
	}
	instant := func(round map[string]any, key string) time.Time {
		text, _ := round[key].(string)
		moment, err := time.Parse(time.RFC3339Nano, text)
		if err != nil {
			t.Fatalf("%s must be a time, got %v: %v", key, round[key], err)
		}

		return moment
	}

	// Before the start: a planned start, but no end yet.
	before := roundOf()
	if before["endsAt"] != nil {
		t.Fatalf("a round that has not started has no end time: %v", before)
	}
	instant(before, "plannedStartAt")

	status, body, _ := admin.call("POST", "/admin/rounds/1/start", nil)
	expect(t, status, 200, body)
	running := roundOf()
	length := instant(running, "endsAt").Sub(instant(running, "startedAt"))
	if length != time.Duration(3.5*float64(time.Hour)) {
		t.Fatalf("round 1 lasts 3.5 hours in config/event.yaml, the clock says %v", length)
	}

	// A pause: while paused the end keeps moving later, and after the resume it stays where the pause left it.
	status, body, _ = admin.call("POST", "/admin/rounds/1/pause", nil)
	expect(t, status, 200, body)
	time.Sleep(2200 * time.Millisecond)
	paused := roundOf()
	if !instant(paused, "endsAt").After(instant(running, "endsAt").Add(2 * time.Second)) {
		t.Fatalf("a paused round pushes its end later: %v then %v", running["endsAt"], paused["endsAt"])
	}
	status, body, _ = admin.call("POST", "/admin/rounds/1/resume", nil)
	expect(t, status, 200, body)
	resumed := roundOf()
	first := instant(resumed, "endsAt")
	time.Sleep(1100 * time.Millisecond)
	if !instant(roundOf(), "endsAt").Equal(first) {
		t.Fatalf("a running round keeps its end time still")
	}
	if first.Sub(instant(running, "endsAt")) < 2*time.Second {
		t.Fatalf("the two paused seconds must be added to the end: %v", first.Sub(instant(running, "endsAt")))
	}

	status, body, _ = admin.call("POST", "/admin/rounds/1/end", nil)
	expect(t, status, 200, body)
	if roundOf()["endsAt"] != nil {
		t.Fatalf("an ended round has no end time to count down to")
	}
}

// The cooking page: while an organiser has it on, teams see no challenges at all, even the released ones, and cannot open them.
// Turning it off brings everything back as it was.
func TestCookingPageHidesEveryChallengeUntilItIsSwitchedOff(t *testing.T) {
	database := newDatabase(t)
	harness := start(t, database)
	admin := harness.loginAdmin()
	team, _ := harness.approvedTeam(admin, "Alpha", "alpha@example.test")
	admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true}, "Idempotency-Key", "release-key-cooking")
	admin.call("POST", "/admin/rounds/1/start", nil)

	listed := func() int {
		status, body, list := team.call("GET", "/challenges", nil)
		if status != 200 {
			t.Fatalf("listing challenges: %d %v", status, body)
		}

		return len(list)
	}
	if listed() != 1 {
		t.Fatal("the released challenge should be listed before the cooking page is on")
	}

	status, body, _ := admin.call("POST", "/admin/rounds/1/prepare", nil)
	expect(t, status, 200, body)
	if body["preparing"] != true {
		t.Fatalf("the round should report that it is preparing: %v", body)
	}
	if listed() != 0 {
		t.Fatal("no challenge may be listed while the cooking page is on")
	}
	status, _, _ = team.call("GET", "/challenges/"+challenge, nil)
	if status != 404 {
		t.Fatalf("a released challenge must not open while the cooking page is on, got %d", status)
	}
	status, _, _ = team.call("POST", "/challenges/"+challenge+"/open", nil)
	if status != 404 {
		t.Fatalf("opening a machine must be refused while the cooking page is on, got %d", status)
	}
	_, event, _ := team.call("GET", "/event", nil)
	if event["rounds"].([]any)[0].(map[string]any)["preparing"] != true {
		t.Fatalf("the public event data should say preparing: %v", event)
	}

	status, body, _ = admin.call("POST", "/admin/rounds/1/reveal", nil)
	expect(t, status, 200, body)
	if listed() != 1 {
		t.Fatal("everything released should come back when the cooking page is switched off")
	}
	status, _, _ = team.call("POST", "/challenges/"+challenge+"/open", nil)
	if status != 200 {
		t.Fatalf("the challenge should open again, got %d", status)
	}
}

// An organiser can take a released challenge back. Teams stop seeing it, points and progress stay, and releasing it again
// brings it back.
func TestTakeBackHidesAReleasedChallengeAndReleaseBringsItBack(t *testing.T) {
	database := newDatabase(t)
	harness := start(t, database)
	admin := harness.loginAdmin()
	team, _ := harness.approvedTeam(admin, "Alpha", "alpha@example.test")
	admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true}, "Idempotency-Key", "release-key-takeback-1")
	admin.call("POST", "/admin/rounds/1/start", nil)

	// A team earns a point first.
	_, opened, _ := team.call("POST", "/challenges/"+challenge+"/open", nil)
	term := team.openTerminal(opened["sessionId"].(string))
	hostname := term.run("hostname")
	status, body, _ := team.call("POST", "/challenges/"+challenge+"/steps/1/verify", map[string]any{"answer": hostname})
	expect(t, status, 200, body)
	earned := pointsOf(t, team)
	if earned == 0 {
		t.Fatal("the team should have a point")
	}

	// Without confirm nothing happens.
	status, _, _ = admin.call("POST", "/admin/releases/take-back", map[string]any{"round": 1, "challengeIds": []string{challenge}})
	if status != 422 {
		t.Fatalf("taking back without confirm must be refused, got %d", status)
	}

	status, body, _ = admin.call("POST", "/admin/releases/take-back", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true})
	expect(t, status, 200, body)
	if body["takenBack"].(float64) != 1 {
		t.Fatalf("one challenge should be taken back: %v", body)
	}
	_, _, list := team.call("GET", "/challenges", nil)
	if len(list) != 0 {
		t.Fatal("a challenge that was taken back must not be listed")
	}
	status, _, _ = team.call("POST", "/challenges/"+challenge+"/open", nil)
	if status != 404 {
		t.Fatalf("a challenge that was taken back must not open, got %d", status)
	}
	if got := pointsOf(t, team); got != earned {
		t.Fatalf("points must stay after a take back, got %v want %v", got, earned)
	}

	// Taking it back twice is refused, there is nothing left to take back.
	status, _, _ = admin.call("POST", "/admin/releases/take-back", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true})
	if status != 409 {
		t.Fatalf("taking back twice should say conflict, got %d", status)
	}

	// Releasing again brings it back with the progress.
	status, body, _ = admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": []string{challenge}, "confirm": true}, "Idempotency-Key", "release-key-takeback-2")
	expect(t, status, 201, body)
	_, _, list = team.call("GET", "/challenges", nil)
	if len(list) != 1 || list[0].(map[string]any)["stepsPassed"].(float64) != 1 {
		t.Fatalf("the challenge should be back with its progress: %v", list)
	}
}
