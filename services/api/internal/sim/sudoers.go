package sim

import (
	"fmt"
	"regexp"
	"strings"
)

type sudoRule struct {
	Who      string // user name or %group
	Commands []string
}

var (
	sudoRulePattern = regexp.MustCompile(`^(%?[A-Za-z0-9_.-]+)\s+ALL=\([^)]*\)\s*(?:NOPASSWD:\s*)?(.+)$`)
	sudoOtherLine   = regexp.MustCompile(`^(Defaults\b.*|#includedir.*|#include.*|User_Alias.*|Cmnd_Alias.*)$`)
)

// sudoFiles lists /etc/sudoers and every file in /etc/sudoers.d.
func (machine *Machine) sudoFiles() []string {
	return append([]string{"/etc/sudoers"}, machine.FS.Glob("/etc/sudoers.d", "*")...)
}

// sudoRules parses every rule. The second result lists lines that do not parse, as "file:line".
func (machine *Machine) sudoRules() ([]sudoRule, []string) {
	rules := []sudoRule{}
	problems := []string{}
	for _, file := range machine.sudoFiles() {
		content, _ := machine.ReadFile(file)
		for number, line := range strings.Split(content, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || (strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "#include")) || sudoOtherLine.MatchString(line) {
				continue
			}
			match := sudoRulePattern.FindStringSubmatch(line)
			if match == nil {
				problems = append(problems, fmt.Sprintf("%s: syntax error near line %d", file, number+1))
				continue
			}
			commands := []string{}
			for _, part := range strings.Split(match[2], ",") {
				commands = append(commands, strings.TrimSpace(part))
			}
			rules = append(rules, sudoRule{Who: match[1], Commands: commands})
		}
	}

	return rules, problems
}

// rulesFor returns the rules that apply to a user, directly or through a group.
func (machine *Machine) rulesFor(userName string) []sudoRule {
	user := machine.FindUser(userName)
	rules, _ := machine.sudoRules()
	matched := []sudoRule{}
	for _, rule := range rules {
		if rule.Who == userName || (strings.HasPrefix(rule.Who, "%") && user != nil && user.HasGroup(strings.TrimPrefix(rule.Who, "%"))) {
			matched = append(matched, rule)
		}
	}

	return matched
}

func (machine *Machine) userHasSudo(userName string) bool {
	for _, rule := range machine.rulesFor(userName) {
		for _, command := range rule.Commands {
			if command == "ALL" {
				return true
			}
		}
	}

	return false
}

// userSudoLimited is true when the user has rules, none grant ALL, and every command equals the given one.
func (machine *Machine) userSudoLimited(userName string, command string) bool {
	rules := machine.rulesFor(userName)
	if len(rules) == 0 {
		return false
	}
	for _, rule := range rules {
		for _, granted := range rule.Commands {
			if granted != command {
				return false
			}
		}
	}

	return true
}

// hasSudo reports whether a user may run a command through sudo.
func (machine *Machine) hasSudo(userName string, args []string) bool {
	if userName == "root" {
		return true
	}
	program := strings.Fields(commandPath(args))[0]
	for _, rule := range machine.rulesFor(userName) {
		for _, granted := range rule.Commands {
			if granted == "ALL" || granted == program {
				return true
			}
		}
	}

	return false
}

func (machine *Machine) sudoersValid() bool {
	_, problems := machine.sudoRules()
	return len(problems) == 0
}
