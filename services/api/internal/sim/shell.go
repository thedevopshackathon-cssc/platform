package sim

import (
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var assignmentPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// Shell runs typed command lines against a machine.
type Shell struct {
	machine *Machine
	user    string // login user
	cwd     string
	env     map[string]string
	inCron  bool
	depth   int
	pending *Editor // set by nano; the session switches to the editor after the line finishes

	aliases    map[string]string
	history    []string
	userStack  []userFrame // who to return to when an "su" or "sudo -i" shell exits
	lastStatus int
	heredoc    string // body of a here-document for the next command's input
	ttyOut     bool   // the command now running writes to the screen, not into a pipe or a file
}

// userFrame remembers a shell that was left when switching user.
type userFrame struct {
	user string
	cwd  string
}

type result struct {
	out    string
	status int
}

// cmd is one command invocation after parsing.
type cmd struct {
	args  []string
	stdin string
	eff   string // effective user: the login user, or root/other under sudo
	shell *Shell
}

func newShell(machine *Machine) *Shell {
	return &Shell{machine: machine, user: "learner", cwd: "/home/learner", env: map[string]string{"PATH": "/usr/local/bin:/usr/bin:/bin", "HOME": "/home/learner", "USER": "learner"}}
}

type token struct {
	text   string
	isOp   bool
	quoted bool
}

// tokenize splits a line into words and operators, honouring quotes, $(...) and $VAR.
func (shell *Shell) tokenize(line string) ([]token, error) {
	tokens := []token{}
	current := strings.Builder{}
	inWord, wasQuoted := false, false
	var quote rune
	flush := func() {
		if inWord {
			word := current.String()
			// An unquoted ~ at the start of a word is the home folder of whoever is logged in.
			if !wasQuoted && (word == "~" || strings.HasPrefix(word, "~/")) {
				word = homeOf(shell.user) + strings.TrimPrefix(word, "~")
			}
			tokens = append(tokens, token{text: word, quoted: wasQuoted})
			current.Reset()
			inWord, wasQuoted = false, false
		}
	}

	runes := []rune(line)
	for index := 0; index < len(runes); index++ {
		character := runes[index]
		switch {
		case character == '$' && quote != '\'' && index+1 < len(runes) && runes[index+1] == '(':
			depth, end := 1, index+2
			for end < len(runes) && depth > 0 {
				if runes[end] == '(' {
					depth++
				} else if runes[end] == ')' {
					depth--
				}
				end++
			}
			if depth != 0 {
				return nil, fmt.Errorf("unexpected EOF while looking for matching `)'")
			}
			inner := string(runes[index+2 : end-1])
			sub := &Shell{machine: shell.machine, user: shell.user, cwd: shell.cwd, env: shell.env, inCron: shell.inCron, depth: shell.depth + 1}
			if sub.depth < 4 {
				current.WriteString(strings.TrimRight(sub.Exec(inner), "\n"))
			}
			inWord = true
			index = end - 1
		case character == '$' && quote != '\'' && index+1 < len(runes) && runes[index+1] == '{':
			end := index + 2
			for end < len(runes) && runes[end] != '}' {
				end++
			}
			current.WriteString(shell.variable(string(runes[index+2 : min(end, len(runes))])))
			inWord = true
			index = min(end, len(runes)-1)
		case character == '$' && quote != '\'' && index+1 < len(runes) && (runes[index+1] == '?' || runes[index+1] == '$'):
			current.WriteString(shell.variable(string(runes[index+1])))
			inWord = true
			index++
		case character == '$' && quote != '\'' && index+1 < len(runes) && (runes[index+1] == '_' || runes[index+1] >= 'A' && runes[index+1] <= 'Z' || runes[index+1] >= 'a' && runes[index+1] <= 'z'):
			end := index + 1
			for end < len(runes) && (runes[end] == '_' || runes[end] >= 'A' && runes[end] <= 'Z' || runes[end] >= 'a' && runes[end] <= 'z' || runes[end] >= '0' && runes[end] <= '9') {
				end++
			}
			current.WriteString(shell.variable(string(runes[index+1 : end])))
			inWord = true
			index = end - 1
		case quote != 0:
			if character == quote {
				quote = 0
			} else {
				current.WriteRune(character)
			}
		case character == '\'' || character == '"':
			quote, inWord, wasQuoted = character, true, true
		case character == ' ' || character == '\t':
			flush()
		case character == ';' || character == '|' || character == '>' || character == '<':
			flush()
			text := string(character)
			if character == '>' && index+1 < len(runes) && runes[index+1] == '>' {
				text = ">>"
				index++
			}
			if character == '|' && index+1 < len(runes) && runes[index+1] == '|' {
				text = "||"
				index++
			}
			tokens = append(tokens, token{text: text, isOp: true})
		case character == '&' && index+1 < len(runes) && runes[index+1] == '&':
			flush()
			tokens = append(tokens, token{text: "&&", isOp: true})
			index++
		default:
			current.WriteRune(character)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("unexpected EOF while looking for matching `%c'", quote)
	}
	flush()

	return tokens, nil
}

// Exec runs one typed line and returns its output.
func (shell *Shell) Exec(line string) string {
	// History expansion: "!!" repeats the last command, and sudo !! repeats it with sudo.
	prefix := ""
	if strings.Contains(line, "!!") && len(shell.history) > 0 {
		last := shell.history[len(shell.history)-1]
		line = strings.ReplaceAll(line, "!!", last)
		prefix = line + "\n"
	}
	// Keep the line for the history command, the way bash does for a login shell.
	if shell.depth == 0 && strings.TrimSpace(line) != "" {
		shell.history = append(shell.history, strings.TrimSpace(strings.TrimPrefix(line, prefix)))
		if len(shell.history) > 1000 {
			shell.history = shell.history[1:]
		}
	}
	if text, handled := shell.compound(line); handled {
		return prefix + text
	}
	words, err := shell.tokenize(line)
	if err != nil {
		return "bash: " + err.Error() + "\n"
	}

	output := strings.Builder{}
	status := 0
	skip := false
	segment := []token{}
	// $? is read when its command runs, so "false; echo $?" prints 1.
	current := shell.lastStatus
	flush := func(connector string) {
		if len(segment) > 0 && !skip {
			for index := range segment {
				segment[index].text = strings.ReplaceAll(segment[index].text, statusMarker, strconv.Itoa(current))
			}
			piece := shell.pipeline(segment)
			output.WriteString(piece.out)
			status = piece.status
			current = piece.status
		}
		skip = connector == "&&" && status != 0 || connector == "||" && status == 0
		segment = []token{}
	}
	for _, word := range words {
		if word.isOp && (word.text == ";" || word.text == "&&" || word.text == "||") {
			flush(word.text)
			continue
		}
		segment = append(segment, word)
	}
	flush(";")
	shell.lastStatus = status

	return prefix + output.String()
}

// statusMarker stands for $? until the command that uses it runs.
const statusMarker = "\x01STATUS\x01"

// variable returns the value of a shell variable, or of the special parameters $? and $$.
func (shell *Shell) variable(name string) string {
	switch name {
	case "?":
		return statusMarker
	case "$":
		return "1234"
	case "PWD":
		return shell.cwd
	}

	return shell.env[name]
}

func (shell *Shell) pipeline(words []token) result {
	commands := [][]token{{}}
	for _, word := range words {
		if word.isOp && word.text == "|" {
			commands = append(commands, []token{})
			continue
		}
		commands[len(commands)-1] = append(commands[len(commands)-1], word)
	}

	stdin := ""
	last := result{}
	for index, command := range commands {
		args, redirect, appendMode, inputFile := shell.splitRedirect(command)
		if len(args) == 0 && redirect == "" {
			return result{out: "bash: syntax error near unexpected token `|'\n", status: 2}
		}
		if len(args) == 0 {
			args = []string{":"}
		}
		if inputFile != "" {
			content, problem := (&cmd{eff: shell.user, shell: shell}).read(inputFile)
			if problem != "" {
				return result{out: "bash: " + problem + "\n", status: 1}
			}
			stdin = content
		}
		if index == 0 && shell.heredoc != "" {
			stdin, shell.heredoc = shell.heredoc, ""
		}
		shell.ttyOut = index == len(commands)-1 && redirect == "" && shell.depth == 0 && !shell.inCron
		last = shell.run(args, stdin, shell.user)
		stdin = last.out

		if redirect != "" && index == len(commands)-1 {
			if message := shell.redirectWrite(redirect, last.out, appendMode); message != "" {
				return result{out: message, status: 1}
			}
			last.out = ""
		}
	}

	return last
}

// splitRedirect separates arguments from a trailing > or >> and expands wildcards in unquoted words.
func (shell *Shell) splitRedirect(command []token) ([]string, string, bool, string) {
	args := []string{}
	target, inputFile := "", ""
	appendMode := false
	for index := 0; index < len(command); index++ {
		word := command[index]
		if word.isOp && word.text == "<" && index+1 < len(command) {
			inputFile = command[index+1].text
			index++
			continue
		}
		if word.isOp && (word.text == ">" || word.text == ">>") && index+1 < len(command) {
			target, appendMode = command[index+1].text, word.text == ">>"
			index++
			continue
		}
		if !word.quoted && strings.ContainsAny(word.text, "*?") {
			if matches := shell.glob(word.text); len(matches) > 0 {
				args = append(args, matches...)
				continue
			}
		}
		args = append(args, word.text)
	}

	return args, target, appendMode, inputFile
}

// glob expands a wildcard in the last path component.
func (shell *Shell) glob(pattern string) []string {
	absolute := Clean(shell.cwd, pattern)
	dir, base := path.Split(absolute)
	matches := []string{}
	for _, name := range shell.machine.FS.Children(strings.TrimSuffix(dir, "/")) {
		if ok, _ := path.Match(base, name); ok && !strings.HasPrefix(name, ".") {
			matches = append(matches, strings.TrimSuffix(dir, "/")+"/"+name)
		}
	}

	return matches
}

// redirectWrite writes command output to a file. The login shell opens it, so sudo does not help.
func (shell *Shell) redirectWrite(target string, content string, appendMode bool) string {
	name := Clean(shell.cwd, target)
	if strings.HasPrefix(name, "/proc/") {
		if shell.user == "root" && shell.machine.truncateProc(name) {
			return ""
		}

		return "bash: " + target + ": Permission denied\n"
	}
	machine := shell.machine
	if node := machine.FS.Get(name); node != nil {
		if node.Dir {
			return "bash: " + target + ": Is a directory\n"
		}
		if !machine.access(shell.user, name, 2) {
			return "bash: " + target + ": Permission denied\n"
		}
	} else if !machine.canCreateIn(shell.user, pathDir(name)) {
		if !machine.FS.Exists(pathDir(name)) {
			return "bash: " + target + ": No such file or directory\n"
		}

		return "bash: " + target + ": Permission denied\n"
	}

	if appendMode {
		if existing, found := machine.ReadFile(name); found {
			content = existing + content
		}
	}
	if err := machine.WriteFile(name, content, shell.user); err != nil {
		return "bash: echo: write error: " + err.Error() + "\n"
	}
	if shell.inCron {
		machine.CronWrote[name] = machine.Now
	}

	return ""
}

// run dispatches one command. Anything unsupported prints a realistic error, never silence.
func (shell *Shell) run(args []string, stdin string, eff string) result {
	if args[0] == "sudo" {
		return shell.sudo(args[1:], stdin)
	}
	// A line like NAME=value sets a shell variable.
	if len(args) == 1 && assignmentPattern.MatchString(args[0]) {
		name, value, _ := strings.Cut(args[0], "=")
		shell.env[name] = value

		return result{}
	}
	// Aliases (ll, la, l and the ones the learner adds) replace the first word, once.
	if expansion, found := shell.alias(args[0]); found {
		words, _ := shell.tokenize(expansion)
		replaced := []string{}
		for _, word := range words {
			replaced = append(replaced, word.text)
		}
		args = append(replaced, args[1:]...)
		// An alias that ends up as sudo still runs through sudo.
		if args[0] == "sudo" {
			return shell.sudo(args[1:], stdin)
		}
	}
	name := args[0]
	call := &cmd{args: args[1:], stdin: stdin, eff: eff, shell: shell}

	if len(args) == 2 && (args[1] == "--help") {
		if text, found := helpText(name); found {
			return result{out: text}
		}
	}
	if handler, found := builtins[name]; found && !strings.Contains(name, "/") {
		return handler(call)
	}

	// Not a builtin: a path or a script on PATH.
	if strings.Contains(name, "/") {
		return shell.runFile(Clean(shell.cwd, name), name, call)
	}
	for _, dir := range strings.Split(shell.env["PATH"], ":") {
		if file := dir + "/" + name; shell.machine.FS.Exists(file) {
			return shell.runFile(file, name, call)
		}
	}

	if suggestion, known := notInstalled[name]; known {
		return result{out: suggestion, status: 127}
	}

	// A name with an invisible character in it is shown escaped, so the learner can see why it is not found.
	shown := name
	if strings.IndexFunc(name, func(character rune) bool { return !unicode.IsPrint(character) }) >= 0 {
		shown = strconv.QuoteToASCII(name)
	}

	return result{out: "bash: " + shown + ": command not found\n", status: 127}
}

// runFile runs a script file. Checks happen in the order the real shell reports them.
func (shell *Shell) runFile(file string, shown string, call *cmd) result {
	machine := shell.machine
	node := machine.FS.Get(file)
	if node == nil {
		return result{out: "bash: " + shown + ": No such file or directory\n", status: 127}
	}
	if node.Dir {
		return result{out: "bash: " + shown + ": Is a directory\n", status: 126}
	}
	if !machine.access(call.eff, file, 1) {
		return result{out: "bash: " + shown + ": Permission denied\n", status: 126}
	}
	lines := strings.Split(node.Content, "\n")
	if strings.HasSuffix(lines[0], "\r") {
		return result{out: fmt.Sprintf("bash: %s: %s^M: bad interpreter: No such file or directory\n", shown, strings.TrimSuffix(strings.TrimPrefix(lines[0], "#!"), "\r")), status: 126}
	}

	sub := &Shell{machine: machine, user: call.eff, cwd: shell.cwd, env: shell.env, inCron: shell.inCron, depth: shell.depth + 1}
	if sub.depth > 5 {
		return result{status: 1}
	}
	out := strings.Builder{}
	for _, line := range lines {
		if strings.HasPrefix(line, "#") || strings.TrimSpace(line) == "" {
			continue
		}
		out.WriteString(sub.Exec(line))
	}

	return result{out: out.String()}
}

// sudo runs a command as root (or -u user) if the login user may.
func (shell *Shell) sudo(args []string, stdin string) result {
	machine := shell.machine
	target := "root"
	login, interactive := false, false
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "-u":
			if len(args) > 1 {
				target = args[1]
				args = args[2:]
				continue
			}
		case "-i":
			login = true
		case "-s":
			interactive = true
		}
		args = args[1:]
	}
	// sudo -i and sudo -s start a root shell, as sudo su does.
	if len(args) == 0 && (login || interactive) {
		if !machine.hasSudo(shell.user, []string{"bash"}) {
			return result{out: fmt.Sprintf("%s is not in the sudoers file.  This incident will be reported.\n", shell.user), status: 1}
		}
		shell.switchUser(target, login)

		return result{}
	}
	if len(args) == 0 {
		return result{out: "usage: sudo -h | -K | -k | -V\n", status: 1}
	}
	if !machine.hasSudo(shell.user, args) {
		return result{out: fmt.Sprintf("%s is not in the sudoers file.  This incident will be reported.\n", shell.user), status: 1}
	}
	if machine.FindUser(target) == nil && target != "root" {
		return result{out: fmt.Sprintf("sudo: unknown user %s\n", target), status: 1}
	}
	machine.appendLog("/var/log/auth.log", fmt.Sprintf("%s %s sudo:  %s : TTY=pts/0 ; PWD=%s ; USER=%s ; COMMAND=%s", machine.Now.Format("Jan _2 15:04:05"), machine.Hostname, shell.user, shell.cwd, target, commandPath(args)))

	return shell.run(args, stdin, target)
}

// commandPath renders a command as sudo logs it, with a full path for the program.
func commandPath(args []string) string {
	program := args[0]
	if !strings.Contains(program, "/") {
		program = "/usr/bin/" + program
	}

	return strings.Join(append([]string{program}, args[1:]...), " ")
}

func atoi(text string) int {
	number, _ := strconv.Atoi(text)
	return number
}

// alias returns what an alias stands for. ll, la and l exist from the start, as on Ubuntu.
func (shell *Shell) alias(name string) (string, bool) {
	if value, found := shell.aliases[name]; found {
		return value, true
	}
	switch name {
	case "ll":
		return "ls -alF", true
	case "la":
		return "ls -A", true
	case "l":
		return "ls -CF", true
	}

	return "", false
}

// homeOf is a user's home folder.
func homeOf(user string) string {
	if user == "root" {
		return "/root"
	}

	return "/home/" + user
}

// switchUser starts a shell for another user, as su or sudo -i does. exit returns to the earlier one.
func (shell *Shell) switchUser(target string, login bool) {
	shell.userStack = append(shell.userStack, userFrame{user: shell.user, cwd: shell.cwd})
	shell.user = target
	if login {
		shell.cwd = homeOf(target)
	}
	shell.env["HOME"], shell.env["USER"] = homeOf(target), target
}

var (
	forLoop   = regexp.MustCompile(`^\s*for\s+([A-Za-z_][A-Za-z0-9_]*)\s+in\s+(.+?)\s*;\s*do\s+(.+?)\s*;\s*done\s*$`)
	ifBlock   = regexp.MustCompile(`^\s*if\s+(.+?)\s*;\s*then\s+(.+?)\s*(?:;\s*else\s+(.+?)\s*)?;\s*fi\s*$`)
	blockWord = regexp.MustCompile(`^\s*(for|if|while|until|case|do|done|then|fi|function)\b`)
)

// compound runs the one-line for and if forms learners type at a prompt.
func (shell *Shell) compound(line string) (string, bool) {
	if match := forLoop.FindStringSubmatch(line); match != nil {
		list, err := shell.tokenize(match[2])
		if err != nil {
			return "bash: " + err.Error() + "\n", true
		}
		items := []string{}
		for _, word := range list {
			switch {
			case !word.quoted && strings.ContainsAny(word.text, "*?["):
				items = append(items, shell.glob(word.text)...)
			case !word.quoted:
				items = append(items, strings.Fields(word.text)...)
			default:
				items = append(items, word.text)
			}
		}
		out := strings.Builder{}
		for index, item := range items {
			if index >= 200 {
				break
			}
			shell.env[match[1]] = item
			out.WriteString(shell.Exec(match[3]))
		}

		return out.String(), true
	}
	if match := ifBlock.FindStringSubmatch(line); match != nil {
		out := strings.Builder{}
		out.WriteString(shell.Exec(match[1]))
		if shell.lastStatus == 0 {
			out.WriteString(shell.Exec(match[2]))
		} else if match[3] != "" {
			out.WriteString(shell.Exec(match[3]))
		}

		return out.String(), true
	}
	if blockWord.MatchString(line) {
		return "bash: this lab terminal runs loops and conditions written on one line,\nfor example: for f in *.log; do echo $f; done\n", true
	}

	return "", false
}
