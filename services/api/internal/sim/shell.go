package sim

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Shell runs typed command lines against a machine as the user "learner".
type Shell struct {
	machine *Machine
}

// result is the outcome of one command.
type result struct {
	out    string
	status int
}

// Exec runs one typed line and returns its output. Supported: ; && | > >> and the commands in run().
func (shell *Shell) Exec(line string) string {
	words, err := tokenize(line)
	if err != nil {
		return "bash: " + err.Error() + "\n"
	}

	// Split into command lists on ; and &&, then pipelines on |.
	output := strings.Builder{}
	status := 0
	skipNext := false
	segment := []token{}

	flush := func(connector string) {
		if len(segment) > 0 && !skipNext {
			piece := shell.pipeline(segment)
			output.WriteString(piece.out)
			status = piece.status
		}
		skipNext = connector == "&&" && status != 0
		segment = []token{}
	}

	for _, word := range words {
		if word.isOp && (word.text == ";" || word.text == "&&") {
			flush(word.text)
			continue
		}
		segment = append(segment, word)
	}
	flush(";")

	return output.String()
}

func (shell *Shell) pipeline(words []token) result {
	// Split on |.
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
		// A redirect is only honoured on the last command of the pipeline.
		args, redirectPath, appendMode := splitRedirect(command)
		if len(args) == 0 {
			return result{out: "bash: syntax error near unexpected token `|'\n", status: 2}
		}

		last = shell.run(args, stdin)
		stdin = last.out

		if redirectPath != "" && index == len(commands)-1 {
			if !shell.writable(redirectPath) {
				return result{out: "bash: " + redirectPath + ": Permission denied\n", status: 1}
			}

			previous := ""
			if appendMode {
				previous = shell.machine.Files[redirectPath]
			}
			shell.machine.Files[redirectPath] = previous + last.out
			last.out = ""
		}
	}

	return last
}

// writable reports whether the learner may write a path. Redirects run in the learner's shell, even after sudo.
func (shell *Shell) writable(path string) bool {
	return strings.HasPrefix(path, "/home/learner/") || strings.HasPrefix(path, "/tmp/")
}

func splitRedirect(command []token) ([]string, string, bool) {
	args := []string{}
	path := ""
	appendMode := false

	for index := 0; index < len(command); index++ {
		word := command[index]
		if word.isOp && (word.text == ">" || word.text == ">>") && index+1 < len(command) {
			path = command[index+1].text
			appendMode = word.text == ">>"
			index++
			continue
		}
		args = append(args, word.text)
	}

	return args, path, appendMode
}

// run executes one command. Anything unsupported prints a realistic error, never silence.
func (shell *Shell) run(args []string, stdin string) result {
	machine := shell.machine
	isRoot := false

	if args[0] == "sudo" {
		if len(args) == 1 {
			return result{out: "usage: sudo [-h] command\n", status: 1}
		}
		args = args[1:]
		isRoot = true
	}

	command, rest := args[0], args[1:]

	switch command {
	case "hostname":
		if len(rest) == 1 && rest[0] == "-I" {
			return result{out: machine.IP + " \n"}
		}
		if len(rest) > 0 {
			return result{out: "hostname: you must be root to change the host name\n", status: 1}
		}
		return result{out: machine.Hostname + "\n"}

	case "whoami":
		if isRoot {
			return result{out: "root\n"}
		}
		return result{out: "learner\n"}

	case "pwd":
		return result{out: "/home/learner\n"}

	case "uname":
		return result{out: "Linux " + machine.Hostname + " 5.15.0-91-generic #101-Ubuntu SMP x86_64 GNU/Linux\n"}

	case "echo":
		return result{out: strings.Join(rest, " ") + "\n"}

	case "id":
		return shell.id(rest)

	case "cat":
		return shell.cat(rest, stdin)

	case "ls":
		return shell.ls(rest)

	case "grep":
		return shell.grep(rest, stdin)

	case "wc":
		if len(rest) == 1 && rest[0] == "-l" {
			return result{out: fmt.Sprintf("%d\n", strings.Count(stdin, "\n"))}
		}
		return result{out: "wc: only -l is supported in this lab\n", status: 1}

	case "getent":
		return shell.getent(rest)

	case "visudo":
		if len(rest) == 1 && rest[0] == "-c" {
			if !isRoot {
				return result{out: "visudo: /etc/sudoers: Permission denied\n", status: 1}
			}
			return result{out: "/etc/sudoers: parsed OK\n"}
		}
		return result{out: "visudo: only -c is supported in this lab\n", status: 1}

	case "useradd", "usermod", "userdel":
		if !isRoot {
			return result{out: command + ": Permission denied.\n" + command + ": cannot lock /etc/passwd; try again later.\n", status: 1}
		}
		return shell.accounts(command, rest)
	}

	return result{out: "bash: " + command + ": command not found\n", status: 127}
}

func (shell *Shell) id(args []string) result {
	name := "learner"
	if len(args) > 0 {
		name = args[0]
	}

	user := shell.machine.FindUser(name)
	if user == nil {
		return result{out: fmt.Sprintf("id: '%s': no such user\n", name), status: 1}
	}

	groups := []string{fmt.Sprintf("%d(%s)", shell.machine.Groups[user.Name], user.Name)}
	for _, group := range user.Groups {
		groups = append(groups, fmt.Sprintf("%d(%s)", shell.machine.Groups[group], group))
	}

	return result{out: fmt.Sprintf("uid=%d(%s) gid=%d(%s) groups=%s\n", user.UID, user.Name, shell.machine.Groups[user.Name], user.Name, strings.Join(groups, ","))}
}

func (shell *Shell) cat(args []string, stdin string) result {
	if len(args) == 0 {
		return result{out: stdin}
	}

	out := strings.Builder{}
	status := 0
	for _, path := range args {
		if content, found := shell.machine.ReadFile(path); found {
			out.WriteString(content)
		} else if shell.machine.Dirs[path] {
			out.WriteString("cat: " + path + ": Is a directory\n")
			status = 1
		} else {
			out.WriteString("cat: " + path + ": No such file or directory\n")
			status = 1
		}
	}

	return result{out: out.String(), status: status}
}

func (shell *Shell) ls(args []string) result {
	long := false
	target := "/home/learner"

	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			if strings.ContainsAny(arg, "lah") || arg == "-1" {
				long = long || strings.Contains(arg, "l")
				continue
			}
			return result{out: fmt.Sprintf("ls: invalid option -- '%s'\n", strings.TrimPrefix(arg, "-")), status: 2}
		}
		target = arg
	}

	if _, isFile := shell.machine.Files[target]; isFile {
		return result{out: target + "\n"}
	}
	if !shell.machine.Dirs[target] {
		return result{out: "ls: cannot access '" + target + "': No such file or directory\n", status: 2}
	}

	out := strings.Builder{}
	for _, name := range shell.machine.Children(target) {
		if long {
			out.WriteString("drwxr-xr-x 2 root root 4096 Dec 18 21:00 " + name + "\n")
		} else {
			out.WriteString(name + "\n")
		}
	}

	return result{out: out.String()}
}

func (shell *Shell) grep(args []string, stdin string) result {
	quiet, count, ignoreCase, invert := false, false, false, false
	positional := []string{}

	for _, arg := range args {
		if strings.HasPrefix(arg, "-") && len(positional) == 0 {
			for _, flag := range arg[1:] {
				switch flag {
				case 'q':
					quiet = true
				case 'c':
					count = true
				case 'i':
					ignoreCase = true
				case 'v':
					invert = true
				default:
					return result{out: fmt.Sprintf("grep: invalid option -- '%c'\n", flag), status: 2}
				}
			}
			continue
		}
		positional = append(positional, arg)
	}

	if len(positional) == 0 {
		return result{out: "Usage: grep [OPTION]... PATTERNS [FILE]...\n", status: 2}
	}

	pattern := positional[0]
	if ignoreCase {
		pattern = "(?i)" + pattern
	}
	expression, err := regexp.Compile(pattern)
	if err != nil {
		return result{out: "grep: Invalid regular expression\n", status: 2}
	}

	text := stdin
	if len(positional) > 1 {
		content, found := shell.machine.ReadFile(positional[1])
		if !found {
			return result{out: "grep: " + positional[1] + ": No such file or directory\n", status: 2}
		}
		text = content
	}

	matches := []string{}
	for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		if expression.MatchString(line) != invert && line != "" {
			matches = append(matches, line)
		}
	}

	status := 1
	if len(matches) > 0 {
		status = 0
	}
	if quiet {
		return result{status: status}
	}
	if count {
		return result{out: fmt.Sprintf("%d\n", len(matches)), status: status}
	}

	return result{out: strings.Join(matches, "\n") + map[bool]string{true: "\n", false: ""}[len(matches) > 0], status: status}
}

func (shell *Shell) getent(args []string) result {
	if len(args) == 0 || (args[0] != "passwd" && args[0] != "group") {
		return result{out: "Unknown database: " + strings.Join(args, " ") + "\n", status: 1}
	}

	text, _ := shell.machine.ReadFile("/etc/" + args[0])
	if len(args) == 1 {
		return result{out: text}
	}

	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, args[1]+":") {
			return result{out: line + "\n"}
		}
	}

	return result{status: 2}
}

// accounts implements useradd, usermod and userdel with the flags this lab needs.
func (shell *Shell) accounts(command string, args []string) result {
	machine := shell.machine
	shellPath := "/bin/sh"
	home := false
	remove := false
	appendGroups := false
	groups := []string{}
	positional := []string{}

	for index := 0; index < len(args); index++ {
		arg := args[index]
		next := func() string {
			if index+1 < len(args) {
				index++
				return args[index]
			}
			return ""
		}

		switch {
		case arg == "-m" && command == "useradd":
			home = true
		case arg == "-s":
			shellPath = next()
		case arg == "-G" || arg == "-aG" || arg == "-Ga":
			appendGroups = strings.Contains(arg, "a")
			groups = append(groups, strings.Split(next(), ",")...)
		case arg == "-a":
			appendGroups = true
		case (arg == "-r" || arg == "-f") && command == "userdel":
			remove = remove || arg == "-r"
		case strings.HasPrefix(arg, "-"):
			return result{out: fmt.Sprintf("%s: invalid option -- '%s'\n", command, strings.TrimPrefix(arg, "-")), status: 2}
		default:
			positional = append(positional, arg)
		}
	}

	if len(positional) != 1 {
		return result{out: "Usage: " + command + " [options] LOGIN\n", status: 2}
	}
	name := positional[0]

	for _, group := range groups {
		if _, exists := machine.Groups[group]; !exists {
			return result{out: fmt.Sprintf("%s: group '%s' does not exist\n", command, group), status: 6}
		}
	}

	switch command {
	case "useradd":
		if machine.FindUser(name) != nil {
			return result{out: fmt.Sprintf("useradd: user '%s' already exists\n", name), status: 9}
		}
		machine.addUser(name, shellPath, groups, home)
	case "usermod":
		user := machine.FindUser(name)
		if user == nil {
			return result{out: fmt.Sprintf("usermod: user '%s' does not exist\n", name), status: 6}
		}
		if len(groups) > 0 {
			if appendGroups {
				user.Groups = unique(append(user.Groups, groups...))
			} else {
				user.Groups = groups
			}
		}
		if shellPath != "/bin/sh" {
			user.Shell = shellPath
		}
	case "userdel":
		if machine.FindUser(name) == nil {
			return result{out: fmt.Sprintf("userdel: user '%s' does not exist\n", name), status: 6}
		}
		machine.DeleteUser(name, remove)
	}

	return result{}
}

func unique(items []string) []string {
	sort.Strings(items)
	kept := items[:0]
	for index, item := range items {
		if index == 0 || item != items[index-1] {
			kept = append(kept, item)
		}
	}

	return kept
}

// token is one word or operator from the typed line.
type token struct {
	text string
	isOp bool
}

// tokenize splits a line into words and the operators ; && | > >>, honouring quotes.
func tokenize(line string) ([]token, error) {
	tokens := []token{}
	current := strings.Builder{}
	inWord := false
	var quote rune

	flush := func() {
		if inWord {
			tokens = append(tokens, token{text: current.String()})
			current.Reset()
			inWord = false
		}
	}

	runes := []rune(line)
	for index := 0; index < len(runes); index++ {
		character := runes[index]

		switch {
		case quote != 0:
			if character == quote {
				quote = 0
			} else {
				current.WriteRune(character)
			}
		case character == '\'' || character == '"':
			quote = character
			inWord = true
		case character == ' ' || character == '\t':
			flush()
		case character == ';' || character == '|' || character == '>':
			flush()
			text := string(character)
			if character == '>' && index+1 < len(runes) && runes[index+1] == '>' {
				text = ">>"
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
