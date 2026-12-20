package sim

import (
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// evalGate decides whether a do step passed. Gates read machine state, never what was typed.
func (live *liveSession) evalGate(gate any) (bool, error) {
	node, ok := gate.(map[string]any)
	if !ok || len(node) != 1 {
		return false, fmt.Errorf("gate must be a single-key mapping")
	}
	for name, argument := range node {
		return live.leaf(name, argument)
	}

	return false, nil
}

func (live *liveSession) text(value any) string { return live.values.Text(fmt.Sprint(value)) }

func (live *liveSession) args(value any) map[string]any {
	arguments, _ := value.(map[string]any)
	return arguments
}

func (live *liveSession) leaf(name string, argument any) (bool, error) {
	machine := live.machine
	arguments := live.args(argument)
	if handled, passed := live.dockerLeaf(name, argument); handled {
		return passed, nil
	}
	if handled, passed := live.k8sLeaf(name, argument); handled {
		return passed, nil
	}
	if handled, passed := live.repoLeaf(name, argument); handled {
		return passed, nil
	}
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
		return machine.FindUser(live.text(argument)) == nil, nil
	case "user_in_group":
		user := machine.FindUser(live.text(arguments["user"]))
		return user != nil && user.HasGroup(live.text(arguments["group"])), nil
	case "user_has_sudo":
		return machine.userHasSudo(live.text(argument)), nil
	case "user_sudo_limited":
		return machine.userSudoLimited(live.text(arguments["user"]), live.text(arguments["command"])), nil
	case "sudoers_valid":
		return machine.sudoersValid(), nil

	case "path_absent":
		return !machine.FS.Exists(live.text(argument)), nil
	case "file_exists":
		return machine.FS.Exists(live.text(argument)), nil
	case "path_executable":
		node := machine.FS.Get(live.text(argument))
		return node != nil && !node.Dir && node.Mode&0o111 != 0, nil
	case "path_mode":
		node := machine.FS.Get(live.text(arguments["path"]))
		return node != nil && node.Mode == mustMode(live.text(arguments["mode"]), -1), nil
	case "path_owner":
		node := machine.FS.Get(live.text(arguments["path"]))
		if node == nil || node.Owner != live.text(arguments["owner"]) {
			return false, nil
		}
		group, hasGroup := arguments["group"]

		return !hasGroup || node.Group == live.text(group), nil
	case "no_world_writable":
		for _, name := range machine.FS.Under(live.text(argument)) {
			if node := machine.FS.Lstat(name); node.Link == "" && node.Mode&0o002 != 0 {
				return false, nil
			}
		}

		return true, nil
	case "file_unchanged":
		name := live.text(argument)
		content, found := machine.ReadFile(name)
		return found && hash(content) == machine.Baseline[name], nil
	case "file_contains":
		return live.fileContains(arguments), nil
	case "line_endings":
		content, found := machine.ReadFile(live.text(arguments["path"]))
		return found && !strings.Contains(content, "\r"), nil
	case "archive_contains":
		node := machine.FS.Get(live.text(arguments["path"]))
		if node == nil {
			return false, nil
		}
		for _, member := range node.Archive {
			if member.Name == live.text(arguments["member"]) {
				return true, nil
			}
		}

		return false, nil
	case "command_on_path":
		shell := newShell(machine)
		found, ok := shell.lookup(live.text(argument))
		if !ok {
			return false, nil
		}
		if _, builtin := builtins[live.text(argument)]; builtin {
			return true, nil
		}

		return machine.access("learner", found, 1), nil
	case "command_output":
		output := newShell(machine).Exec(live.text(arguments["run"]))
		return strings.Contains(output, live.text(arguments["contains"])), nil

	case "can_create_file":
		directory := live.text(arguments["path"])
		if !machine.canCreateIn(live.text(arguments["as_user"]), directory) {
			return false, nil
		}
		// A full filesystem, or one out of inodes, refuses new files too.
		usedKB, capKB, usedInodes, capInodes, _ := machine.DiskUsage(directory)
		return usedKB < capKB && usedInodes < capInodes, nil
	case "user_locked":
		user := machine.FindUser(live.text(argument))
		return user != nil && user.Locked, nil
	case "user_sudo_none":
		return len(machine.rulesFor(live.text(argument))) == 0, nil
	case "disk_free":
		usedKB, capKB, _, _, _ := machine.DiskUsage(live.text(arguments["path"]))
		return capKB-usedKB >= asInt(arguments["min_mb"], live.values)*1024, nil
	case "inodes_free":
		_, _, usedInodes, capInodes, _ := machine.DiskUsage(live.text(arguments["path"]))
		return capInodes-usedInodes >= asInt(arguments["min"], live.values), nil

	case "process_alive":
		return len(machine.ProcsByName(live.text(argument))) > 0, nil
	case "process_absent":
		return len(machine.ProcsByName(live.text(argument))) == 0, nil
	case "no_zombies":
		return countZombies(machine) == 0, nil
	case "service_active":
		service := machine.resolveUnit(live.text(argument))
		return service != nil && service.Active == "active", nil
	case "service_enabled":
		service := machine.resolveUnit(live.text(argument))
		return service != nil && service.Enabled, nil
	case "stays_active_for":
		machine.Advance(time.Duration(asInt(arguments["seconds"], live.values)) * time.Second)
		service := machine.resolveUnit(live.text(arguments["service"]))
		return service != nil && service.Active == "active" && len(machine.serviceProcs(service.Name)) > 0, nil
	case "cron_ran_within":
		machine.Advance(65 * time.Second)
		log := live.text(arguments["log"])
		content, _ := machine.ReadFile(log)
		wrote, ran := machine.CronWrote[log]
		minutes := time.Duration(asInt(arguments["minutes"], live.values)) * time.Minute

		return ran && machine.Now.Sub(wrote) <= minutes && strings.Contains(content, live.text(arguments["marker"])), nil
	case "config_valid":
		switch live.text(arguments["tool"]) {
		case "nginx":
			file := ""
			if raw, set := arguments["file"]; set {
				file = live.text(raw)
			}
			_, ok := machine.nginxTest(file)

			return ok, nil
		case "sshd":
			config, _ := machine.ReadFile("/etc/ssh/sshd_config")
			return sshdConfigValid(config), nil
		}

		return false, nil

	case "listens_on":
		for _, proc := range machine.ProcsByName(live.text(arguments["process"])) {
			for _, listen := range proc.Listens {
				if listen.Port == asInt(arguments["port"], live.values) {
					return true, nil
				}
			}
		}

		return false, nil
	case "port_owner":
		holder := machine.portHolder(Listen{Addr: "0.0.0.0", Port: asInt(arguments["port"], live.values)}, "")
		return holder != nil && holder.Name == live.text(arguments["process"]), nil
	case "http_status":
		response := live.fetch(live.text(arguments["url"]))
		return response.ConnErr == "" && response.Code == asInt(arguments["status"], live.values), nil
	case "reachable_from_outside":
		response := machine.httpGet("outside", asInt(arguments["port"], live.values), true)
		if response.ConnErr != "" || response.Code >= 400 {
			return false, nil
		}
		contains, has := arguments["contains"]

		return !has || strings.Contains(response.Body, live.text(contains)), nil
	case "name_resolves":
		address, found := machine.getentHosts(live.text(arguments["name"]))
		return found && address == live.text(arguments["ip"]), nil

	case "firewall_active":
		return machine.Firewall.Active, nil
	case "firewall_allows":
		return machine.firewallAllows(asInt(arguments["port"], live.values)), nil
	case "ssh_login_works":
		_, ok := machine.sshAttempt(live.text(arguments["user"]), live.text(arguments["key"]))
		return ok, nil
	}

	return false, fmt.Errorf("gate %q is not implemented", name)
}

// request makes a request as curl would, from this machine.
func (live *liveSession) fetch(url string) httpResult {
	match := urlPattern.FindStringSubmatch(url)
	if match == nil {
		return httpResult{ConnErr: "bad url"}
	}
	port := 80
	if match[2] != "" {
		port = atoi(match[2])
	}

	return live.machine.httpGet(match[1], port, false)
}

func (live *liveSession) userExists(argument any) bool {
	machine := live.machine
	if name, isText := argument.(string); isText {
		return machine.FindUser(live.values.Text(name)) != nil
	}
	arguments := argument.(map[string]any)
	user := machine.FindUser(live.text(arguments["name"]))
	if user == nil {
		return false
	}
	if shell, set := arguments["shell"]; set && user.Shell != live.text(shell) {
		return false
	}
	if home, set := arguments["home"]; set && home == true && !machine.FS.Exists("/home/"+user.Name) {
		return false
	}

	return true
}

// fileContains supports a regular expression (pattern) or a list of tokens that must all appear (contains_all).
func (live *liveSession) fileContains(arguments map[string]any) bool {
	machine := live.machine
	content, found := machine.ReadFile(live.text(arguments["path"]))
	if !found {
		return false
	}
	if pattern, set := arguments["pattern"]; set {
		expression, err := regexp.Compile("(?m)" + live.text(pattern))
		if err != nil {
			return strings.Contains(content, live.text(pattern))
		}

		return expression.MatchString(content)
	}
	tokens := map[string]string{
		"$hostname":        machine.Hostname,
		"$ip":              machine.IP,
		"$bash_user_count": strconv.Itoa(machine.UsersWithShell("/bin/bash")),
	}
	for _, raw := range arguments["contains_all"].([]any) {
		wanted := live.text(raw)
		if expanded, isToken := tokens[wanted]; isToken {
			wanted = expanded
		}
		if !strings.Contains(strings.ToLower(content), strings.ToLower(wanted)) {
			return false
		}
	}

	return true
}

var _ = path.Base
