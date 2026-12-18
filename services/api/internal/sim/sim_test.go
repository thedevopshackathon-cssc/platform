package sim

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/terminal"
)

const (
	challengeDir = "../../../../../challenges-private/linux"
	themeFile    = "../../../../themes/gotham/theme.yaml"
	challengeID  = "night-shift-onboarding"
)

// newSim skips the test where the private challenge repository is not checked out.
func newSim(t *testing.T) *Sim {
	t.Helper()
	if _, err := os.Stat(challengeDir); err != nil {
		t.Skip("challenges-private is not checked out next to platform")
	}

	sim, err := New(Config{ChallengeDir: challengeDir, ThemeFile: themeFile})
	if err != nil {
		t.Fatal(err)
	}

	return sim
}

func start(t *testing.T, sim *Sim, team string, seed int64) terminal.Session {
	t.Helper()
	session, err := sim.Start(context.Background(), terminal.StartRequest{TeamID: team, ChallengeID: challengeID, Seed: seed, PackVersion: 1})
	if err != nil {
		t.Fatal(err)
	}

	return session
}

// typed runs one command line and returns its output without the trailing prompt.
func typed(t *testing.T, sim *Sim, session terminal.Session, line string) string {
	t.Helper()
	out, err := sim.Input(context.Background(), session.ID, []byte(line+"\n"))
	if err != nil {
		t.Fatal(err)
	}

	return strings.TrimSuffix(string(out), string(session.Prompt))
}

func verify(t *testing.T, sim *Sim, session terminal.Session, step int, answer string) bool {
	t.Helper()
	var given *string
	if answer != "" {
		given = &answer
	}

	result, err := sim.Verify(context.Background(), session.ID, step, given)
	if err != nil {
		t.Fatal(err)
	}

	return result.Passed
}

// playReference solves the whole challenge using only shell commands for the facts, as a learner would.
func playReference(t *testing.T, sim *Sim, session terminal.Session) {
	t.Helper()
	values := session.SeededValues

	hostname := strings.TrimSpace(typed(t, sim, session, "hostname"))
	count := strings.TrimSpace(typed(t, sim, session, "grep bash /etc/passwd | wc -l"))
	typed(t, sim, session, "getent group devops")
	typed(t, sim, session, "cat /etc/os-release")

	if !verify(t, sim, session, 1, hostname) || !verify(t, sim, session, 2, count) {
		t.Fatal("exploration answers should pass")
	}
	if !verify(t, sim, session, 3, values["devops_a"]) || !verify(t, sim, session, 4, "Ubuntu 22.04") {
		t.Fatal("group and os answers should pass")
	}

	typed(t, sim, session, "sudo useradd -m -s /bin/bash "+values["new_dev"])
	typed(t, sim, session, "sudo usermod -aG sudo "+values["new_dev"])
	typed(t, sim, session, "sudo userdel -r "+values["leaver"])
	newCount := strings.TrimSpace(typed(t, sim, session, "grep -c /bin/bash /etc/passwd"))
	ip := strings.TrimSpace(typed(t, sim, session, "hostname -I"))
	typed(t, sim, session, "echo '"+hostname+" "+ip+" "+newCount+"' > /home/learner/server-info.txt")

	for step := 5; step <= 8; step++ {
		if !verify(t, sim, session, step, "") {
			t.Fatalf("do step %d should pass after the reference fix", step)
		}
	}
}

func TestReferenceSolutionPassesEveryStep(t *testing.T) {
	sim := newSim(t)
	session := start(t, sim, "team-a", 42)

	_, before, _ := sim.Steps(session.ID)
	if before != 0 {
		t.Fatalf("score should start at 0, got %d", before)
	}

	playReference(t, sim, session)

	_, points, _ := sim.Steps(session.ID)
	if points != 25 {
		t.Fatalf("full solve should give 25 points, got %d", points)
	}
}

func TestDoStepsFailAtTheStart(t *testing.T) {
	sim := newSim(t)
	session := start(t, sim, "team-a", 42)

	// Brief section 10: every check must fail on the broken starting state.
	for step := 5; step <= 8; step++ {
		if verify(t, sim, session, step, "") {
			t.Fatalf("do step %d must not pass before the learner does anything", step)
		}
	}
}

func TestSeedingGivesTeamsDifferentMachines(t *testing.T) {
	sim := newSim(t)
	seen := map[string]bool{}

	for seed := int64(1); seed <= 20; seed++ {
		session := start(t, sim, "team-"+string(rune('a'+seed)), seed)
		seen[session.SeededValues["host"]+"/"+session.SeededValues["leaver"]+"/"+session.SeededValues["extra_bash"]] = true
	}

	if len(seen) < 8 {
		t.Fatalf("expected varied machines across 20 seeds, got %d distinct", len(seen))
	}

	// A wrong team's answer must fail: use seed 1's hostname on seed 2's machine.
	first := start(t, sim, "x1", 1)
	second := start(t, sim, "x2", 2)
	if first.SeededValues["host"] != second.SeededValues["host"] && verify(t, sim, second, 1, first.SeededValues["host"]) {
		t.Fatal("another team's hostname must not pass")
	}
}

func TestShortcutsAreRejected(t *testing.T) {
	sim := newSim(t)
	session := start(t, sim, "team-a", 7)
	values := session.SeededValues

	// Adding the user to the root group is not "sudo".
	typed(t, sim, session, "sudo useradd -m -s /bin/bash "+values["new_dev"])
	typed(t, sim, session, "sudo usermod -aG root "+values["new_dev"])
	if verify(t, sim, session, 6, "") {
		t.Fatal("root group must not count as sudo rights")
	}

	// userdel without -r leaves the home folder behind.
	typed(t, sim, session, "sudo userdel "+values["leaver"])
	if verify(t, sim, session, 7, "") {
		t.Fatal("leaving the home folder must fail step 7")
	}

	// Without sudo the account commands are denied, like on a real server.
	denied := typed(t, sim, session, "useradd bob")
	if !strings.Contains(denied, "Permission denied") {
		t.Fatalf("useradd without sudo should be denied, got %q", denied)
	}

	// A redirect into /etc fails even with sudo, because the shell opens the file.
	redirect := typed(t, sim, session, "sudo echo x > /etc/hostname")
	if !strings.Contains(redirect, "Permission denied") {
		t.Fatalf("redirect into /etc should be denied, got %q", redirect)
	}
}

func TestUnsupportedThingsPrintErrors(t *testing.T) {
	sim := newSim(t)
	session := start(t, sim, "team-a", 7)

	for line, want := range map[string]string{
		"frobnicate":            "command not found",
		"grep -z x /etc/passwd": "invalid option",
		"sudo useradd -Z x":     "invalid option",
		"cat /nope":             "No such file or directory",
	} {
		if out := typed(t, sim, session, line); !strings.Contains(out, want) {
			t.Fatalf("%q should print %q, got %q", line, want, out)
		}
	}
}

func TestStartIsIdempotentAndReplayRebuildsTheMachine(t *testing.T) {
	sim := newSim(t)
	session := start(t, sim, "team-a", 99)

	if again := start(t, sim, "team-a", 99); again.ID != session.ID {
		t.Fatal("Start twice for the same team and challenge must return the same session")
	}

	playReference(t, sim, session)

	// Take the log, as the api's command_log would hold it.
	live, _ := sim.find(session.ID)
	log := append([]terminal.LoggedInput(nil), live.log...)
	want := live.machine.PasswdText()

	// A fresh simulator stands in for a restarted server.
	restarted := newSim(t)
	rebuilt, err := restarted.Replay(context.Background(), terminal.StartRequest{TeamID: "team-a", ChallengeID: challengeID, Seed: 99, PackVersion: 1}, log)
	if err != nil {
		t.Fatal(err)
	}

	again, _ := restarted.find(rebuilt.ID)
	if got := again.machine.PasswdText(); got != want {
		t.Fatalf("replay changed the machine:\nwant %q\ngot  %q", want, got)
	}
	for step := 5; step <= 8; step++ {
		if !verify(t, restarted, rebuilt, step, "") {
			t.Fatalf("after replay, step %d should pass again", step)
		}
	}
}

func TestVerifyIsIdempotentAndAwardsOnce(t *testing.T) {
	sim := newSim(t)
	session := start(t, sim, "team-a", 5)
	hostname := strings.TrimSpace(typed(t, sim, session, "hostname"))

	for attempt := 0; attempt < 3; attempt++ {
		if !verify(t, sim, session, 1, hostname) {
			t.Fatal("step 1 should pass every time")
		}
	}

	if _, points, _ := sim.Steps(session.ID); points != 2 {
		t.Fatalf("step 1 is worth 2 points and must be awarded once, got %d", points)
	}
}

// 150 teams solve at once, as in the Round 1 design target. Run with -race to prove the locking is right.
func TestOneHundredFiftyTeamsAtOnce(t *testing.T) {
	sim := newSim(t)

	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)

	const teams = 150
	sessions := make([]terminal.Session, teams)
	started := time.Now()
	for team := 0; team < teams; team++ {
		sessions[team] = start(t, sim, fmt.Sprintf("team-%d", team), int64(1000+team))
	}
	startTime := time.Since(started)

	runtime.GC()
	runtime.ReadMemStats(&after)

	solved := time.Now()
	var group sync.WaitGroup
	for team := 0; team < teams; team++ {
		group.Add(1)
		go func(session terminal.Session) {
			defer group.Done()
			playReference(t, sim, session)
		}(sessions[team])
	}
	group.Wait()

	for _, session := range sessions {
		if _, points, _ := sim.Steps(session.ID); points != 25 {
			t.Fatalf("every team should finish with 25 points, got %d", points)
		}
	}

	t.Logf("start %d sessions: %v (%.2f ms each)", teams, startTime, float64(startTime.Microseconds())/1000/teams)
	t.Logf("memory per live session: %d KB", (after.HeapAlloc-before.HeapAlloc)/1024/teams)
	t.Logf("150 teams each ran about 15 commands and 8 verifies concurrently: %v", time.Since(solved))
}
