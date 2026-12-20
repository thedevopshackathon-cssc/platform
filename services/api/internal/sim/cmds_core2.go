package sim

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ---- ls ----

type lsEntry struct {
	name string
	node *Node
	full string
}

func humanBytes(size int) string {
	switch {
	case size < 1024:
		return strconv.Itoa(size)
	case size < 1024*1024:
		return trimTenth(float64(size)/1024) + "K"
	case size < 1024*1024*1024:
		return trimTenth(float64(size)/(1024*1024)) + "M"
	}

	return trimTenth(float64(size)/(1024*1024*1024)) + "G"
}

func trimTenth(value float64) string {
	if value >= 10 {
		return strconv.Itoa(int(value + 0.999))
	}

	return fmt.Sprintf("%.1f", float64(int(value*10+0.999))/10)
}

// sortKey orders names the way a UTF-8 locale does: case-insensitive, ignoring a leading dot.
func sortKey(name string) string {
	return strings.ToLower(strings.TrimLeft(name, "."))
}

func cmdLs(c *cmd) result {
	options := map[rune]bool{}
	targets := []string{}
	for _, arg := range c.args {
		switch {
		case arg == "--all":
			options['a'] = true
		case arg == "--human-readable":
			options['h'] = true
		case arg == "--almost-all":
			options['A'] = true
		case arg == "--recursive":
			options['R'] = true
		case arg == "--reverse":
			options['r'] = true
		case arg == "--directory":
			options['d'] = true
		case strings.HasPrefix(arg, "--"):
		case strings.HasPrefix(arg, "-") && len(arg) > 1:
			for _, letter := range arg[1:] {
				if !strings.ContainsRune("alAhtrSRdF1iscCUXvnoGgp", letter) {
					return result{out: fmt.Sprintf("ls: invalid option -- '%c'\nTry 'ls --help' for more information.\n", letter), status: 2}
				}
				options[letter] = true
			}
		default:
			targets = append(targets, arg)
		}
	}
	if len(targets) == 0 {
		targets = []string{"."}
	}
	machine := c.machine()
	long := options['l'] || options['n'] || options['o'] || options['g']
	colored := c.shell.ttyOut

	// How one name is shown.
	label := func(entry lsEntry) string {
		name := entry.name
		mark := ""
		if options['F'] || options['p'] {
			switch {
			case entry.node.Dir:
				mark = "/"
			case entry.node.Link != "" && options['F']:
				mark = "@"
			case entry.node.Mode&0o111 != 0 && options['F']:
				mark = "*"
			}
		}

		return name + mark
	}
	paint := func(entry lsEntry, text string) string {
		if !colored {
			return text
		}
		switch {
		case entry.node.Dir:
			return "\x1b[01;34m" + text + "\x1b[0m"
		case entry.node.Link != "":
			return "\x1b[01;36m" + text + "\x1b[0m"
		case entry.node.Mode&0o111 != 0:
			return "\x1b[01;32m" + text + "\x1b[0m"
		case strings.HasSuffix(entry.name, ".tar.gz") || strings.HasSuffix(entry.name, ".tgz") || strings.HasSuffix(entry.name, ".gz"):
			return "\x1b[01;31m" + text + "\x1b[0m"
		}

		return text
	}

	order := func(entries []lsEntry) {
		sort.SliceStable(entries, func(left int, right int) bool {
			first, second := entries[left], entries[right]
			switch {
			case options['t']:
				if !first.node.MTime.Equal(second.node.MTime) {
					return first.node.MTime.After(second.node.MTime)
				}
			case options['S']:
				if entrySize(first.node) != entrySize(second.node) {
					return entrySize(first.node) > entrySize(second.node)
				}
			}
			if sortKey(first.name) != sortKey(second.name) {
				return sortKey(first.name) < sortKey(second.name)
			}

			return first.name < second.name
		})
		if options['r'] {
			for left, right := 0, len(entries)-1; left < right; left, right = left+1, right-1 {
				entries[left], entries[right] = entries[right], entries[left]
			}
		}
	}

	// longBlock renders -l lines with every column as wide as its longest value, like the real ls.
	longBlock := func(entries []lsEntry) string {
		type row struct{ mode, links, owner, group, size, stamp, name string }
		rows, widths := []row{}, [4]int{}
		for _, entry := range entries {
			node := entry.node
			links := 1
			if node.Dir {
				links = 2
				for _, child := range machine.FS.Children(entry.full) {
					if inner := machine.FS.Lstat(strings.TrimSuffix(entry.full, "/") + "/" + child); inner != nil && inner.Dir {
						links++
					}
				}
			}
			size := strconv.Itoa(entrySize(node))
			if options['h'] {
				size = humanBytes(entrySize(node))
			}
			name := paint(entry, label(entry))
			if node.Link != "" {
				name += " -> " + node.Link
			}
			line := row{modeString(node), strconv.Itoa(links), node.Owner, node.Group, size, node.MTime.Format("Jan _2 15:04"), name}
			rows = append(rows, line)
			for position, value := range []string{line.links, line.owner, line.group, line.size} {
				widths[position] = max(widths[position], len(value))
			}
		}
		out := strings.Builder{}
		for _, line := range rows {
			out.WriteString(fmt.Sprintf("%s %*s %-*s %-*s %*s %s %s\n", line.mode, widths[0], line.links, widths[1], line.owner, widths[2], line.group, widths[3], line.size, line.stamp, line.name))
		}

		return out.String()
	}

	// shortLines lays names out in columns on a terminal, one per line otherwise.
	shortLines := func(entries []lsEntry) string {
		out := strings.Builder{}
		if !colored || options['1'] || len(entries) == 0 {
			for _, entry := range entries {
				out.WriteString(paint(entry, label(entry)) + "\n")
			}

			return out.String()
		}
		widths := make([]int, len(entries))
		for index, entry := range entries {
			widths[index] = utf8.RuneCountInString(label(entry))
		}
		for columns := min(len(entries), 40); columns >= 1; columns-- {
			rows := (len(entries) + columns - 1) / columns
			columnWidth := make([]int, columns)
			for index, width := range widths {
				column := index / rows
				columnWidth[column] = max(columnWidth[column], width)
			}
			total := 0
			for _, width := range columnWidth {
				total += width + 2
			}
			if total-2 > 120 && columns > 1 {
				continue
			}
			for row := 0; row < rows; row++ {
				for column := 0; column < columns; column++ {
					index := column*rows + row
					if index >= len(entries) {
						continue
					}
					text := paint(entries[index], label(entries[index]))
					if column < columns-1 && column*rows+row+rows < len(entries) {
						text += strings.Repeat(" ", columnWidth[column]-widths[index]+2)
					}
					out.WriteString(text)
				}
				out.WriteString("\n")
			}

			return out.String()
		}

		return out.String()
	}

	out, status := strings.Builder{}, 0
	var listDirectory func(display string, full string, header bool)
	listDirectory = func(display string, full string, header bool) {
		if !machine.access(c.eff, full, 4) {
			out.WriteString(fmt.Sprintf("ls: cannot open directory '%s': Permission denied\n", display))
			status = 2
			return
		}
		entries := []lsEntry{}
		if options['a'] {
			entries = append(entries, lsEntry{".", machine.FS.Get(full), full}, lsEntry{"..", machine.FS.Get(pathDir(full)), pathDir(full)})
			if entries[1].node == nil {
				entries[1].node = entries[0].node
			}
		}
		for _, name := range machine.FS.Children(full) {
			if strings.HasPrefix(name, ".") && !options['a'] && !options['A'] {
				continue
			}
			childPath := strings.TrimSuffix(full, "/") + "/" + name
			if child := machine.FS.Lstat(childPath); child != nil {
				entries = append(entries, lsEntry{name, child, childPath})
			}
		}
		order(entries)
		if header {
			out.WriteString(display + ":\n")
		}
		if long {
			blocks := 0
			for _, entry := range entries {
				blocks += (entrySize(entry.node) + 4095) / 4096 * 4
			}
			out.WriteString(fmt.Sprintf("total %d\n", blocks))
			out.WriteString(longBlock(entries))
		} else {
			out.WriteString(shortLines(entries))
		}
		if options['R'] {
			for _, entry := range entries {
				if entry.node.Dir && entry.name != "." && entry.name != ".." {
					out.WriteString("\n")
					listDirectory(strings.TrimSuffix(display, "/")+"/"+entry.name, entry.full, true)
				}
			}
		}
	}

	files, dirs := []lsEntry{}, []string{}
	displays := map[string]string{}
	for _, target := range targets {
		full := c.abs(target)
		if listing, handled := procFdListing(machine, c.eff, full, long); handled {
			out.WriteString(listing)
			continue
		}
		node := machine.FS.Lstat(full)
		if node == nil {
			out.WriteString(fmt.Sprintf("ls: cannot access '%s': No such file or directory\n", target))
			status = 2
			continue
		}
		if followed := machine.FS.Get(full); node.Link != "" && followed != nil && followed.Dir && !long && !options['d'] {
			node = followed
		}
		if node.Dir && !options['d'] {
			dirs = append(dirs, full)
			displays[full] = target
			continue
		}
		files = append(files, lsEntry{target, node, full})
	}
	order(files)
	if long {
		out.WriteString(longBlock(files))
	} else if len(files) > 0 {
		out.WriteString(shortLines(files))
	}
	sort.Strings(dirs)
	for index, full := range dirs {
		if index > 0 || len(files) > 0 {
			out.WriteString("\n")
		}
		listDirectory(displays[full], full, len(targets) > 1 || options['R'])
	}

	return result{out: out.String(), status: status}
}

// ---- head and tail ----

func headTail(c *cmd, head bool) result {
	name := map[bool]string{true: "head", false: "tail"}[head]
	count, fromStart, negative, byBytes := 10, false, false, false
	files := []string{}
	quiet := false
	setCount := func(spec string) *result {
		switch {
		case strings.HasPrefix(spec, "+"):
			fromStart, spec = true, spec[1:]
		case strings.HasPrefix(spec, "-"):
			negative, spec = true, spec[1:]
		}
		number, err := strconv.Atoi(spec)
		if err != nil || number < 0 {
			return &result{out: fmt.Sprintf("%s: invalid number of lines: '%s'\n", name, spec), status: 1}
		}
		count = number

		return nil
	}
	args := c.args
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "-n" || arg == "--lines":
			if index+1 >= len(args) {
				return result{out: fmt.Sprintf("%s: option requires an argument -- 'n'\n", name), status: 1}
			}
			index++
			if problem := setCount(args[index]); problem != nil {
				return *problem
			}
		case arg == "-c":
			byBytes = true
			if index+1 < len(args) {
				index++
				count, _ = strconv.Atoi(args[index])
			}
		case arg == "-q" || arg == "--quiet" || arg == "--silent":
			quiet = true
		case arg == "-f" || arg == "-F" || arg == "--follow":
		case strings.HasPrefix(arg, "-n") && len(arg) > 2:
			if problem := setCount(arg[2:]); problem != nil {
				return *problem
			}
		case strings.HasPrefix(arg, "--lines="):
			if problem := setCount(strings.TrimPrefix(arg, "--lines=")); problem != nil {
				return *problem
			}
		case regexp.MustCompile(`^-[0-9]+$`).MatchString(arg):
			count, _ = strconv.Atoi(arg[1:])
		case strings.HasPrefix(arg, "-") && len(arg) > 1:
			return result{out: fmt.Sprintf("%s: invalid option -- '%s'\nTry '%s --help' for more information.\n", name, strings.TrimPrefix(arg, "-"), name), status: 1}
		default:
			files = append(files, arg)
		}
	}
	cut := func(text string) string {
		if byBytes {
			if head {
				return text[:min(count, len(text))]
			}

			return text[max(0, len(text)-count):]
		}
		if text == "" {
			return ""
		}
		lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		total := len(lines)
		switch {
		case head && negative:
			lines = lines[:max(0, total-count)]
		case head:
			lines = lines[:min(count, total)]
		case fromStart:
			lines = lines[min(max(count-1, 0), total):]
		default:
			lines = lines[max(0, total-count):]
		}
		if len(lines) == 0 {
			return ""
		}

		return strings.Join(lines, "\n") + "\n"
	}
	if len(files) == 0 {
		return result{out: cut(c.stdin)}
	}
	out, status := strings.Builder{}, 0
	for position, file := range files {
		content, problem := c.read(file)
		if problem != "" {
			parts := strings.SplitN(problem, ": ", 2)
			out.WriteString(name + ": cannot open '" + file + "' for reading: " + parts[len(parts)-1] + "\n")
			status = 1
			continue
		}
		if len(files) > 1 && !quiet {
			if position > 0 {
				out.WriteString("\n")
			}
			out.WriteString("==> " + file + " <==\n")
		}
		out.WriteString(cut(content))
	}

	return result{out: out.String(), status: status}
}

// ---- find ----

func cmdFind(c *cmd) result {
	machine := c.machine()
	args := c.args
	roots := []string{}
	for len(args) > 0 && !strings.HasPrefix(args[0], "-") && args[0] != "!" && args[0] != "(" {
		roots, args = append(roots, args[0]), args[1:]
	}
	if len(roots) == 0 {
		roots = []string{"."}
	}

	type visit struct {
		display, full string
		node          *Node
		depth         int
	}
	tests := []func(visit) bool{}
	maxDepth, minDepth := 1<<30, 0
	deleteMatches := false
	var execArgs []string
	execBatch := false
	negate := false
	add := func(test func(visit) bool) {
		if negate {
			inner := test
			test = func(item visit) bool { return !inner(item) }
			negate = false
		}
		tests = append(tests, test)
	}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		next := func() string {
			index++
			if index < len(args) {
				return args[index]
			}

			return ""
		}
		switch arg {
		case "!", "-not":
			negate = true
		case "-name", "-iname":
			pattern := next()
			fold := arg == "-iname"
			add(func(item visit) bool {
				base, wanted := path.Base(item.full), pattern
				if fold {
					base, wanted = strings.ToLower(base), strings.ToLower(pattern)
				}
				ok, _ := path.Match(wanted, base)

				return ok
			})
		case "-type":
			kind := next()
			add(func(item visit) bool {
				switch kind {
				case "f":
					return !item.node.Dir && item.node.Link == ""
				case "d":
					return item.node.Dir
				case "l":
					return item.node.Link != ""
				}

				return false
			})
		case "-mtime", "-mmin", "-atime", "-ctime":
			spec := next()
			unit := 24.0
			if arg == "-mmin" {
				unit = 1.0 / 60
			}
			add(func(item visit) bool {
				age := machine.Now.Sub(item.node.MTime).Hours() / unit
				number, _ := strconv.Atoi(strings.TrimLeft(spec, "+-"))
				switch {
				case strings.HasPrefix(spec, "+"):
					return age > float64(number)
				case strings.HasPrefix(spec, "-"):
					return age < float64(number)
				}

				return int(age) == number
			})
		case "-size":
			spec := next()
			add(func(item visit) bool {
				unit := 512
				text := strings.TrimLeft(spec, "+-")
				if text != "" {
					switch text[len(text)-1] {
					case 'k':
						unit, text = 1024, text[:len(text)-1]
					case 'M':
						unit, text = 1024*1024, text[:len(text)-1]
					case 'G':
						unit, text = 1024*1024*1024, text[:len(text)-1]
					case 'c':
						unit, text = 1, text[:len(text)-1]
					}
				}
				number, _ := strconv.Atoi(text)
				blocks := (entrySize(item.node) + unit - 1) / unit
				switch {
				case strings.HasPrefix(spec, "+"):
					return blocks > number
				case strings.HasPrefix(spec, "-"):
					return blocks < number
				}

				return blocks == number
			})
		case "-user":
			name := next()
			add(func(item visit) bool { return item.node.Owner == name })
		case "-group":
			name := next()
			add(func(item visit) bool { return item.node.Group == name })
		case "-perm":
			spec := next()
			add(func(item visit) bool {
				wantText := strings.TrimLeft(spec, "-/")
				want, _ := strconv.ParseInt(wantText, 8, 32)
				switch {
				case strings.HasPrefix(spec, "-"):
					return item.node.Mode&int(want) == int(want)
				case strings.HasPrefix(spec, "/"):
					return item.node.Mode&int(want) != 0
				}

				return item.node.Mode&0o7777 == int(want)
			})
		case "-empty":
			add(func(item visit) bool {
				if item.node.Dir {
					return len(machine.FS.Children(item.full)) == 0
				}

				return entrySize(item.node) == 0
			})
		case "-maxdepth":
			maxDepth, _ = strconv.Atoi(next())
		case "-mindepth":
			minDepth, _ = strconv.Atoi(next())
		case "-delete":
			deleteMatches = true
		case "-print":
		case "-exec", "-execdir":
			execArgs = []string{}
			for index+1 < len(args) && args[index+1] != ";" && args[index+1] != "+" {
				index++
				execArgs = append(execArgs, args[index])
			}
			index++
			execBatch = index < len(args) && args[index] == "+"
		default:
			return result{out: fmt.Sprintf("find: unknown predicate `%s'\n", arg), status: 1}
		}
	}

	out, status := strings.Builder{}, 0
	matched := []string{}
	for _, root := range roots {
		start := c.abs(root)
		if !machine.FS.Exists(start) {
			out.WriteString(fmt.Sprintf("find: '%s': No such file or directory\n", root))
			status = 1
			continue
		}
		for _, full := range machine.FS.Under(start) {
			node := machine.FS.Lstat(full)
			if node == nil {
				continue
			}
			depth := strings.Count(strings.TrimPrefix(full, start), "/")
			if depth > maxDepth || depth < minDepth {
				continue
			}
			display := root
			if full != start {
				display = strings.TrimSuffix(root, "/") + strings.TrimPrefix(full, strings.TrimSuffix(start, "/"))
			}
			item := visit{display, full, node, depth}
			ok := true
			for _, test := range tests {
				if !test(item) {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
			switch {
			case deleteMatches:
				if full == start || !machine.canCreateIn(c.eff, pathDir(full)) {
					if full != start {
						out.WriteString(fmt.Sprintf("find: cannot delete '%s': Permission denied\n", display))
					}
					continue
				}
				machine.deleteNode(full)
			case execArgs != nil && !execBatch:
				words := []string{}
				for _, word := range execArgs {
					words = append(words, strings.ReplaceAll(word, "{}", display))
				}
				piece := c.shell.run(words, "", c.eff)
				out.WriteString(piece.out)
			case execArgs != nil:
				matched = append(matched, display)
			default:
				out.WriteString(display + "\n")
			}
		}
	}
	if execBatch && len(matched) > 0 {
		words := []string{}
		for _, word := range execArgs {
			if word == "{}" {
				words = append(words, matched...)
			} else {
				words = append(words, word)
			}
		}
		out.WriteString(c.shell.run(words, "", c.eff).out)
	}

	return result{out: out.String(), status: status}
}

// ---- sed ----

type sedCommand struct {
	from, to       int // line numbers; 0 means none, -1 means the last line
	fromRe, toRe   *regexp.Regexp
	name           byte
	pattern        *regexp.Regexp
	replacement    string
	global, print_ bool
	occurrence     int
	text           string
}

// sedRun runs a small sed program: s, d, p, a, i and c, with line, last-line, range and /regex/ addresses.
func sedRun(text string, scripts []string, quiet bool, extended bool) (string, string) {
	convert := func(pattern string) string {
		if extended {
			return pattern
		}

		return breToGo(pattern)
	}
	commands := []sedCommand{}
	for _, script := range scripts {
		for _, piece := range splitSedScript(script) {
			command, problem := parseSedCommand(piece, convert)
			if problem != "" {
				return "", problem
			}
			commands = append(commands, command)
		}
	}
	trailing := strings.HasSuffix(text, "\n") || text == ""
	lines := splitLines(text)
	out := []string{}
	inRange := make([]bool, len(commands))
	for index, line := range lines {
		number := index + 1
		deleted := false
		for position, command := range commands {
			if !sedMatches(command, line, number, len(lines), &inRange[position]) {
				continue
			}
			switch command.name {
			case 's':
				count := 0
				line = command.pattern.ReplaceAllStringFunc(line, func(found string) string {
					count++
					if command.global && (command.occurrence == 0 || count >= command.occurrence) || !command.global && count == max(command.occurrence, 1) {
						return command.pattern.ReplaceAllString(found, command.replacement)
					}

					return found
				})
				if command.print_ && count > 0 {
					out = append(out, line)
				}
			case 'd':
				deleted = true
			case 'p':
				out = append(out, line)
			case 'i':
				out = append(out, command.text)
			case 'c':
				out = append(out, command.text)
				deleted = true
			}
			if deleted {
				break
			}
		}
		if !deleted && !quiet {
			out = append(out, line)
		}
		for _, command := range commands {
			if command.name == 'a' && sedMatches(command, lines[index], number, len(lines), new(bool)) {
				out = append(out, command.text)
			}
		}
	}
	result := strings.Join(out, "\n")
	if len(out) > 0 && trailing {
		result += "\n"
	}

	return result, ""
}

var sedTextCommand = regexp.MustCompile(`^(?:\d+|\$|/(?:\\.|[^/])*/)?(?:,(?:\d+|\$|/(?:\\.|[^/])*/))?\s*[aic]\\?`)

func splitSedScript(script string) []string {
	pieces, current := []string{}, strings.Builder{}
	inSubstitute, delimiters := false, 0
	var delimiter byte
	for index := 0; index < len(script); index++ {
		character := script[index]
		if current.Len() == 0 && character == ' ' {
			continue
		}
		if character == '\\' && index+1 < len(script) {
			current.WriteByte(character)
			index++
			current.WriteByte(script[index])
			continue
		}
		if !inSubstitute && current.Len() > 0 && character == 's' && regexp.MustCompile(`^[0-9,$]*$|^/[^/]*/,?$`).MatchString(current.String()) && index+1 < len(script) {
			inSubstitute, delimiters, delimiter = true, 0, script[index+1]
		} else if !inSubstitute && current.Len() == 0 && character == 's' && index+1 < len(script) {
			inSubstitute, delimiters, delimiter = true, 0, script[index+1]
		}
		if inSubstitute && character == delimiter {
			delimiters++
			if delimiters == 3 {
				inSubstitute = false
			}
		}
		// The text of a, i and c runs to the end of the line, so a semicolon in it is just text.
		if character == ';' && !inSubstitute && sedTextCommand.MatchString(current.String()) {
			current.WriteByte(character)
			continue
		}
		if (character == ';' || character == '\n') && !inSubstitute {
			if strings.TrimSpace(current.String()) != "" {
				pieces = append(pieces, strings.TrimSpace(current.String()))
			}
			current.Reset()
			continue
		}
		current.WriteByte(character)
	}
	if strings.TrimSpace(current.String()) != "" {
		pieces = append(pieces, strings.TrimSpace(current.String()))
	}

	return pieces
}

func parseSedCommand(piece string, convert func(string) string) (sedCommand, string) {
	command := sedCommand{}
	rest := piece

	// Addresses: N, $, /regex/, and N,M or /a/,/b/.
	parseAddress := func() (int, *regexp.Regexp, bool) {
		switch {
		case rest != "" && rest[0] == '$':
			rest = rest[1:]

			return -1, nil, true
		case rest != "" && rest[0] >= '0' && rest[0] <= '9':
			end := 0
			for end < len(rest) && rest[end] >= '0' && rest[end] <= '9' {
				end++
			}
			number, _ := strconv.Atoi(rest[:end])
			rest = rest[end:]

			return number, nil, true
		case rest != "" && rest[0] == '/':
			end := 1
			for end < len(rest) && rest[end] != '/' {
				if rest[end] == '\\' {
					end++
				}
				end++
			}
			if end >= len(rest) {
				return 0, nil, false
			}
			expression, err := regexp.Compile(convert(rest[1:end]))
			if err != nil {
				return 0, nil, false
			}
			rest = rest[end+1:]

			return 0, expression, true
		}

		return 0, nil, false
	}
	if from, fromRe, ok := parseAddress(); ok {
		command.from, command.fromRe = from, fromRe
		if strings.HasPrefix(rest, ",") {
			rest = rest[1:]
			if to, toRe, ok := parseAddress(); ok {
				command.to, command.toRe = to, toRe
			} else {
				return command, "-e expression #1, char 0: unexpected `,'"
			}
		}
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return command, "-e expression #1, char 0: missing command"
	}
	command.name = rest[0]
	switch command.name {
	case 's':
		pattern, replacementText, flags, ok := parseSubstitute(rest)
		if !ok {
			return command, "-e expression #1, char " + strconv.Itoa(len(piece)) + ": unterminated `s' command"
		}
		expression, err := regexp.Compile(convert(pattern))
		if strings.Contains(flags, "I") || strings.Contains(flags, "i") {
			expression, err = regexp.Compile("(?i)" + convert(pattern))
		}
		if err != nil {
			return command, "-e expression #1, char 0: invalid regular expression"
		}
		command.pattern = expression
		command.replacement = sedReplacement(replacementText)
		command.global = strings.Contains(flags, "g")
		command.print_ = strings.Contains(flags, "p")
		digits := strings.Trim(strings.NewReplacer("g", "", "p", "", "i", "", "I", "").Replace(flags), " ")
		command.occurrence, _ = strconv.Atoi(digits)
	case 'd', 'p':
	case 'a', 'i', 'c':
		text := strings.TrimLeft(rest[1:], " ")
		if strings.HasPrefix(text, "\\") {
			// a\ keeps the spaces after the backslash, as GNU sed does.
			command.text = strings.TrimPrefix(text, "\\")
		} else {
			command.text = strings.TrimSpace(text)
		}
	default:
		return command, "-e expression #1, char 1: unknown command: `" + string(command.name) + "'"
	}

	return command, ""
}

// sedReplacement turns a sed replacement (\1, &, \n) into a Go template.
func sedReplacement(text string) string {
	out := strings.Builder{}
	for index := 0; index < len(text); index++ {
		switch {
		case text[index] == '\\' && index+1 < len(text):
			index++
			switch {
			case text[index] >= '0' && text[index] <= '9':
				out.WriteString("${" + string(text[index]) + "}")
			case text[index] == 'n':
				out.WriteString("\n")
			case text[index] == 't':
				out.WriteString("\t")
			case text[index] == '&':
				out.WriteString("&")
			case text[index] == '$':
				out.WriteString("$$")
			default:
				out.WriteByte(text[index])
			}
		case text[index] == '&':
			out.WriteString("${0}")
		case text[index] == '$':
			out.WriteString("$$")
		default:
			out.WriteByte(text[index])
		}
	}

	return out.String()
}

func sedMatches(command sedCommand, line string, number int, last int, active *bool) bool {
	if command.from == 0 && command.fromRe == nil {
		return true
	}
	startsHere := func() bool {
		if command.fromRe != nil {
			return command.fromRe.MatchString(line)
		}
		if command.from == -1 {
			return number == last
		}

		return number == command.from
	}
	if command.to == 0 && command.toRe == nil {
		return startsHere()
	}
	if *active {
		switch {
		case command.toRe != nil:
			if command.toRe.MatchString(line) {
				*active = false
			}
		case command.to == -1:
		default:
			if number >= command.to {
				*active = false
			}
		}

		return true
	}
	if startsHere() {
		*active = command.toRe != nil || command.to == -1 || command.to > number

		return true
	}

	return false
}
