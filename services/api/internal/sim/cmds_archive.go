package sim

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

func cmdTar(c *cmd) result {
	machine := c.machine()
	mode := ""
	archive := ""
	directory := c.shell.cwd
	members := []string{}
	args := c.args
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "-C" && index+1 < len(args):
			index++
			directory = c.abs(args[index])
		case strings.HasPrefix(arg, "-") || (index == 0 && !strings.Contains(arg, "/")):
			letters := strings.TrimPrefix(arg, "-")
			for _, letter := range letters {
				switch letter {
				case 't', 'x', 'c':
					mode = string(letter)
				case 'f':
					if index+1 < len(args) {
						index++
						archive = c.abs(args[index])
					}
				case 'z', 'v':
				default:
					return result{out: fmt.Sprintf("tar: Unknown option '%c'\n", letter), status: 2}
				}
			}
		default:
			members = append(members, arg)
		}
	}
	if mode == "" || archive == "" {
		return result{out: "tar: You must specify one of the '-Acdtrux', '--delete' or '--test-label' options\n", status: 2}
	}

	switch mode {
	case "t", "x":
		node := machine.FS.Get(archive)
		if node == nil {
			return result{out: fmt.Sprintf("tar (child): %s: Cannot open: No such file or directory\n", archive), status: 2}
		}
		if node.Archive == nil {
			return result{out: "\ngzip: stdin: not in gzip format\ntar: Child returned status 1\n", status: 2}
		}
		if !machine.access(c.eff, archive, 4) {
			return result{out: fmt.Sprintf("tar (child): %s: Cannot open: Permission denied\n", archive), status: 2}
		}
		if mode == "t" {
			out := strings.Builder{}
			for _, member := range node.Archive {
				out.WriteString(member.Name + "\n")
			}

			return result{out: out.String()}
		}
		for _, member := range node.Archive {
			target := path.Join(directory, member.Name)
			if !machine.canCreateIn(c.eff, nearestDir(machine, pathDir(target))) {
				return result{out: fmt.Sprintf("tar: %s: Cannot open: Permission denied\n", member.Name), status: 2}
			}
			machine.FS.MkdirAll(pathDir(target), "root", "root", 0o755, machine.Now)
			if err := machine.FS.Put(target, &Node{Content: member.Content, Owner: c.eff, Group: c.eff, Mode: 0o644, MTime: machine.Now}); err != nil {
				return result{out: fmt.Sprintf("tar: %s: Cannot write: %s\n", member.Name, err.Error()), status: 2}
			}
		}

		return result{}
	}

	// Create an archive from files below the folder.
	if len(members) == 0 {
		return result{out: "tar: Cowardly refusing to create an empty archive\n", status: 2}
	}
	if !machine.canCreateIn(c.eff, pathDir(archive)) {
		return result{out: fmt.Sprintf("tar (child): %s: Cannot open: Permission denied\n", archive), status: 2}
	}
	created := []ArchiveMember{}
	warning := ""
	for _, member := range members {
		source := path.Join(directory, member)
		if strings.HasPrefix(member, "/") {
			source = path.Clean(member)
		}
		if !machine.FS.Exists(source) {
			return result{out: fmt.Sprintf("tar: %s: Cannot stat: No such file or directory\n", member), status: 2}
		}
		for _, name := range machine.FS.Under(source) {
			node := machine.FS.Lstat(name)
			if node == nil || node.Dir || node.Link != "" {
				continue
			}
			if !machine.access(c.eff, name, 4) {
				return result{out: fmt.Sprintf("tar: %s: Cannot open: Permission denied\n", name), status: 2}
			}
			stored := strings.TrimPrefix(name, strings.TrimSuffix(directory, "/")+"/")
			if strings.HasPrefix(member, "/") {
				stored = strings.TrimPrefix(name, "/")
				warning = "tar: Removing leading `/' from member names\n"
			}
			created = append(created, ArchiveMember{Name: stored, Content: node.Content})
		}
	}
	if err := machine.FS.Put(archive, &Node{Archive: created, Owner: c.eff, Group: c.eff, Mode: 0o644, MTime: machine.Now, ExtraKB: 1}); err != nil {
		return result{out: "tar: " + err.Error() + "\n", status: 2}
	}

	return result{out: warning}
}

// nearestDir returns the closest existing ancestor folder, so extraction can check where files would first be created.
func nearestDir(machine *Machine, name string) string {
	for name != "/" && !machine.FS.Exists(name) {
		name = pathDir(name)
	}

	return name
}

// cmdSed supports s/a/b/[g], /pattern/d, -i, -e and a file or stdin.
func cmdSed(c *cmd) result {
	inPlace, extended, quiet := false, false, false
	scripts := []string{}
	files := []string{}
	for index := 0; index < len(c.args); index++ {
		arg := c.args[index]
		switch {
		case arg == "-i":
			inPlace = true
		case arg == "-E" || arg == "-r":
			extended = true
		case arg == "-n" || arg == "--quiet" || arg == "--silent":
			quiet = true
		case arg == "-s" || arg == "--regexp-extended" && false:
		case arg == "-e" && index+1 < len(c.args):
			index++
			scripts = append(scripts, c.args[index])
		case len(scripts) == 0:
			scripts = append(scripts, arg)
		default:
			files = append(files, arg)
		}
	}
	if len(scripts) == 0 {
		return result{out: "Usage: sed [OPTION]... {script-only-if-no-other-script} [input-file]...\n", status: 1}
	}
	machine := c.machine()
	transform := func(text string) (string, string) {
		return sedRun(text, scripts, quiet, extended)
	}

	if len(files) == 0 {
		text, problem := transform(c.stdin)
		if problem != "" {
			return result{out: "sed: " + problem + "\n", status: 1}
		}

		return result{out: text}
	}
	out := strings.Builder{}
	for _, file := range files {
		content, problem := c.read(file)
		if problem != "" {
			return result{out: "sed: can't read " + file + ": " + strings.SplitN(problem, ": ", 2)[1] + "\n", status: 2}
		}
		text, problem := transform(content)
		if problem != "" {
			return result{out: "sed: " + problem + "\n", status: 1}
		}
		if !inPlace {
			out.WriteString(text)
			continue
		}
		full := c.abs(file)
		if !machine.access(c.eff, full, 2) || !machine.canCreateIn(c.eff, pathDir(full)) && c.eff != "root" {
			return result{out: fmt.Sprintf("sed: couldn't open temporary file %s/sedXXXXXX: Permission denied\n", pathDir(full)), status: 4}
		}
		if err := machine.WriteFile(full, text, c.eff); err != nil {
			return result{out: "sed: " + err.Error() + "\n", status: 4}
		}
	}

	return result{out: out.String()}
}

// parseSubstitute splits s/pattern/replacement/flags on the delimiter character, honouring backslash escapes.
func parseSubstitute(script string) (string, string, string, bool) {
	if len(script) < 4 || script[0] != 's' {
		return "", "", "", false
	}
	delimiter := script[1]
	parts := []string{}
	current := strings.Builder{}
	for index := 2; index < len(script); index++ {
		character := script[index]
		if character == '\\' && index+1 < len(script) {
			if script[index+1] == delimiter {
				current.WriteByte(delimiter)
			} else {
				current.WriteByte(character)
				current.WriteByte(script[index+1])
			}
			index++
			continue
		}
		if character == delimiter {
			parts = append(parts, current.String())
			current.Reset()
			continue
		}
		current.WriteByte(character)
	}
	parts = append(parts, current.String())
	if len(parts) != 3 {
		return "", "", "", false
	}

	return parts[0], parts[1], parts[2], true
}

func applySed(text string, script string, extended bool) (string, string) {
	convert := func(pattern string) string {
		if extended {
			return pattern
		}

		return breToGo(pattern)
	}
	if pattern, replacementText, flags, ok := parseSubstitute(script); ok {
		expression, err := regexp.Compile(convert(pattern))
		if err != nil {
			return "", "-e expression #1, char 0: invalid regular expression"
		}
		replacement := strings.NewReplacer(`\n`, "\n", `\t`, "\t").Replace(replacementText)
		lines := strings.Split(text, "\n")
		for index, line := range lines {
			if strings.Contains(flags, "g") {
				lines[index] = expression.ReplaceAllString(line, replacement)
			} else if location := expression.FindStringIndex(line); location != nil {
				lines[index] = line[:location[0]] + replacement + line[location[1]:]
			}
		}

		return strings.Join(lines, "\n"), ""
	}
	if strings.HasPrefix(script, "/") && strings.HasSuffix(script, "/d") {
		expression, err := regexp.Compile(convert(strings.TrimSuffix(strings.TrimPrefix(script, "/"), "/d")))
		if err != nil {
			return "", "-e expression #1, char 0: invalid regular expression"
		}
		kept := []string{}
		lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		for _, line := range lines {
			if !expression.MatchString(line) {
				kept = append(kept, line)
			}
		}
		result := strings.Join(kept, "\n")
		if len(kept) > 0 && strings.HasSuffix(text, "\n") {
			result += "\n"
		}

		return result, ""
	}

	return "", "-e expression #1, char 1: unknown command: `" + script[:min(1, len(script))] + "'"
}

// breToGo turns a POSIX basic regular expression (what grep and sed use by default) into Go syntax.
// In basic syntax \( \) \{ \} \| \? \+ are operators and the bare characters are literal.
func breToGo(pattern string) string {
	out := strings.Builder{}
	inBracket := false
	runes := []rune(pattern)
	for index := 0; index < len(runes); index++ {
		character := runes[index]
		switch {
		case inBracket:
			out.WriteRune(character)
			if character == ']' {
				inBracket = false
			}
		case character == '[':
			inBracket = true
			out.WriteRune(character)
		case character == '\\' && index+1 < len(runes):
			index++
			if strings.ContainsRune("(){}|?+", runes[index]) {
				out.WriteRune(runes[index])
			} else {
				out.WriteRune(character)
				out.WriteRune(runes[index])
			}
		case strings.ContainsRune("(){}|?+", character):
			out.WriteRune('\\')
			out.WriteRune(character)
		default:
			out.WriteRune(character)
		}
	}

	return out.String()
}
