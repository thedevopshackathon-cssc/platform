package sim

import (
	"context"
	"strings"
	"testing"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/terminal"
)

// typeKeys sends keystrokes through the line editor and returns what the browser would draw and what reached the simulator.
func typeKeys(t *testing.T, terminalLine *Terminal, keys string) (string, []string) {
	t.Helper()
	delivered := []string{}
	out, err := terminalLine.Handle(context.Background(), []byte(keys), func(data []byte) { delivered = append(delivered, string(data)) })
	if err != nil {
		t.Fatal(err)
	}

	return string(out), delivered
}

func newTerminal(t *testing.T) (*Sim, terminal.Session, *Terminal) {
	t.Helper()
	sim := newSim(t)
	session := start(t, sim, "terminal", 7)

	return sim, session, sim.NewTerminal(session.ID)
}

func TestTerminalEchoesAndRunsALine(t *testing.T) {
	_, _, line := newTerminal(t)
	out, delivered := typeKeys(t, line, "echo hi\r")
	if !strings.Contains(out, "echo hi") || !strings.Contains(out, "\r\nhi\r\n") {
		t.Fatalf("expected the echo and the result with CRLF, got %q", out)
	}
	if len(delivered) != 1 || delivered[0] != "echo hi\n" {
		t.Fatalf("the simulator should get one whole line, got %q", delivered)
	}
}

func TestTerminalEditsTheLine(t *testing.T) {
	_, _, line := newTerminal(t)

	// Backspace, left arrow and insert.
	typeKeys(t, line, "echo helo")
	typeKeys(t, line, "\x1b[D\x1b[D")
	typeKeys(t, line, "l")
	_, delivered := typeKeys(t, line, "\r")
	if delivered[0] != "echo hello\n" {
		t.Fatalf("insert in the middle failed: %q", delivered)
	}

	_, delivered = typeKeys(t, line, "echo abcX\x7f\r")
	if delivered[0] != "echo abc\n" {
		t.Fatalf("backspace failed: %q", delivered)
	}

	// Ctrl+C throws the line away, Ctrl+U clears to the start, Ctrl+W deletes a word.
	out, delivered := typeKeys(t, line, "rm -rf /\x03")
	if len(delivered) != 0 || !strings.Contains(out, "^C") {
		t.Fatalf("Ctrl+C should cancel without running anything: %q %q", out, delivered)
	}
	_, delivered = typeKeys(t, line, "echo one two\x17\r")
	if delivered[0] != "echo one \n" {
		t.Fatalf("Ctrl+W failed: %q", delivered)
	}
	_, delivered = typeKeys(t, line, "garbage\x15echo ok\r")
	if delivered[0] != "echo ok\n" {
		t.Fatalf("Ctrl+U failed: %q", delivered)
	}
}

func TestTerminalHistoryWithArrowsAcrossSplitChunks(t *testing.T) {
	_, _, line := newTerminal(t)
	typeKeys(t, line, "echo first\r")
	typeKeys(t, line, "echo second\r")

	// Up arrow arrives in two pieces.
	typeKeys(t, line, "\x1b")
	typeKeys(t, line, "[A")
	typeKeys(t, line, "\x1b[A")
	_, delivered := typeKeys(t, line, "\r")
	if delivered[0] != "echo first\n" {
		t.Fatalf("two ups should recall the first command, got %q", delivered)
	}
	typeKeys(t, line, "\x1b[A\x1b[B\x1b[B")
	_, delivered = typeKeys(t, line, "echo new\r")
	if delivered[0] != "echo new\n" {
		t.Fatalf("down past the end should restore the empty line: %q", delivered)
	}
}

func TestTerminalTabCompletion(t *testing.T) {
	_, _, line := newTerminal(t)

	// A command name.
	out, _ := typeKeys(t, line, "syst\t")
	if !strings.Contains(out, "systemctl") {
		t.Fatalf("Tab should complete systemctl: %q", out)
	}
	typeKeys(t, line, "\x03")

	// A path: /etc/hos completes to /etc/hosts or /etc/hostname (common prefix), then a unique one.
	typeKeys(t, line, "cat /etc/hostn\t")
	_, delivered := typeKeys(t, line, "\r")
	if delivered[0] != "cat /etc/hostname\n" && delivered[0] != "cat /etc/hostname \n" {
		t.Fatalf("path completion failed: %q", delivered)
	}

	// Two Tabs on an ambiguous prefix list the choices.
	typeKeys(t, line, "ls /etc/s\t")
	out, _ = typeKeys(t, line, "\t")
	if !strings.Contains(out, "ssh") || !strings.Contains(out, "sudoers") {
		t.Fatalf("the second Tab should list the choices: %q", out)
	}
	typeKeys(t, line, "\x03")
}

func TestTerminalPassesKeystrokesStraightToNano(t *testing.T) {
	sim, session, line := newTerminal(t)

	out, delivered := typeKeys(t, line, "nano pad.txt\r")
	if !strings.Contains(out, "GNU nano") || !sim.InEditor(session.ID) {
		t.Fatalf("nano should open: %q", out)
	}
	if len(delivered) != 1 {
		t.Fatalf("expected one delivery, got %q", delivered)
	}

	// Inside nano the keys are not echoed by the line editor and go to the editor as they arrive.
	_, delivered = typeKeys(t, line, "abc\x0f\r\x18")
	if len(delivered) != 1 || delivered[0] != "abc\x0f\r\x18" {
		t.Fatalf("keys should pass through whole: %q", delivered)
	}
	if sim.InEditor(session.ID) {
		t.Fatal("Ctrl+X should have closed the editor")
	}
	typeKeys(t, line, "cat pad.txt\r")
	if content, _ := fileText(t, sim, session, "/home/learner/pad.txt"); content != "abc\n" {
		t.Fatalf("saved content wrong: %q", content)
	}
}

// A reloaded browser page must show whatever the machine is doing, never a blank screen.
func TestReattachShowsNanoOrThePrompt(t *testing.T) {
	sim, session, line := newTerminal(t)

	if first := string(line.Reattach()); !strings.Contains(first, "learner@") {
		t.Fatalf("a fresh attach should show the prompt, got %q", first)
	}

	typeKeys(t, line, "nano again.txt\rtyped before the reload")
	if !sim.InEditor(session.ID) {
		t.Fatal("expected to be inside nano")
	}

	// A new connection gets a new line editor; the machine is still in nano.
	reloaded := sim.NewTerminal(session.ID)
	screen := string(reloaded.Reattach())
	if !strings.Contains(screen, "GNU nano") || !strings.Contains(screen, "typed before the reload") {
		t.Fatalf("a reattach inside nano should redraw the editor, got %q", screen)
	}

	// Leaving nano from the new connection works, and the shell is back.
	out, _ := typeKeys(t, reloaded, "\x18n")
	if sim.InEditor(session.ID) || !strings.Contains(out, "learner@") {
		t.Fatalf("Ctrl+X then N should return to the shell, got %q", out)
	}
}
