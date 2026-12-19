package sim

import (
	"context"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Terminal is the line discipline between a browser terminal (xterm.js) and a session. The browser sends keystrokes; this
// echoes them, edits the line (backspace, arrows, history, Tab), and hands whole lines to the simulator. While nano is
// open it passes keystrokes straight through. Output uses CRLF line ends, as a terminal expects.
type Terminal struct {
	sim       *Sim
	sessionID string
	line      []rune
	pos       int
	history   []string
	historyAt int
	draft     []rune
	escape    []byte
	tabTwice  bool
}

// NewTerminal creates the line editor for a session.
func (sim *Sim) NewTerminal(sessionID string) *Terminal {
	return &Terminal{sim: sim, sessionID: sessionID}
}

// Reattach returns what a freshly connected browser should show: the editor screen when nano is open, otherwise a new
// line and the prompt. The browser keeps no state, so a reload must never leave it blank while the machine is in nano.
func (terminal *Terminal) Reattach() []byte {
	terminal.line, terminal.pos, terminal.escape = nil, 0, nil
	if screen, inEditor := terminal.sim.EditorScreen(terminal.sessionID); inEditor {
		return []byte(crlf(screen))
	}

	return []byte("\r\n" + terminal.sim.Prompt(terminal.sessionID))
}

// Handle processes keystrokes and returns what to draw. before is called with each piece of data right before it is
// delivered to the simulator, so the caller can store it in the command log first.
func (terminal *Terminal) Handle(ctx context.Context, data []byte, before func([]byte)) ([]byte, error) {
	out := strings.Builder{}
	for index := 0; index < len(data); {
		if terminal.sim.InEditor(terminal.sessionID) {
			chunk := data[index:]
			before(chunk)
			result, err := terminal.sim.Input(ctx, terminal.sessionID, chunk)
			if err != nil {
				return nil, err
			}
			out.WriteString(crlf(string(result)))
			terminal.line, terminal.pos = nil, 0

			return []byte(out.String()), nil
		}

		// An escape sequence may arrive in pieces.
		if len(terminal.escape) > 0 || data[index] == 0x1b {
			// A lone Escape followed by an ordinary key (Escape alone, or Alt with a letter) must not swallow that key.
			if len(terminal.escape) == 1 && data[index] != '[' && data[index] != 'O' {
				terminal.escape = nil

				continue
			}
			terminal.escape = append(terminal.escape, data[index])
			index++
			if done, key := escapeKey(terminal.escape); done {
				terminal.escape = nil
				out.WriteString(terminal.special(key))
			}

			continue
		}

		character, size := utf8.DecodeRune(data[index:])
		index += size
		if character == utf8.RuneError && size == 1 {
			continue
		}
		reply, err := terminal.key(ctx, character, before)
		if err != nil {
			return nil, err
		}
		out.WriteString(reply)
	}

	return []byte(out.String()), nil
}

// escapeKey recognises a finished escape sequence. It returns false while more bytes are needed.
func escapeKey(sequence []byte) (bool, string) {
	if len(sequence) < 2 {
		return false, ""
	}
	switch sequence[1] {
	case '[':
		last := sequence[len(sequence)-1]
		if last >= 0x40 && last <= 0x7e && len(sequence) > 2 {
			return true, string(sequence)
		}

		return len(sequence) > 8, string(sequence)
	case 'O':
		if len(sequence) == 3 {
			return true, string(sequence)
		}

		return false, ""
	}

	return true, string(sequence)
}

func crlf(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")

	return strings.ReplaceAll(text, "\n", "\r\n")
}

// redraw repaints the prompt and the line, with the cursor at pos.
func (terminal *Terminal) redraw() string {
	prompt := terminal.sim.Prompt(terminal.sessionID)
	text := "\r\x1b[K" + prompt + string(terminal.line)
	if back := len(terminal.line) - terminal.pos; back > 0 {
		text += "\x1b[" + itoa(back) + "D"
	}

	return text
}

func itoa(number int) string {
	digits := []byte{}
	if number == 0 {
		return "0"
	}
	for ; number > 0; number /= 10 {
		digits = append([]byte{byte('0' + number%10)}, digits...)
	}

	return string(digits)
}

func (terminal *Terminal) special(key string) string {
	switch key {
	case "\x1b[A", "\x1bOA":
		if len(terminal.history) == 0 || terminal.historyAt == 0 {
			return ""
		}
		if terminal.historyAt == len(terminal.history) {
			terminal.draft = append([]rune(nil), terminal.line...)
		}
		terminal.historyAt--
		terminal.line = []rune(terminal.history[terminal.historyAt])
		terminal.pos = len(terminal.line)

		return terminal.redraw()
	case "\x1b[B", "\x1bOB":
		if terminal.historyAt >= len(terminal.history) {
			return ""
		}
		terminal.historyAt++
		if terminal.historyAt == len(terminal.history) {
			terminal.line = terminal.draft
		} else {
			terminal.line = []rune(terminal.history[terminal.historyAt])
		}
		terminal.pos = len(terminal.line)

		return terminal.redraw()
	case "\x1b[C", "\x1bOC":
		if terminal.pos < len(terminal.line) {
			terminal.pos++
			return "\x1b[C"
		}
	case "\x1b[D", "\x1bOD":
		if terminal.pos > 0 {
			terminal.pos--
			return "\x1b[D"
		}
	case "\x1b[H", "\x1b[1~", "\x1bOH":
		terminal.pos = 0
		return terminal.redraw()
	case "\x1b[F", "\x1b[4~", "\x1bOF":
		terminal.pos = len(terminal.line)
		return terminal.redraw()
	case "\x1b[3~":
		if terminal.pos < len(terminal.line) {
			terminal.line = append(terminal.line[:terminal.pos], terminal.line[terminal.pos+1:]...)
			return terminal.redraw()
		}
	}

	return ""
}

// key handles one typed character.
func (terminal *Terminal) key(ctx context.Context, character rune, before func([]byte)) (string, error) {
	if character != '\t' {
		terminal.tabTwice = false
	}
	switch character {
	case '\r', '\n':
		text := string(terminal.line)
		terminal.line, terminal.pos = nil, 0
		terminal.historyAt = len(terminal.history)
		if strings.TrimSpace(text) == "" {
			return "\r\n" + terminal.sim.Prompt(terminal.sessionID), nil
		}
		if len(terminal.history) == 0 || terminal.history[len(terminal.history)-1] != text {
			terminal.history = append(terminal.history, text)
			if len(terminal.history) > 200 {
				terminal.history = terminal.history[1:]
			}
		}
		terminal.historyAt = len(terminal.history)
		payload := []byte(text + "\n")
		before(payload)
		result, err := terminal.sim.Input(ctx, terminal.sessionID, payload)
		if err != nil {
			return "", err
		}

		return "\r\n" + crlf(string(result)), nil
	case 0x7f, 0x08:
		if terminal.pos > 0 {
			terminal.line = append(terminal.line[:terminal.pos-1], terminal.line[terminal.pos:]...)
			terminal.pos--
			return terminal.redraw(), nil
		}
	case 0x03: // Ctrl+C
		terminal.line, terminal.pos = nil, 0
		return "^C\r\n" + terminal.sim.Prompt(terminal.sessionID), nil
	case 0x15: // Ctrl+U
		terminal.line, terminal.pos = terminal.line[terminal.pos:], 0
		return terminal.redraw(), nil
	case 0x0b: // Ctrl+K
		terminal.line = terminal.line[:terminal.pos]
		return terminal.redraw(), nil
	case 0x17: // Ctrl+W
		start := terminal.pos
		for start > 0 && terminal.line[start-1] == ' ' {
			start--
		}
		for start > 0 && terminal.line[start-1] != ' ' {
			start--
		}
		terminal.line = append(terminal.line[:start], terminal.line[terminal.pos:]...)
		terminal.pos = start

		return terminal.redraw(), nil
	case 0x0c: // Ctrl+L
		return "\x1b[2J\x1b[H" + terminal.redraw(), nil
	case 0x01:
		terminal.pos = 0
		return terminal.redraw(), nil
	case 0x05:
		terminal.pos = len(terminal.line)
		return terminal.redraw(), nil
	case '\t':
		return terminal.complete(), nil
	}
	if character < 0x20 {
		return "", nil
	}
	// Invisible characters (zero-width marks, soft hyphens, odd spaces) can sneak in from an input method or a paste. They
	// would silently turn "ls" into a different word, so spaces of any kind become a plain space and the rest are dropped.
	switch {
	case unicode.IsSpace(character):
		character = ' '
	case unicode.Is(unicode.Cf, character) || unicode.IsControl(character) || character == 0x2028 || character == 0x2029:
		return "", nil
	}
	if len(terminal.line) >= 2048 {
		return "", nil
	}
	terminal.line = append(terminal.line[:terminal.pos], append([]rune{character}, terminal.line[terminal.pos:]...)...)
	terminal.pos++
	if terminal.pos == len(terminal.line) {
		return string(character), nil
	}

	return terminal.redraw(), nil
}

// complete handles Tab: command names for the first word, file names for the rest.
func (terminal *Terminal) complete() string {
	before := string(terminal.line[:terminal.pos])
	start := strings.LastIndexAny(before, " \t") + 1
	word := before[start:]
	isCommand := strings.TrimSpace(before[:start]) == "" || strings.HasSuffix(strings.TrimSpace(before[:start]), "sudo")
	matches, directoryWord := terminal.sim.Complete(terminal.sessionID, word, isCommand)
	if len(matches) == 0 {
		return ""
	}

	prefix := commonPrefix(matches)
	if len(prefix) > len(word) {
		insert := []rune(prefix[len(word):])
		if len(matches) == 1 && !strings.HasSuffix(prefix, "/") {
			insert = append(insert, ' ')
		}
		terminal.line = append(terminal.line[:terminal.pos], append(insert, terminal.line[terminal.pos:]...)...)
		terminal.pos += len(insert)
		_ = directoryWord

		return terminal.redraw()
	}
	if len(matches) > 1 {
		if !terminal.tabTwice {
			terminal.tabTwice = true
			return "\a"
		}
		sort.Strings(matches)

		return "\r\n" + strings.Join(matches, "  ") + "\r\n" + terminal.redraw()
	}

	return ""
}

func commonPrefix(items []string) string {
	prefix := items[0]
	for _, item := range items[1:] {
		for !strings.HasPrefix(item, prefix) {
			prefix = prefix[:len(prefix)-1]
		}
	}

	return prefix
}

// Complete lists completions for the word being typed. Commands come from the supported command list, files from the
// machine's filesystem as the learner can see it.
func (sim *Sim) Complete(sessionID string, word string, isCommand bool) ([]string, string) {
	live, err := sim.find(sessionID)
	if err != nil {
		return nil, ""
	}
	live.mu.Lock()
	defer live.mu.Unlock()

	matches := []string{}
	if isCommand && !strings.Contains(word, "/") {
		for name := range builtins {
			if strings.HasPrefix(name, word) && name != ":" {
				matches = append(matches, name)
			}
		}
		sort.Strings(matches)

		return matches, ""
	}

	directoryPart, base := "", word
	if index := strings.LastIndex(word, "/"); index >= 0 {
		directoryPart, base = word[:index+1], word[index+1:]
	}
	directory := live.shell.cwd
	if directoryPart != "" {
		directory = Clean(live.shell.cwd, directoryPart)
	}
	machine := live.machine
	if !machine.access("learner", directory, 5) && !machine.access("learner", directory, 4) {
		return nil, ""
	}
	for _, name := range machine.FS.Children(directory) {
		if !strings.HasPrefix(name, base) || (strings.HasPrefix(name, ".") && !strings.HasPrefix(base, ".")) {
			continue
		}
		full := strings.TrimSuffix(directory, "/") + "/" + name
		suffix := ""
		if node := machine.FS.Get(full); node != nil && node.Dir {
			suffix = "/"
		}
		matches = append(matches, directoryPart+name+suffix)
	}
	sort.Strings(matches)

	return matches, directoryPart
}
