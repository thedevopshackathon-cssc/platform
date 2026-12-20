package sim

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// notInstalled holds programs a minimal server image does not have, with the message Ubuntu prints.
var notInstalled = map[string]string{}

func init() {
	for _, name := range []string{"git", "htop", "docker", "python", "pip", "pip3", "node", "npm", "zip", "unzip", "rsync", "nmap", "telnet", "traceroute", "tmux", "screen", "jq", "make", "gcc", "nc", "netcat", "ncdu", "iotop", "strace", "tcpdump", "emacs"} {
		notInstalled[name] = fmt.Sprintf("Command '%s' not found, but can be installed with:\n\nsudo apt install %s\n", name, name)
	}
	notInstalled["python"] = "Command 'python' not found, did you mean:\n\n  command 'python3' from deb python3\n\nTry: sudo apt install <deb name>\n"
	notInstalled["pip"] = "Command 'pip' not found, but can be installed with:\n\nsudo apt install python3-pip\n"
	notInstalled["pip3"] = notInstalled["pip"]
	notInstalled["nc"] = "Command 'nc' not found, but can be installed with:\n\nsudo apt install netcat-openbsd\n"
	notInstalled["netcat"] = notInstalled["nc"]
	notInstalled["docker"] = "Command 'docker' not found, but can be installed with:\n\nsudo apt install docker.io\n"

	for name, handler := range map[string]func(*cmd) result{
		"sort": cmdSort, "uniq": cmdUniq, "cut": cmdCut, "awk": cmdAwk, "xargs": cmdXargs, "nl": cmdNl,
		"tac": cmdTac, "rev": cmdRev, "seq": cmdSeq, "basename": cmdBasename, "dirname": cmdDirname,
		"rmdir": cmdRmdir, "diff": cmdDiff, "md5sum": sumCommand("md5sum"), "sha1sum": sumCommand("sha1sum"), "sha256sum": sumCommand("sha256sum"),
		"base64": cmdBase64, "stat": cmdStat, "realpath": cmdRealpath, "readlink": cmdRealpath,
		"mktemp": cmdMktemp, "tree": cmdTree, "timeout": cmdTimeout, "nohup": cmdNohup, "source": cmdSource,
		".": cmdSource, "test": cmdTest, "[": cmdTest, "whereis": cmdWhereis, "expr": cmdExpr,
		"jobs": cmdNothing, "bg": cmdNothing, "fg": cmdNothing, "reset": cmdClear, "tput": cmdTput,
		"clear": cmdClear, "history": cmdHistory, "exit": cmdExit, "logout": cmdExit, "alias": cmdAlias,
		"unalias": cmdUnalias, "su": cmdSu, "yes": cmdYes, "umask": cmdUmask, "printenv": cmdPrintenv,
	} {
		builtins[name] = handler
	}
}

// helpText gives the first line of --help for the commands learners ask about most.
func helpText(name string) (string, bool) {
	usages := map[string]string{
		"ls":        "Usage: ls [OPTION]... [FILE]...\nList information about the FILEs (the current directory by default).\n  -a  do not ignore entries starting with .\n  -l  use a long listing format\n  -h  with -l, print sizes like 1K 234M 2G\n  -t  sort by time, newest first\n  -R  list subdirectories recursively\n",
		"cp":        "Usage: cp [OPTION]... SOURCE DEST\n  or:  cp [OPTION]... SOURCE... DIRECTORY\nCopy SOURCE to DEST, or multiple SOURCE(s) to DIRECTORY.\n  -r  copy directories recursively\n  -p  preserve mode, ownership and timestamps\n",
		"mv":        "Usage: mv [OPTION]... SOURCE DEST\n  or:  mv [OPTION]... SOURCE... DIRECTORY\nRename SOURCE to DEST, or move SOURCE(s) to DIRECTORY.\n",
		"rm":        "Usage: rm [OPTION]... [FILE]...\nRemove (unlink) the FILE(s).\n  -f  ignore nonexistent files, never prompt\n  -r  remove directories and their contents recursively\n",
		"mkdir":     "Usage: mkdir [OPTION]... DIRECTORY...\nCreate the DIRECTORY(ies), if they do not already exist.\n  -p  make parent directories as needed\n  -m  set file mode\n",
		"cat":       "Usage: cat [OPTION]... [FILE]...\nConcatenate FILE(s) to standard output.\n",
		"grep":      "Usage: grep [OPTION]... PATTERNS [FILE]...\nSearch for PATTERNS in each FILE.\n  -i  ignore case    -v  invert match    -n  line numbers\n  -r  recursive      -c  count matches   -l  list file names\n  -E  extended regex -w  whole words     -o  only the match\n",
		"chmod":     "Usage: chmod [OPTION]... MODE[,MODE]... FILE...\n  or:  chmod [OPTION]... OCTAL-MODE FILE...\nChange the mode of each FILE to MODE.\n  -R  change files and directories recursively\n",
		"chown":     "Usage: chown [OPTION]... [OWNER][:[GROUP]] FILE...\nChange the owner and/or group of each FILE.\n  -R  operate on files and directories recursively\n",
		"useradd":   "Usage: useradd [options] LOGIN\nOptions:\n  -m, --create-home  create the user's home directory\n  -s, --shell SHELL  login shell of the new account\n  -G, --groups GROUPS  list of supplementary groups\n  -g, --gid GROUP    name or ID of the primary group\n",
		"usermod":   "Usage: usermod [options] LOGIN\nOptions:\n  -a, --append       append the user to the supplemental GROUPS (use only with -G)\n  -G, --groups GROUPS  new list of supplementary GROUPS\n  -s, --shell SHELL  new login shell\n  -L, --lock         lock the user account\n  -U, --unlock       unlock the user account\n",
		"systemctl": "systemctl [OPTIONS...] COMMAND ...\nQuery or send control commands to the system manager.\n  start, stop, restart, reload, status, enable, disable, is-active, is-enabled, list-units, daemon-reload\n",
		"tar":       "Usage: tar [OPTION...] [FILE]...\n  -c create  -x extract  -t list  -z gzip  -v verbose  -f archive file  -C change directory\n",
		"find":      "Usage: find [-H] [-L] [-P] [path...] [expression]\n  -name PATTERN  -type f|d  -size +N  -mtime N  -user NAME  -perm MODE  -exec COMMAND {} \\;\n",
		"head":      "Usage: head [OPTION]... [FILE]...\nPrint the first 10 lines of each FILE.\n  -n N  print the first N lines\n",
		"tail":      "Usage: tail [OPTION]... [FILE]...\nPrint the last 10 lines of each FILE.\n  -n N  print the last N lines\n",
		"df":        "Usage: df [OPTION]... [FILE]...\nShow information about the file system.\n  -h  print sizes in powers of 1024  -i  list inode information\n",
		"du":        "Usage: du [OPTION]... [FILE]...\nSummarize device usage of the set of FILEs.\n  -h  human readable  -s  display only a total  -a  write counts for all files\n",
		"ps":        "Usage: ps [options]\n  ps aux  every process, user oriented\n  ps -ef  every process, full format\n",
		"kill":      "Usage: kill [-s sigspec | -n signum | -sigspec] pid | jobspec ... or kill -l\n",
		"curl":      "Usage: curl [options...] <url>\n  -I  show document info only   -s  silent   -o FILE  write to file   -v  verbose\n",
		"ssh":       "usage: ssh [-46AaCfGgKkMNnqsTtVvXxYy] [-i identity_file] [-p port] [user@]hostname [command]\n",
		"ufw":       "Usage: ufw COMMAND\nCommands:\n  enable | disable | status [verbose|numbered]\n  allow|deny|delete RULE\n",
		"sed":       "Usage: sed [OPTION]... {script-only-if-no-other-script} [input-file]...\n  -i  edit files in place   -n  suppress automatic printing   -e SCRIPT  add the script\n",
	}
	text, found := usages[name]

	return text, found
}

// readInput returns the text a filter works on: the named files, or the piped input when there are none.
func readInput(c *cmd, program string, files []string) (string, *result) {
	if len(files) == 0 {
		return c.stdin, nil
	}
	text := strings.Builder{}
	for _, name := range files {
		content, problem := c.read(name)
		if problem != "" {
			return "", &result{out: program + ": " + problem + "\n", status: 1}
		}
		text.WriteString(content)
	}

	return text.String(), nil
}

// lines splits text into lines without the final empty piece.
func splitLines(text string) []string {
	if text == "" {
		return nil
	}

	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

func joinLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}

	return strings.Join(lines, "\n") + "\n"
}

func cmdNothing(c *cmd) result { return result{} }

func cmdClear(c *cmd) result {
	// Clear the screen and the scrollback, as the real clear does.
	return result{out: "\x1b[H\x1b[2J\x1b[3J"}
}

func cmdTput(c *cmd) result {
	if len(c.args) > 0 && c.args[0] == "clear" {
		return cmdClear(c)
	}
	if len(c.args) > 0 && c.args[0] == "cols" {
		return result{out: "120\n"}
	}
	if len(c.args) > 0 && c.args[0] == "lines" {
		return result{out: "30\n"}
	}

	return result{}
}

func cmdHistory(c *cmd) result {
	history := c.shell.history
	if len(c.args) > 0 && c.args[0] == "-c" {
		c.shell.history = nil

		return result{}
	}
	start := 0
	if len(c.args) > 0 {
		if count, err := strconv.Atoi(c.args[0]); err == nil && count < len(history) {
			start = len(history) - count
		}
	}
	out := strings.Builder{}
	for index := start; index < len(history); index++ {
		out.WriteString(fmt.Sprintf("%5d  %s\n", index+1, history[index]))
	}

	return result{out: out.String()}
}

func cmdExit(c *cmd) result {
	shell := c.shell
	if len(shell.userStack) == 0 {
		return result{out: "logout\n"}
	}
	frame := shell.userStack[len(shell.userStack)-1]
	shell.userStack = shell.userStack[:len(shell.userStack)-1]
	shell.user, shell.cwd = frame.user, frame.cwd
	shell.env["HOME"], shell.env["USER"] = homeOf(frame.user), frame.user

	return result{out: "exit\n"}
}

func cmdSu(c *cmd) result {
	target, login := "root", false
	for _, arg := range c.args {
		switch arg {
		case "-", "-l", "--login":
			login = true
		default:
			if !strings.HasPrefix(arg, "-") {
				target = arg
			}
		}
	}
	if target != "root" && c.machine().FindUser(target) == nil {
		return result{out: fmt.Sprintf("su: user %s does not exist or the user entered is not in passwd file\n", target), status: 1}
	}
	// Without sudo there is no password to give, so su fails, as it does on a default Ubuntu server.
	if c.eff != "root" {
		return result{out: "Password: \nsu: Authentication failure\n", status: 1}
	}
	c.shell.switchUser(target, login)

	return result{}
}

func cmdAlias(c *cmd) result {
	shell := c.shell
	if shell.aliases == nil {
		shell.aliases = map[string]string{}
	}
	if len(c.args) == 0 {
		names := []string{"l", "la", "ll"}
		for name := range shell.aliases {
			names = append(names, name)
		}
		sort.Strings(names)
		out, seen := strings.Builder{}, map[string]bool{}
		for _, name := range names {
			if seen[name] {
				continue
			}
			seen[name] = true
			value, _ := shell.alias(name)
			out.WriteString(fmt.Sprintf("alias %s='%s'\n", name, value))
		}

		return result{out: out.String()}
	}
	out := strings.Builder{}
	for _, arg := range c.args {
		name, value, hasValue := strings.Cut(arg, "=")
		if hasValue {
			shell.aliases[name] = value
		} else if value, found := shell.alias(name); found {
			out.WriteString(fmt.Sprintf("alias %s='%s'\n", name, value))
		} else {
			out.WriteString(fmt.Sprintf("bash: alias: %s: not found\n", name))
		}
	}

	return result{out: out.String()}
}

func cmdUnalias(c *cmd) result {
	for _, name := range c.args {
		delete(c.shell.aliases, name)
	}

	return result{}
}

func cmdUmask(c *cmd) result { return result{out: "0022\n"} }

func cmdPrintenv(c *cmd) result {
	if len(c.args) == 0 {
		return cmdEnv(c)
	}
	out, status := strings.Builder{}, 0
	for _, name := range c.args {
		if value, found := c.shell.env[name]; found {
			out.WriteString(value + "\n")
		} else {
			status = 1
		}
	}

	return result{out: out.String(), status: status}
}

func cmdYes(c *cmd) result {
	word := "y"
	if len(c.args) > 0 {
		word = strings.Join(c.args, " ")
	}

	return result{out: strings.Repeat(word+"\n", 20)}
}

// ---- text filters ----

func cmdSort(c *cmd) result {
	flags, files := splitFlags(c.args, "kt")
	text, problem := readInput(c, "sort", files)
	if problem != nil {
		return *problem
	}
	lines := splitLines(text)
	column, separator := 0, flags['t']
	if key := flags['k']; key != "" {
		column, _ = strconv.Atoi(strings.Split(key, ",")[0])
	}
	keyOf := func(line string) string {
		if column == 0 {
			return line
		}
		var fields []string
		if separator != "" {
			fields = strings.Split(line, separator)
		} else {
			fields = strings.Fields(line)
		}
		if column <= len(fields) {
			return fields[column-1]
		}

		return ""
	}
	numeric := func(text string) float64 {
		match := regexp.MustCompile(`^\s*-?[0-9]+(\.[0-9]+)?`).FindString(text)
		value, _ := strconv.ParseFloat(strings.TrimSpace(match), 64)

		return value
	}
	_, byNumber := flags['n']
	_, ignoreCase := flags['f']
	_, human := flags['h']
	sort.SliceStable(lines, func(left int, right int) bool {
		first, second := keyOf(lines[left]), keyOf(lines[right])
		if byNumber || human {
			return numeric(first) < numeric(second)
		}
		if ignoreCase {
			first, second = strings.ToLower(first), strings.ToLower(second)
		}

		return first < second
	})
	if _, reverse := flags['r']; reverse {
		for left, right := 0, len(lines)-1; left < right; left, right = left+1, right-1 {
			lines[left], lines[right] = lines[right], lines[left]
		}
	}
	if _, unique := flags['u']; unique {
		kept := []string{}
		for _, line := range lines {
			if len(kept) == 0 || kept[len(kept)-1] != line {
				kept = append(kept, line)
			}
		}
		lines = kept
	}

	return result{out: joinLines(lines)}
}

func cmdUniq(c *cmd) result {
	flags, files := splitFlags(c.args, "")
	text, problem := readInput(c, "uniq", files)
	if problem != nil {
		return *problem
	}
	type group struct {
		line  string
		count int
	}
	groups := []group{}
	for _, line := range splitLines(text) {
		compare := line
		if _, ignore := flags['i']; ignore {
			compare = strings.ToLower(line)
		}
		if len(groups) > 0 {
			previous := groups[len(groups)-1].line
			if _, ignore := flags['i']; ignore {
				previous = strings.ToLower(previous)
			}
			if previous == compare {
				groups[len(groups)-1].count++
				continue
			}
		}
		groups = append(groups, group{line: line, count: 1})
	}
	out := strings.Builder{}
	for _, entry := range groups {
		if _, onlyDuplicates := flags['d']; onlyDuplicates && entry.count < 2 {
			continue
		}
		if _, onlyUnique := flags['u']; onlyUnique && entry.count > 1 {
			continue
		}
		if _, counted := flags['c']; counted {
			out.WriteString(fmt.Sprintf("%7d %s\n", entry.count, entry.line))
		} else {
			out.WriteString(entry.line + "\n")
		}
	}

	return result{out: out.String()}
}

// parseList reads a cut list such as "1,3" or "2-4" or "2-" into a test for a position.
func parseList(list string) func(int) bool {
	type span struct{ from, to int }
	spans := []span{}
	for _, part := range strings.Split(list, ",") {
		from, to, ranged := strings.Cut(part, "-")
		start, _ := strconv.Atoi(from)
		end := start
		if ranged {
			end = 1 << 30
			if to != "" {
				end, _ = strconv.Atoi(to)
			}
			if from == "" {
				start = 1
			}
		}
		spans = append(spans, span{start, end})
	}

	return func(position int) bool {
		for _, entry := range spans {
			if position >= entry.from && position <= entry.to {
				return true
			}
		}

		return false
	}
}

func cmdCut(c *cmd) result {
	flags, files := splitFlags(c.args, "dfcb")
	text, problem := readInput(c, "cut", files)
	if problem != nil {
		return *problem
	}
	out := strings.Builder{}
	separator := "\t"
	if flags['d'] != "" {
		separator = flags['d']
	}
	for _, line := range splitLines(text) {
		switch {
		case flags['f'] != "":
			if !strings.Contains(line, separator) {
				out.WriteString(line + "\n")
				continue
			}
			wanted, picked := parseList(flags['f']), []string{}
			for position, field := range strings.Split(line, separator) {
				if wanted(position + 1) {
					picked = append(picked, field)
				}
			}
			out.WriteString(strings.Join(picked, separator) + "\n")
		case flags['c'] != "" || flags['b'] != "":
			list := flags['c']
			if list == "" {
				list = flags['b']
			}
			wanted, picked := parseList(list), strings.Builder{}
			for position, character := range []rune(line) {
				if wanted(position + 1) {
					picked.WriteRune(character)
				}
			}
			out.WriteString(picked.String() + "\n")
		default:
			return result{out: "cut: you must specify a list of bytes, characters, or fields\n", status: 1}
		}
	}

	return result{out: out.String()}
}

var awkField = regexp.MustCompile(`^\$(NF|[0-9]+)$`)

// cmdAwk runs the awk programs learners type most: print some fields, with an optional pattern or -F separator.
func cmdAwk(c *cmd) result {
	args := c.args
	separator := ""
	for len(args) > 0 && strings.HasPrefix(args[0], "-F") {
		separator = strings.TrimPrefix(args[0], "-F")
		args = args[1:]
		if separator == "" && len(args) > 0 {
			separator, args = args[0], args[1:]
		}
	}
	if len(args) == 0 {
		return result{out: "usage: awk [-F fs] 'program' [file ...]\n", status: 2}
	}
	program, files := strings.TrimSpace(args[0]), args[1:]
	text, problem := readInput(c, "awk", files)
	if problem != nil {
		return *problem
	}

	// Split "pattern {action}" into its two parts.
	condition, action := "", program
	if brace := strings.Index(program, "{"); brace >= 0 {
		condition, action = strings.TrimSpace(program[:brace]), strings.TrimSpace(program[brace:])
		action = strings.TrimSuffix(strings.TrimPrefix(action, "{"), "}")
		action = strings.TrimSpace(action)
	}
	if !strings.HasPrefix(action, "print") && action != "" {
		return result{out: "awk: only simple print programs are supported in this lab\n", status: 2}
	}
	items := strings.TrimSpace(strings.TrimPrefix(action, "print"))

	matches := func(line string, number int, fields []string) bool {
		switch {
		case condition == "":
			return true
		case regexp.MustCompile(`^NR\s*==\s*[0-9]+$`).MatchString(condition):
			wanted, _ := strconv.Atoi(strings.TrimSpace(strings.SplitN(condition, "==", 2)[1]))
			return number == wanted
		case regexp.MustCompile(`^NR\s*>\s*[0-9]+$`).MatchString(condition):
			wanted, _ := strconv.Atoi(strings.TrimSpace(strings.SplitN(condition, ">", 2)[1]))
			return number > wanted
		case strings.HasPrefix(condition, "/") && strings.HasSuffix(condition, "/") && len(condition) > 2:
			pattern, err := regexp.Compile(condition[1 : len(condition)-1])
			return err == nil && pattern.MatchString(line)
		case regexp.MustCompile(`^\$[0-9]+\s*==\s*"[^"]*"$`).MatchString(condition):
			parts := strings.SplitN(condition, "==", 2)
			position, _ := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(parts[0]), "$"))
			wanted := strings.Trim(strings.TrimSpace(parts[1]), `"`)
			return position >= 1 && position <= len(fields) && fields[position-1] == wanted
		}

		return false
	}

	out := strings.Builder{}
	for index, line := range splitLines(text) {
		var fields []string
		if separator != "" {
			fields = strings.Split(line, separator)
		} else {
			fields = strings.Fields(line)
		}
		if !matches(line, index+1, fields) {
			continue
		}
		if items == "" {
			out.WriteString(line + "\n")
			continue
		}
		pieces := []string{}
		for _, item := range strings.Split(items, ",") {
			item = strings.TrimSpace(item)
			joined := strings.Builder{}
			for _, part := range splitAwkConcat(item) {
				switch {
				case part == "NR":
					joined.WriteString(strconv.Itoa(index + 1))
				case part == "NF":
					joined.WriteString(strconv.Itoa(len(fields)))
				case part == "$0":
					joined.WriteString(line)
				case awkField.MatchString(part):
					name := strings.TrimPrefix(part, "$")
					position := len(fields)
					if name != "NF" {
						position, _ = strconv.Atoi(name)
					}
					if position >= 1 && position <= len(fields) {
						joined.WriteString(fields[position-1])
					}
				case strings.HasPrefix(part, `"`) && strings.HasSuffix(part, `"`) && len(part) >= 2:
					joined.WriteString(part[1 : len(part)-1])
				}
			}
			pieces = append(pieces, joined.String())
		}
		out.WriteString(strings.Join(pieces, " ") + "\n")
	}

	return result{out: out.String()}
}

// splitAwkConcat splits `$1 ":" $2` into its parts.
func splitAwkConcat(item string) []string {
	parts, current, inQuote := []string{}, strings.Builder{}, false
	for _, character := range item {
		switch {
		case character == '"':
			current.WriteRune(character)
			inQuote = !inQuote
		case character == ' ' && !inQuote:
			if current.Len() > 0 {
				parts = append(parts, current.String())
				current.Reset()
			}
		default:
			current.WriteRune(character)
		}
	}
	if current.Len() > 0 {
		parts = append(parts, current.String())
	}

	return parts
}

func cmdXargs(c *cmd) result {
	flags, rest := splitFlags(c.args, "nIL")
	items := strings.Fields(c.stdin)
	if _, skipEmpty := flags['r']; skipEmpty && len(items) == 0 {
		return result{}
	}
	if len(rest) == 0 {
		rest = []string{"echo"}
	}
	out, status := strings.Builder{}, 0
	run := func(args []string) {
		piece := c.shell.run(args, "", c.eff)
		out.WriteString(piece.out)
		if piece.status != 0 {
			status = 123
		}
	}
	switch {
	case flags['I'] != "":
		for _, item := range items {
			replaced := []string{}
			for _, word := range rest {
				replaced = append(replaced, strings.ReplaceAll(word, flags['I'], item))
			}
			run(replaced)
		}
	case flags['n'] != "":
		size, _ := strconv.Atoi(flags['n'])
		if size < 1 {
			size = 1
		}
		for start := 0; start < len(items); start += size {
			run(append(append([]string{}, rest...), items[start:min(start+size, len(items))]...))
		}
	default:
		run(append(append([]string{}, rest...), items...))
	}

	return result{out: out.String(), status: status}
}

func cmdNl(c *cmd) result {
	_, files := splitFlags(c.args, "")
	text, problem := readInput(c, "nl", files)
	if problem != nil {
		return *problem
	}
	out, number := strings.Builder{}, 0
	for _, line := range splitLines(text) {
		if line == "" {
			out.WriteString("\n")
			continue
		}
		number++
		out.WriteString(fmt.Sprintf("%6d\t%s\n", number, line))
	}

	return result{out: out.String()}
}

func cmdTac(c *cmd) result {
	text, problem := readInput(c, "tac", c.args)
	if problem != nil {
		return *problem
	}
	lines := splitLines(text)
	for left, right := 0, len(lines)-1; left < right; left, right = left+1, right-1 {
		lines[left], lines[right] = lines[right], lines[left]
	}

	return result{out: joinLines(lines)}
}

func cmdRev(c *cmd) result {
	text, problem := readInput(c, "rev", c.args)
	if problem != nil {
		return *problem
	}
	out := strings.Builder{}
	for _, line := range splitLines(text) {
		characters := []rune(line)
		for left, right := 0, len(characters)-1; left < right; left, right = left+1, right-1 {
			characters[left], characters[right] = characters[right], characters[left]
		}
		out.WriteString(string(characters) + "\n")
	}

	return result{out: out.String()}
}

func cmdSeq(c *cmd) result {
	numbers := []int{}
	for _, arg := range c.args {
		if value, err := strconv.Atoi(arg); err == nil {
			numbers = append(numbers, value)
		}
	}
	from, step, to := 1, 1, 0
	switch len(numbers) {
	case 1:
		to = numbers[0]
	case 2:
		from, to = numbers[0], numbers[1]
	case 3:
		from, step, to = numbers[0], numbers[1], numbers[2]
	default:
		return result{out: "seq: missing operand\nTry 'seq --help' for more information.\n", status: 1}
	}
	if step == 0 {
		return result{out: "seq: invalid zero increment value: '0'\n", status: 1}
	}
	out, count := strings.Builder{}, 0
	for value := from; (step > 0 && value <= to || step < 0 && value >= to) && count < 10000; value += step {
		out.WriteString(strconv.Itoa(value) + "\n")
		count++
	}

	return result{out: out.String()}
}

func cmdBasename(c *cmd) result {
	if len(c.args) == 0 {
		return result{out: "basename: missing operand\n", status: 1}
	}
	name := path.Base(c.args[0])
	if len(c.args) > 1 {
		name = strings.TrimSuffix(name, c.args[1])
	}

	return result{out: name + "\n"}
}

func cmdDirname(c *cmd) result {
	if len(c.args) == 0 {
		return result{out: "dirname: missing operand\n", status: 1}
	}

	return result{out: path.Dir(c.args[0]) + "\n"}
}

func cmdRmdir(c *cmd) result {
	out, status := strings.Builder{}, 0
	for _, name := range c.args {
		full := c.abs(name)
		node := c.machine().FS.Get(full)
		switch {
		case node == nil:
			out.WriteString(fmt.Sprintf("rmdir: failed to remove '%s': No such file or directory\n", name))
			status = 1
		case !node.Dir:
			out.WriteString(fmt.Sprintf("rmdir: failed to remove '%s': Not a directory\n", name))
			status = 1
		case len(c.machine().FS.Children(full)) > 0:
			out.WriteString(fmt.Sprintf("rmdir: failed to remove '%s': Directory not empty\n", name))
			status = 1
		case !c.machine().access(c.eff, path.Dir(full), 2):
			out.WriteString(fmt.Sprintf("rmdir: failed to remove '%s': Permission denied\n", name))
			status = 1
		default:
			c.machine().FS.Remove(full)
		}
	}

	return result{out: out.String(), status: status}
}

// cmdDiff prints the differences between two files in the normal diff format.
func cmdDiff(c *cmd) result {
	_, files := splitFlags(c.args, "")
	if len(files) != 2 {
		return result{out: "diff: missing operand after '" + strings.Join(files, " ") + "'\ndiff: Try 'diff --help' for more information.\n", status: 2}
	}
	first, problem := c.read(files[0])
	if problem != "" {
		return result{out: "diff: " + problem + "\n", status: 2}
	}
	second, problem := c.read(files[1])
	if problem != "" {
		return result{out: "diff: " + problem + "\n", status: 2}
	}
	left, right := splitLines(first), splitLines(second)

	// Longest common subsequence of lines.
	table := make([][]int, len(left)+1)
	for index := range table {
		table[index] = make([]int, len(right)+1)
	}
	for row := len(left) - 1; row >= 0; row-- {
		for column := len(right) - 1; column >= 0; column-- {
			if left[row] == right[column] {
				table[row][column] = table[row+1][column+1] + 1
			} else {
				table[row][column] = max(table[row+1][column], table[row][column+1])
			}
		}
	}
	out, row, column := strings.Builder{}, 0, 0
	changed := false
	for row < len(left) || column < len(right) {
		if row < len(left) && column < len(right) && left[row] == right[column] {
			row++
			column++
			continue
		}
		startRow, startColumn := row, column
		for (row < len(left) || column < len(right)) && !(row < len(left) && column < len(right) && left[row] == right[column]) {
			if column >= len(right) || row < len(left) && table[row+1][column] >= table[row][column+1] {
				row++
			} else {
				column++
			}
		}
		changed = true
		span := func(from int, to int) string {
			if to-from <= 1 {
				return strconv.Itoa(from + 1)
			}

			return fmt.Sprintf("%d,%d", from+1, to)
		}
		switch {
		case row > startRow && column > startColumn:
			out.WriteString(fmt.Sprintf("%sc%s\n", span(startRow, row), span(startColumn, column)))
		case row > startRow:
			out.WriteString(fmt.Sprintf("%sd%d\n", span(startRow, row), startColumn))
		default:
			out.WriteString(fmt.Sprintf("%da%s\n", startRow, span(startColumn, column)))
		}
		for _, line := range left[startRow:row] {
			out.WriteString("< " + line + "\n")
		}
		if row > startRow && column > startColumn {
			out.WriteString("---\n")
		}
		for _, line := range right[startColumn:column] {
			out.WriteString("> " + line + "\n")
		}
	}
	if !changed {
		return result{}
	}

	return result{out: out.String(), status: 1}
}

// sumCommand builds md5sum, sha1sum and sha256sum.
func sumCommand(program string) func(*cmd) result {
	return func(c *cmd) result {
		out, status := strings.Builder{}, 0
		if len(c.args) == 0 {
			return result{out: hashFile(program, c.stdin) + "  -\n"}
		}
		for _, name := range c.args {
			content, problem := c.read(name)
			if problem != "" {
				out.WriteString(program + ": " + problem + "\n")
				status = 1
				continue
			}
			out.WriteString(hashFile(program, content) + "  " + name + "\n")
		}

		return result{out: out.String(), status: status}
	}
}

func cmdBase64(c *cmd) result {
	flags, files := splitFlags(c.args, "")
	text, problem := readInput(c, "base64", files)
	if problem != nil {
		return *problem
	}
	if _, decode := flags['d']; decode {
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
		if err != nil {
			return result{out: "base64: invalid input\n", status: 1}
		}

		return result{out: string(decoded)}
	}

	return result{out: base64.StdEncoding.EncodeToString([]byte(text)) + "\n"}
}

// hashFile prints a checksum line for one input.
func hashFile(program string, content string) string {
	switch program {
	case "md5sum":
		return fmt.Sprintf("%x", md5.Sum([]byte(content)))
	case "sha1sum":
		return fmt.Sprintf("%x", sha1.Sum([]byte(content)))
	}

	return fmt.Sprintf("%x", sha256.Sum256([]byte(content)))
}
