package sim

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// grepOptions are the settings of one grep run.
type grepOptions struct {
	quiet, count, ignoreCase, invert, recursive, extended, fixed bool
	number, names, namesOff, onlyMatch, word, line, suppress     bool
	listFiles, listMissing                                       bool
	before, after, maxCount                                      int
}

func cmdGrep(c *cmd) result {
	options := grepOptions{maxCount: -1}
	patterns, positional := []string{}, []string{}
	args := c.args
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if len(positional) > 0 || !strings.HasPrefix(arg, "-") || len(arg) == 1 {
			positional = append(positional, arg)
			continue
		}
		if strings.HasPrefix(arg, "--") {
			switch name, value, _ := strings.Cut(arg, "="); name {
			case "--ignore-case":
				options.ignoreCase = true
			case "--invert-match":
				options.invert = true
			case "--recursive":
				options.recursive = true
			case "--line-number":
				options.number = true
			case "--count":
				options.count = true
			case "--quiet", "--silent":
				options.quiet = true
			case "--files-with-matches":
				options.listFiles = true
			case "--word-regexp":
				options.word = true
			case "--only-matching":
				options.onlyMatch = true
			case "--extended-regexp":
				options.extended = true
			case "--fixed-strings":
				options.fixed = true
			case "--regexp":
				patterns = append(patterns, value)
			case "--color", "--colour", "--no-messages", "--with-filename", "--binary-files", "--exclude-dir", "--include", "--exclude":
			default:
				return result{out: fmt.Sprintf("grep: unrecognized option '%s'\nUsage: grep [OPTION]... PATTERNS [FILE]...\nTry 'grep --help' for more information.\n", arg), status: 2}
			}
			continue
		}
		letters := []rune(arg[1:])
		for position := 0; position < len(letters); position++ {
			// Flags that take a value read the rest of the word or the next word.
			valued := func() string {
				rest := string(letters[position+1:])
				position = len(letters)
				if rest != "" {
					return rest
				}
				if index+1 < len(args) {
					index++

					return args[index]
				}

				return ""
			}
			switch letters[position] {
			case 'q':
				options.quiet = true
			case 'c':
				options.count = true
			case 'i', 'y':
				options.ignoreCase = true
			case 'v':
				options.invert = true
			case 'E', 'P':
				options.extended = true
			case 'F':
				options.fixed = true
			case 'r', 'R':
				options.recursive = true
			case 'n':
				options.number = true
			case 'H':
				options.names = true
			case 'h':
				options.namesOff = true
			case 'o':
				options.onlyMatch = true
			case 'w':
				options.word = true
			case 'x':
				options.line = true
			case 's':
				options.suppress = true
			case 'l':
				options.listFiles = true
			case 'L':
				options.listMissing = true
			case 'I', 'a':
			case 'e':
				patterns = append(patterns, valued())
			case 'A':
				options.after, _ = strconv.Atoi(valued())
			case 'B':
				options.before, _ = strconv.Atoi(valued())
			case 'C':
				options.before, _ = strconv.Atoi(valued())
				options.after = options.before
			case 'm':
				options.maxCount, _ = strconv.Atoi(valued())
			default:
				return result{out: fmt.Sprintf("grep: invalid option -- '%c'\nUsage: grep [OPTION]... PATTERNS [FILE]...\nTry 'grep --help' for more information.\n", letters[position]), status: 2}
			}
		}
	}
	if len(patterns) == 0 {
		if len(positional) == 0 {
			return result{out: "Usage: grep [OPTION]... PATTERNS [FILE]...\nTry 'grep --help' for more information.\n", status: 2}
		}
		patterns, positional = []string{positional[0]}, positional[1:]
	}

	// Build one expression from every pattern.
	pieces := []string{}
	for _, pattern := range patterns {
		switch {
		case options.fixed:
			pattern = regexp.QuoteMeta(pattern)
		case !options.extended:
			pattern = breToGo(pattern)
		}
		pieces = append(pieces, pattern)
	}
	joined := strings.Join(pieces, "|")
	if options.word {
		joined = `\b(?:` + joined + `)\b`
	}
	if options.line {
		joined = `^(?:` + joined + `)$`
	}
	if options.ignoreCase {
		joined = "(?i)" + joined
	}
	expression, err := regexp.Compile(joined)
	if err != nil {
		return result{out: "grep: Invalid regular expression\n", status: 2}
	}

	// Collect the inputs: files, a folder tree for -r, or the piped text.
	type input struct{ name, text string }
	inputs, problems := []input{}, strings.Builder{}
	status := 1
	switch {
	case len(positional) == 0 && options.recursive:
		positional = []string{"."}
		fallthrough
	case len(positional) > 0:
		for _, name := range positional {
			full := c.abs(name)
			node := c.machine().FS.Get(full)
			if node != nil && node.Dir {
				if !options.recursive {
					if !options.suppress {
						problems.WriteString(fmt.Sprintf("grep: %s: Is a directory\n", name))
					}
					continue
				}
				found := c.machine().FS.Under(full)
				sort.Strings(found)
				for _, child := range found {
					if inner := c.machine().FS.Get(child); inner != nil && !inner.Dir {
						shown := child
						if name != "." && !strings.HasPrefix(name, "/") {
							shown = strings.TrimSuffix(name, "/") + strings.TrimPrefix(child, full)
						} else if name == "." {
							shown = "./" + strings.TrimPrefix(strings.TrimPrefix(child, full), "/")
						}
						if text, problem := c.read(child); problem == "" {
							inputs = append(inputs, input{shown, text})
						} else if !options.suppress {
							problems.WriteString("grep: " + shown + ": Permission denied\n")
							status = 2
						}
					}
				}
				continue
			}
			text, problem := c.read(name)
			if problem != "" {
				if !options.suppress {
					problems.WriteString("grep: " + problem + "\n")
				}
				status = 2
				continue
			}
			inputs = append(inputs, input{name, text})
		}
	default:
		inputs = append(inputs, input{"(standard input)", c.stdin})
	}

	showNames := (len(positional) > 1 || options.recursive || options.names) && !options.namesOff
	out, matchedAny := strings.Builder{}, false
	for _, source := range inputs {
		lines := splitLines(source.text)
		if source.text != "" && strings.TrimSuffix(source.text, "\n") == "" {
			lines = []string{""}
		}
		prefix := func(number int, separator string) string {
			text := ""
			if showNames {
				text += source.name + separator
			}
			if options.number {
				text += strconv.Itoa(number) + separator
			}

			return text
		}
		matched := []bool{}
		total := 0
		for _, line := range lines {
			hit := expression.MatchString(line) != options.invert
			if hit && options.maxCount >= 0 && total >= options.maxCount {
				hit = false
			}
			if hit {
				total++
			}
			matched = append(matched, hit)
		}
		if total > 0 {
			matchedAny = true
		}
		switch {
		case options.quiet:
			continue
		case options.listFiles:
			if total > 0 {
				out.WriteString(source.name + "\n")
			}
			continue
		case options.listMissing:
			if total == 0 {
				out.WriteString(source.name + "\n")
			}
			continue
		case options.count:
			if showNames {
				out.WriteString(source.name + ":")
			}
			out.WriteString(strconv.Itoa(total) + "\n")
			continue
		}
		lastShown := -1
		for index, line := range lines {
			show, separator := matched[index], ":"
			if !show {
				// Context lines around a match.
				for near := max(0, index-options.after); near <= min(len(lines)-1, index+options.before); near++ {
					if matched[near] && near != index && (near < index && index-near <= options.after || near > index && near-index <= options.before) {
						show, separator = true, "-"
						break
					}
				}
			}
			if !show {
				continue
			}
			if (options.before > 0 || options.after > 0) && lastShown >= 0 && index > lastShown+1 {
				out.WriteString("--\n")
			}
			lastShown = index
			if options.onlyMatch && separator == ":" && !options.invert {
				for _, piece := range expression.FindAllString(line, -1) {
					out.WriteString(prefix(index+1, ":") + piece + "\n")
				}
				continue
			}
			out.WriteString(prefix(index+1, separator) + line + "\n")
		}
	}
	if matchedAny && status != 2 {
		status = 0
	} else if matchedAny {
		status = 2
	}

	return result{out: problems.String() + out.String(), status: status}
}

func cmdWc(c *cmd) result {
	flags, files := splitFlags(c.args, "")
	type counts struct{ lines, words, bytes, chars int }
	measure := func(text string) counts {
		return counts{strings.Count(text, "\n"), len(strings.Fields(text)), len(text), len([]rune(text))}
	}
	_, wantLines := flags['l']
	_, wantWords := flags['w']
	_, wantBytes := flags['c']
	_, wantChars := flags['m']
	if !wantLines && !wantWords && !wantBytes && !wantChars {
		wantLines, wantWords, wantBytes = true, true, true
	}
	render := func(value counts, name string) string {
		out := strings.Builder{}
		single := 0
		for _, wanted := range []bool{wantLines, wantWords, wantBytes, wantChars} {
			if wanted {
				single++
			}
		}
		add := func(wanted bool, number int) {
			if !wanted {
				return
			}
			if single == 1 && name == "" {
				out.WriteString(strconv.Itoa(number))

				return
			}
			out.WriteString(fmt.Sprintf("%7d", number))
		}
		add(wantLines, value.lines)
		add(wantWords, value.words)
		add(wantBytes, value.bytes)
		add(wantChars, value.chars)
		if name != "" {
			out.WriteString(" " + name)
		}

		return out.String() + "\n"
	}
	if len(files) == 0 {
		return result{out: render(measure(c.stdin), "")}
	}
	out, status, total := strings.Builder{}, 0, counts{}
	for _, name := range files {
		content, problem := c.read(name)
		if problem != "" {
			out.WriteString("wc: " + problem + "\n")
			status = 1
			continue
		}
		value := measure(content)
		total = counts{total.lines + value.lines, total.words + value.words, total.bytes + value.bytes, total.chars + value.chars}
		out.WriteString(render(value, name))
	}
	if len(files) > 1 {
		out.WriteString(render(total, "total"))
	}

	return result{out: out.String(), status: status}
}
