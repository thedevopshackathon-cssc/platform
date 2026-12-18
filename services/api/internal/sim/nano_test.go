package sim

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/terminal"
)

var ansiPattern = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// send types raw bytes and returns the output without terminal escape codes.
func send(t *testing.T, sim *Sim, session terminal.Session, data string) string {
	t.Helper()
	out, err := sim.Input(context.Background(), session.ID, []byte(data))
	if err != nil {
		t.Fatal(err)
	}

	return ansiPattern.ReplaceAllString(string(out), "")
}

func fileText(t *testing.T, sim *Sim, session terminal.Session, path string) (string, bool) {
	t.Helper()
	live, _ := sim.find(session.ID)
	return live.machine.ReadFile(path)
}

func TestNanoCreatesAndSavesAFile(t *testing.T) {
	sim := newSim(t)
	session := start(t, sim, "nano-1", 7)

	screen := send(t, sim, session, "nano notes.txt\n")
	if !strings.Contains(screen, "GNU nano 6.2") || !strings.Contains(screen, "[ New File ]") || !strings.Contains(screen, "^X Exit") {
		t.Fatalf("expected the nano screen, got %q", screen)
	}
	if !sim.InEditor(session.ID) {
		t.Fatal("session should be inside the editor")
	}

	screen = send(t, sim, session, "hello world\rsecond line")
	if !strings.Contains(screen, "Modified") || !strings.Contains(screen, "second line") {
		t.Fatalf("typing should show Modified and the text, got %q", screen)
	}

	screen = send(t, sim, session, "\x0f")
	if !strings.Contains(screen, "File Name to Write: notes.txt") {
		t.Fatalf("Ctrl+O should offer the file name, got %q", screen)
	}
	if screen = send(t, sim, session, "\r"); !strings.Contains(screen, "[ Wrote 2 lines ]") {
		t.Fatalf("expected the wrote message, got %q", screen)
	}

	out := send(t, sim, session, "\x18")
	if sim.InEditor(session.ID) || !strings.Contains(out, "learner@") {
		t.Fatalf("Ctrl+X on a saved file should return to the shell, got %q", out)
	}
	if content, _ := fileText(t, sim, session, "/home/learner/notes.txt"); content != "hello world\nsecond line\n" {
		t.Fatalf("saved content wrong: %q", content)
	}
	if shown := send(t, sim, session, "cat notes.txt\n"); !strings.Contains(shown, "hello world\nsecond line") {
		t.Fatalf("cat should show the file, got %q", shown)
	}
}

func TestNanoExitQuestions(t *testing.T) {
	sim := newSim(t)
	session := start(t, sim, "nano-2", 7)

	// Discard with N.
	send(t, sim, session, "nano scratch.txt\nunsaved")
	if screen := send(t, sim, session, "\x18"); !strings.Contains(screen, "Save modified buffer?") {
		t.Fatalf("expected the save question, got %q", screen)
	}
	if screen := send(t, sim, session, "\x03"); !strings.Contains(screen, "[ Cancelled ]") || !sim.InEditor(session.ID) {
		t.Fatalf("Ctrl+C should cancel and stay in the editor, got %q", screen)
	}
	send(t, sim, session, "\x18n")
	if sim.InEditor(session.ID) {
		t.Fatal("N should leave the editor")
	}
	if _, found := fileText(t, sim, session, "/home/learner/scratch.txt"); found {
		t.Fatal("N must discard the changes")
	}

	// Save with Y then Enter, in one chunk with the next shell command.
	out := send(t, sim, session, "nano kept.txt\nkeep me\x18y\rcat kept.txt\n")
	if !strings.Contains(out, "keep me") || sim.InEditor(session.ID) {
		t.Fatalf("Y then Enter should save and exit, and the next command should run: %q", out)
	}
}

func TestNanoCutPasteSearchAndGoToLine(t *testing.T) {
	sim := newSim(t)
	session := start(t, sim, "nano-3", 7)
	send(t, sim, session, "printf 'one\\ntwo\\nthree\\nfour\\n' > list.txt\n")

	// Cut line one, move down, paste: the order becomes two, one, three, four.
	send(t, sim, session, "nano list.txt\n\x0b\x1b[B\x15\x0f\r\x18")
	if content, _ := fileText(t, sim, session, "/home/learner/list.txt"); content != "two\none\nthree\nfour\n" {
		t.Fatalf("cut and paste wrong: %q", content)
	}

	// Search for "thr", insert X there.
	send(t, sim, session, "nano list.txt\n\x17thr\rX\x0f\r\x18")
	if content, _ := fileText(t, sim, session, "/home/learner/list.txt"); content != "two\none\nXthree\nfour\n" {
		t.Fatalf("search wrong: %q", content)
	}

	// Go to line 4 column 2 and add a letter.
	send(t, sim, session, "nano list.txt\n\x1f4,2\rZ\x0f\r\x18")
	if content, _ := fileText(t, sim, session, "/home/learner/list.txt"); !strings.Contains(content, "fZour") {
		t.Fatalf("go to line wrong: %q", content)
	}

	if screen := send(t, sim, session, "nano list.txt\n\x17nothing-here\r"); !strings.Contains(screen, "\"nothing-here\" not found") {
		t.Fatalf("expected a not found message, got %q", screen)
	}
	send(t, sim, session, "\x18")
}

func TestNanoNeedsPermissionToSaveSystemFiles(t *testing.T) {
	sim := newSim(t)
	session := start(t, sim, "nano-4", 7)

	send(t, sim, session, "nano /etc/hosts\nx")
	if screen := send(t, sim, session, "\x0f\r"); !strings.Contains(screen, "Permission denied") {
		t.Fatalf("saving /etc/hosts as learner should be denied, got %q", screen)
	}
	send(t, sim, session, "\x18n")

	send(t, sim, session, "sudo nano /etc/hosts\n10.0.0.9 extra.example\x0f\r\x18")
	if content, _ := fileText(t, sim, session, "/etc/hosts"); !strings.Contains(content, "10.0.0.9 extra.example") {
		t.Fatalf("sudo nano should save to /etc/hosts, got %q", content)
	}
	if mode := send(t, sim, session, "ls -l /etc/hosts\n"); !strings.Contains(mode, "-rw-r--r-- 1 root") {
		t.Fatalf("saving must keep the owner and mode, got %q", mode)
	}
}

func TestNanoArrowKeysSplitAcrossChunksAndOtherEditors(t *testing.T) {
	sim := newSim(t)
	session := start(t, sim, "nano-5", 7)
	send(t, sim, session, "printf 'ab\\ncd\\n' > arrows.txt\n")

	// The escape sequence for Down arrives in two pieces, as it can over a network.
	send(t, sim, session, "nano arrows.txt\n\x1b")
	send(t, sim, session, "[B")
	send(t, sim, session, "Q\x0f\r\x18")
	if content, _ := fileText(t, sim, session, "/home/learner/arrows.txt"); content != "ab\nQcd\n" {
		t.Fatalf("arrow keys wrong: %q", content)
	}

	if out := send(t, sim, session, "vim arrows.txt\n"); !strings.Contains(out, "Use nano") {
		t.Fatalf("vim should point at nano, got %q", out)
	}
	if out := send(t, sim, session, "echo hi | nano\n"); !strings.Contains(out, "Too many errors from stdin") {
		t.Fatalf("nano with piped input should refuse, got %q", out)
	}
}

func TestNanoSessionsReplay(t *testing.T) {
	sim := newSim(t)
	session := start(t, sim, "nano-6", 7)
	send(t, sim, session, "nano replay.txt\nfrom the editor\x0f\r\x18")
	live, _ := sim.find(session.ID)
	log := append([]terminal.LoggedInput(nil), live.log...)

	again := newSim(t)
	rebuilt, err := again.Replay(context.Background(), terminal.StartRequest{TeamID: "nano-6", ChallengeID: challengeID, Seed: 7, PackVersion: 1}, log)
	if err != nil {
		t.Fatal(err)
	}
	if content, _ := fileText(t, again, rebuilt, "/home/learner/replay.txt"); content != "from the editor\n" {
		t.Fatalf("replay should rebuild the saved file, got %q", content)
	}
}

// Fix challenge 5 with nano instead of sed: add the missing semicolon, as a learner would.
func TestNanoFixesTheNginxSyntaxError(t *testing.T) {
	sim := newSim(t)
	session, err := sim.Start(context.Background(), terminal.StartRequest{TeamID: "nano-7", ChallengeID: "web-server-wont-start", Seed: 3, PackVersion: 1})
	if err != nil {
		t.Fatal(err)
	}
	conf := "/etc/nginx/conf.d/" + session.SeededValues["app_conf"] + ".conf"

	if out := send(t, sim, session, "sudo nginx -t\n"); !strings.Contains(out, "not terminated by") {
		t.Fatalf("starting state should fail nginx -t, got %q", out)
	}
	// Down to the "listen" line, End, type the semicolon, save, exit.
	send(t, sim, session, "sudo nano "+conf+"\n\x1b[B\x1b[F;\x0f\r\x18")
	if out := send(t, sim, session, "sudo nginx -t\n"); !strings.Contains(out, "test is successful") {
		t.Fatalf("after fixing with nano nginx -t should pass, got %q", out)
	}
	result, err := sim.Verify(context.Background(), session.ID, 4, nil)
	if err != nil || !result.Passed {
		t.Fatalf("step 4 should pass after the nano fix: %+v %v", result, err)
	}
}
