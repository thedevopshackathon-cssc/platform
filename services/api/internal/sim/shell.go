package sim

import (
	"fmt"
	"path"
	"strconv"
	"strings"
)

// Shell runs typed command lines against a machine.
type Shell struct {
	machine *Machine
	user    string // login user
	cwd     string
	env     map[string]string
	inCron  bool
	depth   int
	pending *Editor // set by nano; the session switches to the editor after the line finishes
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
			tokens = append(tokens, token{text: current.String(), quoted: wasQuoted})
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
		case character == '$' && quote != '\'' && index+1 < len(runes) && (runes[index+1] == '_' || runes[index+1] >= 'A' && runes[index+1] <= 'Z'):
			end := index + 1
			for end < len(runes) && (runes[end] == '_' || runes[end] >= 'A' && runes[end] <= 'Z') {
				end++
			}
			current.WriteString(shell.env[string(runes[index+1:end])])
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
	words, err := shell.tokenize(line)
	if err != nil {
		return "bash: " + err.Error() + "\n"
	}

	output := strings.Builder{}
	status := 0
	skip := false
	segment := []token{}
	flush := func(connector string) {
		if len(segment) > 0 && !skip {
			piece := shell.pipeline(segment)
			output.WriteString(piece.out)
			status = piece.status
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

	return output.String()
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
	name := args[0]
	call := &cmd{args: args[1:], stdin: stdin, eff: eff, shell: shell}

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

	return result{out: "bash: " + name + ": command not found\n", status: 127}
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
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		if args[0] == "-u" && len(args) > 1 {
			target = args[1]
			args = args[2:]
			continue
		}
		args = args[1:]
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
