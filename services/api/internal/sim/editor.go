package sim

import (
	"fmt"
	"strings"
)

// Editor is a nano look-alike. While it is open, terminal input is raw keystrokes and output is a full screen.
type Editor struct {
	machine  *Machine
	user     string
	path     string // absolute path, empty for a new unnamed buffer
	lines    [][]rune
	row, col int
	top      int
	modified bool
	message  string
	cutLines [][]rune
	lastCut  bool
	prompt   *editorPrompt
	pending  []byte
	cursorOK bool
}

type editorPrompt struct {
	kind string // writeout, exitsave, exitname, search, goto
	text []rune
}

const (
	screenRows = 30
	screenCols = 120
	textRows   = 26
)

// OpenEditor prepares an editor for a file. A message is returned instead when the editor cannot start.
func OpenEditor(machine *Machine, user string, cwd string, name string) (*Editor, string) {
	editor := &Editor{machine: machine, user: user, lines: [][]rune{{}}}
	if name == "" {
		editor.message = "[ New Buffer ]"
		return editor, ""
	}
	editor.path = Clean(cwd, name)
	node := machine.FS.Get(editor.path)
	switch {
	case node == nil:
		editor.message = "[ New File ]"
	case node.Dir:
		return nil, fmt.Sprintf("Error reading %s: Is a directory\n", name)
	case !machine.access(user, editor.path, 4):
		editor.message = fmt.Sprintf("[ Error reading %s: Permission denied ]", name)
	default:
		content := node.Content
		if content != "" {
			editor.lines = nil
			for _, line := range strings.Split(strings.TrimSuffix(content, "\n"), "\n") {
				editor.lines = append(editor.lines, []rune(line))
			}
		}
		editor.message = fmt.Sprintf("[ Read %d lines ]", len(editor.lines))
		if len(editor.lines) == 1 {
			editor.message = "[ Read 1 line ]"
		}
	}

	return editor, ""
}

// Enter returns the output that switches to the editor screen.
func (editor *Editor) Enter() string { return "\x1b[?1049h" + editor.render() }

// Redraw returns the whole editor screen again, for a browser that reconnected.
func (editor *Editor) Redraw() string { return editor.Enter() }

// Exit returns the output that leaves the editor screen.
func (editor *Editor) Exit() string { return "\x1b[?1049l" }

// Feed processes keystrokes. It returns the screen output, how many input bytes were used, and whether the editor closed.
func (editor *Editor) Feed(data []byte) (string, int, bool) {
	pendingLength := len(editor.pending)
	input := append(append([]byte(nil), editor.pending...), data...)
	editor.pending = nil
	used := 0
	done := false
	editor.message = ""

	for used < len(input) && !done {
		key, size, complete := nextKey(input[used:])
		if !complete {
			editor.pending = append([]byte(nil), input[used:]...)
			used = len(input)
			break
		}
		used += size
		done = editor.handle(key)
	}
	// Bytes held back for an unfinished escape sequence count as used; bytes after a close belong to the shell.
	consumed := max(0, min(len(data), used-pendingLength))
	if done {
		return "", consumed, true
	}

	return editor.render(), consumed, false
}

// nextKey reads one key from the front of the input. complete is false when an escape sequence is cut short.
func nextKey(input []byte) (string, int, bool) {
	first := input[0]
	if first != 0x1b {
		if first >= 0xc0 { // UTF-8 start byte: take the whole character
			size := 2
			if first >= 0xe0 {
				size = 3
			}
			if first >= 0xf0 {
				size = 4
			}
			if len(input) < size {
				return "", 0, false
			}

			return string(input[:size]), size, true
		}

		return string(input[:1]), 1, true
	}
	if len(input) == 1 {
		return "", 0, false
	}
	switch input[1] {
	case '[':
		for index := 2; index < len(input); index++ {
			if input[index] >= 0x40 && input[index] <= 0x7e {
				return string(input[:index+1]), index + 1, true
			}
		}

		return "", 0, false
	case 'O':
		if len(input) < 3 {
			return "", 0, false
		}

		return string(input[:3]), 3, true
	}

	return string(input[:2]), 2, true
}

// handle applies one key. It returns true when the editor should close.
func (editor *Editor) handle(key string) bool {
	if editor.prompt != nil {
		return editor.handlePrompt(key)
	}
	line := editor.lines[editor.row]
	if key != "\x0b" {
		editor.lastCut = false
	}

	switch key {
	case "\x1b[A", "\x1bOA", "\x10":
		editor.moveRow(-1)
	case "\x1b[B", "\x1bOB", "\x0e":
		editor.moveRow(1)
	case "\x1b[C", "\x1bOC", "\x06":
		if editor.col < len(line) {
			editor.col++
		} else if editor.row < len(editor.lines)-1 {
			editor.row++
			editor.col = 0
		}
	case "\x1b[D", "\x1bOD", "\x02":
		if editor.col > 0 {
			editor.col--
		} else if editor.row > 0 {
			editor.row--
			editor.col = len(editor.lines[editor.row])
		}
	case "\x1b[H", "\x1b[1~", "\x01":
		editor.col = 0
	case "\x1b[F", "\x1b[4~", "\x05":
		editor.col = len(line)
	case "\x1b[5~", "\x19":
		editor.moveRow(-textRows)
	case "\x1b[6~", "\x16":
		editor.moveRow(textRows)
	case "\r", "\n":
		rest := append([]rune(nil), line[editor.col:]...)
		editor.lines[editor.row] = line[:editor.col]
		editor.lines = append(editor.lines[:editor.row+1], append([][]rune{rest}, editor.lines[editor.row+1:]...)...)
		editor.row++
		editor.col = 0
		editor.modified = true
	case "\x7f", "\x08":
		editor.backspace()
	case "\x1b[3~", "\x04":
		editor.deleteForward()
	case "\x0f": // Ctrl+O write out
		editor.prompt = &editorPrompt{kind: "writeout", text: []rune(editor.displayPath())}
	case "\x18": // Ctrl+X exit
		if !editor.modified {
			return true
		}
		editor.prompt = &editorPrompt{kind: "exitsave"}
	case "\x0b": // Ctrl+K cut line
		if !editor.lastCut {
			editor.cutLines = nil
		}
		editor.cutLines = append(editor.cutLines, line)
		if len(editor.lines) == 1 {
			editor.lines[0] = []rune{}
		} else {
			editor.lines = append(editor.lines[:editor.row], editor.lines[editor.row+1:]...)
			if editor.row >= len(editor.lines) {
				editor.row = len(editor.lines) - 1
			}
		}
		editor.col = 0
		editor.lastCut = true
		editor.modified = true
	case "\x15": // Ctrl+U paste
		if len(editor.cutLines) == 0 {
			editor.message = "[ Cut buffer is empty ]"
			break
		}
		pasted := make([][]rune, len(editor.cutLines))
		copy(pasted, editor.cutLines)
		editor.lines = append(editor.lines[:editor.row], append(pasted, editor.lines[editor.row:]...)...)
		editor.row += len(pasted)
		editor.col = 0
		editor.modified = true
	case "\x17": // Ctrl+W search
		editor.prompt = &editorPrompt{kind: "search"}
	case "\x1f", "\x1b_": // Ctrl+_ go to line
		editor.prompt = &editorPrompt{kind: "goto"}
	case "\x03": // Ctrl+C position
		characters := 0
		for _, item := range editor.lines {
			characters += len(item) + 1
		}
		editor.message = fmt.Sprintf("[ line %d/%d (%d%%), col %d/%d (%d%%) ]", editor.row+1, len(editor.lines), (editor.row+1)*100/len(editor.lines), editor.col+1, len(line)+1, (editor.col+1)*100/(len(line)+1))
		_ = characters
	case "\x07":
		editor.message = "[ Help is not available in this lab terminal ]"
	case "\x12", "\x14", "\x1c", "\x0a\x0a":
		editor.message = "[ That command is not available in this lab terminal ]"
	case "\t":
		editor.insert("\t")
	default:
		if len(key) > 0 && (key[0] >= 0x20 && key[0] != 0x7f || key[0] >= 0xc0) && key[0] != 0x1b {
			editor.insert(key)
		}
	}

	return false
}

func (editor *Editor) displayPath() string {
	if editor.path == "" {
		return ""
	}
	if strings.HasPrefix(editor.path, "/home/learner/") {
		return strings.TrimPrefix(editor.path, "/home/learner/")
	}

	return editor.path
}

func (editor *Editor) insert(text string) {
	line := editor.lines[editor.row]
	runes := []rune(text)
	updated := append(append(append([]rune(nil), line[:editor.col]...), runes...), line[editor.col:]...)
	editor.lines[editor.row] = updated
	editor.col += len(runes)
	editor.modified = true
}

func (editor *Editor) backspace() {
	switch {
	case editor.col > 0:
		line := editor.lines[editor.row]
		editor.lines[editor.row] = append(append([]rune(nil), line[:editor.col-1]...), line[editor.col:]...)
		editor.col--
		editor.modified = true
	case editor.row > 0:
		previous := editor.lines[editor.row-1]
		editor.col = len(previous)
		editor.lines[editor.row-1] = append(append([]rune(nil), previous...), editor.lines[editor.row]...)
		editor.lines = append(editor.lines[:editor.row], editor.lines[editor.row+1:]...)
		editor.row--
		editor.modified = true
	}
}

func (editor *Editor) deleteForward() {
	line := editor.lines[editor.row]
	switch {
	case editor.col < len(line):
		editor.lines[editor.row] = append(append([]rune(nil), line[:editor.col]...), line[editor.col+1:]...)
		editor.modified = true
	case editor.row < len(editor.lines)-1:
		editor.lines[editor.row] = append(append([]rune(nil), line...), editor.lines[editor.row+1]...)
		editor.lines = append(editor.lines[:editor.row+1], editor.lines[editor.row+2:]...)
		editor.modified = true
	}
}

func (editor *Editor) moveRow(delta int) {
	editor.row = max(0, min(len(editor.lines)-1, editor.row+delta))
	editor.col = min(editor.col, len(editor.lines[editor.row]))
}

// handlePrompt handles keys while a prompt (file name, search, save question) is open.
func (editor *Editor) handlePrompt(key string) bool {
	prompt := editor.prompt
	if prompt.kind == "exitsave" {
		switch strings.ToLower(key) {
		case "y":
			editor.prompt = &editorPrompt{kind: "exitname", text: []rune(editor.displayPath())}
		case "n":
			return true
		case "\x03":
			editor.prompt = nil
			editor.message = "[ Cancelled ]"
		}

		return false
	}

	switch key {
	case "\x03", "\x1b\x1b":
		editor.prompt = nil
		editor.message = "[ Cancelled ]"
	case "\r", "\n":
		editor.prompt = nil
		return editor.finishPrompt(prompt)
	case "\x7f", "\x08":
		if len(prompt.text) > 0 {
			prompt.text = prompt.text[:len(prompt.text)-1]
		}
	default:
		if len(key) > 0 && key[0] >= 0x20 && key[0] != 0x7f && key[0] != 0x1b {
			prompt.text = append(prompt.text, []rune(key)...)
		}
	}

	return false
}

func (editor *Editor) finishPrompt(prompt *editorPrompt) bool {
	text := string(prompt.text)
	switch prompt.kind {
	case "writeout", "exitname":
		if text == "" {
			editor.message = "[ Cancelled ]"
			return false
		}
		path := Clean("/home/learner", text)
		if message := editor.save(path); message != "" {
			editor.message = message
			return false
		}

		return prompt.kind == "exitname"
	case "search":
		editor.search(text)
	case "goto":
		numbers := strings.SplitN(text, ",", 2)
		row := atoi(strings.TrimSpace(numbers[0]))
		if row > 0 {
			editor.row = min(row, len(editor.lines)) - 1
			editor.col = 0
			if len(numbers) == 2 {
				editor.col = min(max(atoi(strings.TrimSpace(numbers[1]))-1, 0), len(editor.lines[editor.row]))
			}
		}
	}

	return false
}

// save writes the buffer to a file as the editor's user. It returns an error message, or "" on success.
func (editor *Editor) save(path string) string {
	machine := editor.machine
	name := path
	if editor.path != "" && path == editor.path {
		name = editor.displayPath()
	}
	node := machine.FS.Get(path)
	switch {
	case node != nil && node.Dir:
		return fmt.Sprintf("[ Error writing %s: Is a directory ]", name)
	case node != nil && !machine.access(editor.user, path, 2):
		return fmt.Sprintf("[ Error writing %s: Permission denied ]", name)
	case node == nil && !machine.canCreateIn(editor.user, nearestDir(machine, pathDir(path))):
		return fmt.Sprintf("[ Error writing %s: Permission denied ]", name)
	case node == nil && !machine.FS.Exists(pathDir(path)):
		return fmt.Sprintf("[ Error writing %s: No such file or directory ]", name)
	}

	parts := make([]string, len(editor.lines))
	for index, line := range editor.lines {
		parts[index] = string(line)
	}
	content := strings.Join(parts, "\n") + "\n"
	if len(editor.lines) == 1 && len(editor.lines[0]) == 0 {
		content = ""
	}
	if err := machine.WriteFile(path, content, editor.user); err != nil {
		return fmt.Sprintf("[ Error writing %s: %s ]", name, err.Error())
	}
	editor.path = path
	editor.modified = false
	editor.message = fmt.Sprintf("[ Wrote %d lines ]", len(editor.lines))
	if len(editor.lines) == 1 {
		editor.message = "[ Wrote 1 line ]"
	}

	return ""
}

func (editor *Editor) search(text string) {
	if text == "" {
		return
	}
	needle := strings.ToLower(text)
	total := len(editor.lines)
	for offset := 0; offset <= total; offset++ {
		index := (editor.row + offset) % total
		line := strings.ToLower(string(editor.lines[index]))
		start := 0
		if offset == 0 {
			start = min(editor.col+1, len(line))
		}
		if position := strings.Index(line[start:], needle); position >= 0 {
			editor.row, editor.col = index, len([]rune(line[:start+position]))
			return
		}
	}
	editor.message = fmt.Sprintf("[ \"%s\" not found ]", text)
}

// render draws the whole 120 by 30 screen and places the cursor.
func (editor *Editor) render() string {
	// Keep the cursor row inside the window.
	if editor.row < editor.top {
		editor.top = editor.row
	}
	if editor.row >= editor.top+textRows {
		editor.top = editor.row - textRows + 1
	}

	out := strings.Builder{}
	out.WriteString("\x1b[?25l\x1b[H")
	title := editor.displayPath()
	if title == "" {
		title = "New Buffer"
	}
	status := ""
	if editor.modified {
		status = "Modified"
	}
	header := "  GNU nano 6.2"
	middle := (screenCols - len(title)) / 2
	bar := header + strings.Repeat(" ", max(1, middle-len(header))) + title
	bar += strings.Repeat(" ", max(1, screenCols-len(status)-2-len(bar))) + status + "  "
	out.WriteString("\x1b[1;1H\x1b[7m" + padRight(bar, screenCols) + "\x1b[0m")

	for screenRow := 0; screenRow < textRows; screenRow++ {
		out.WriteString(fmt.Sprintf("\x1b[%d;1H\x1b[K", screenRow+2))
		if index := editor.top + screenRow; index < len(editor.lines) {
			text := string(editor.lines[index])
			if len([]rune(text)) > screenCols-1 {
				text = string([]rune(text)[:screenCols-1]) + "$"
			}
			out.WriteString(strings.ReplaceAll(text, "\t", "    "))
		}
	}

	// Status or prompt line.
	out.WriteString("\x1b[22;1H\x1b[K")
	cursorRow, cursorCol := editor.row-editor.top+2, editor.visualCol()+1
	footer := []string{
		"^G Help      ^O Write Out ^W Where Is  ^K Cut       ^T Execute   ^C Location",
		"^X Exit      ^R Read File ^\\ Replace   ^U Paste     ^J Justify   ^/ Go To Line",
	}
	if editor.prompt != nil {
		label := map[string]string{"writeout": "File Name to Write: ", "exitname": "File Name to Write: ", "search": "Search: ", "goto": "Enter line number, column number: ", "exitsave": "Save modified buffer?  (Answering \"No\" will DISCARD changes.) "}[editor.prompt.kind]
		out.WriteString("\x1b[7m" + label + "\x1b[0m" + string(editor.prompt.text))
		cursorRow, cursorCol = 22, len(label)+len(editor.prompt.text)+1
		footer = []string{"^G Help      ^C Cancel", ""}
		if editor.prompt.kind == "exitsave" {
			footer = []string{" Y Yes", " N No           ^C Cancel"}
		}
	} else if editor.message != "" {
		pad := (screenCols - len(editor.message)) / 2
		out.WriteString(strings.Repeat(" ", max(0, pad)) + "\x1b[7m" + editor.message + "\x1b[0m")
	}
	for index, text := range footer {
		out.WriteString(fmt.Sprintf("\x1b[%d;1H\x1b[K%s", 23+index, text))
	}
	out.WriteString(fmt.Sprintf("\x1b[%d;%dH\x1b[?25h", cursorRow, cursorCol))

	return out.String()
}

// visualCol is the cursor column on screen, counting a tab as four characters.
func (editor *Editor) visualCol() int {
	width := 0
	for _, character := range editor.lines[editor.row][:min(editor.col, len(editor.lines[editor.row]))] {
		if character == '\t' {
			width += 4
		} else {
			width++
		}
	}

	return min(width, screenCols-1)
}

func padRight(text string, width int) string {
	if len(text) >= width {
		return text[:width]
	}

	return text + strings.Repeat(" ", width-len(text))
}
