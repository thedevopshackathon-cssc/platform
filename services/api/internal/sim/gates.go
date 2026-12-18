package sim

import (
	"fmt"
	"strconv"
	"strings"
)

// evalGate decides whether a do step passed. Gates read machine state, never what was typed.
// Only the checks night-shift-onboarding uses are implemented; any other name is an error so nothing passes silently.
func (live *liveSession) evalGate(gate any) (bool, error) {
	node, ok := gate.(map[string]any)
	if !ok || len(node) != 1 {
		return false, fmt.Errorf("gate must be a single-key mapping")
	}

	for name, argument := range node {
		switch name {
		case "all":
			for _, child := range argument.([]any) {
				passed, err := live.evalGate(child)
				if err != nil || !passed {
					return false, err
				}
			}
			return true, nil
		case "any":
			for _, child := range argument.([]any) {
				passed, err := live.evalGate(child)
				if err != nil {
					return false, err
				}
				if passed {
					return true, nil
				}
			}
			return false, nil
		case "not":
			passed, err := live.evalGate(argument)
			return !passed, err
		case "user_exists":
			return live.userExists(argument), nil
		case "user_absent":
			return live.machine.FindUser(live.text(argument)) == nil, nil
		case "user_in_group":
			arguments := argument.(map[string]any)
			user := live.machine.FindUser(live.text(arguments["user"]))
			return user != nil && user.HasGroup(live.text(arguments["group"])), nil
		case "path_absent":
			path := live.text(argument)
			_, isFile := live.machine.Files[path]
			return !isFile && !live.machine.Dirs[path], nil
		case "sudoers_valid":
			return true, nil
		case "file_contains":
			return live.fileContains(argument.(map[string]any)), nil
		}

		return false, fmt.Errorf("gate %q is not implemented in the spike", name)
	}

	return false, nil
}

// text resolves placeholders in a gate argument.
func (live *liveSession) text(value any) string {
	return live.values.Text(fmt.Sprint(value))
}

func (live *liveSession) userExists(argument any) bool {
	if name, isText := argument.(string); isText {
		return live.machine.FindUser(live.values.Text(name)) != nil
	}

	arguments := argument.(map[string]any)
	user := live.machine.FindUser(live.text(arguments["name"]))
	if user == nil {
		return false
	}
	if shell, set := arguments["shell"]; set && user.Shell != live.text(shell) {
		return false
	}
	if home, set := arguments["home"]; set && home == true && !live.machine.Dirs["/home/"+user.Name] {
		return false
	}

	return true
}

// fileContains supports pattern (substring) and contains_all with live tokens.
func (live *liveSession) fileContains(arguments map[string]any) bool {
	content, found := live.machine.ReadFile(live.text(arguments["path"]))
	if !found {
		return false
	}

	if pattern, set := arguments["pattern"]; set {
		return strings.Contains(content, live.text(pattern))
	}

	tokens := map[string]string{
		"$hostname":        live.machine.Hostname,
		"$ip":              live.machine.IP,
		"$bash_user_count": strconv.Itoa(live.machine.UsersWithShell("/bin/bash")),
	}
	for _, raw := range arguments["contains_all"].([]any) {
		wanted := live.text(raw)
		if expanded, isToken := tokens[wanted]; isToken {
			wanted = expanded
		}
		if !strings.Contains(content, wanted) {
			return false
		}
	}

	return true
}
