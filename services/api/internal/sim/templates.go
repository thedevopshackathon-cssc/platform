package sim

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// yesNo answers a yes or no fact in the words of the options, or with raw values when the options are not yes and no.
func yesNo(options []string, yes bool, rawYes string, rawNo string) string {
	for _, option := range options {
		if option == "yes" || option == "no" {
			if yes {
				return "yes"
			}

			return "no"
		}
	}
	if yes {
		return rawYes
	}

	return rawNo
}

var (
	datePattern     = regexp.MustCompile(`(\d{4}-\d{2}-\d{2})`)
	quotedPath      = regexp.MustCompile(`"(/[^"]+)"`)
	jobFailureNames = regexp.MustCompile(`[A-Za-z0-9_-]+`)
)

// answerValue computes the right answer for an answer step from the live machine.
func (live *liveSession) answerValue(step Step) (string, error) {
	if step.Answer != "" {
		answer := live.values.Text(step.Answer)
		if strings.HasPrefix(answer, "$pid(") {
			for _, proc := range live.machine.ProcsByName(strings.TrimSuffix(strings.TrimPrefix(answer, "$pid("), ")")) {
				return strconv.Itoa(proc.PID), nil
			}

			return "none", nil
		}

		return answer, nil
	}
	name, argument, _ := strings.Cut(strings.TrimSuffix(step.AnswerFrom, ")"), "(")
	argument = strings.TrimSpace(live.values.Text(argument))
	machine := live.machine
	if text, handled := live.dockerAnswer(name, argument, step); handled {
		return text, nil
	}
	if text, handled := live.k8sAnswer(name, argument); handled {
		return text, nil
	}
	if text, handled := live.repoAnswer(name, argument); handled {
		return text, nil
	}

	switch name {
	case "seed":
		return live.values[argument], nil
	case "hostname":
		return machine.Hostname, nil
	case "os_version":
		return "Ubuntu 22.04", nil
	case "count_users_with_shell":
		return strconv.Itoa(machine.UsersWithShell(argument)), nil
	case "group_members":
		return strings.Join(machine.GroupMembers(argument), ","), nil
	case "user_groups":
		user := machine.FindUser(argument)
		if user == nil {
			return "none", nil
		}

		return strings.Join(user.Groups, ","), nil
	case "user_exists":
		return yesNo(step.Options, machine.FindUser(argument) != nil, "yes", "no"), nil

	case "service_state":
		service := machine.resolveUnit(argument)
		if service == nil {
			return "none", nil
		}
		if service.Active == "active" {
			return yesNo(step.Options, true, "active (running)", ""), nil
		}

		return yesNo(step.Options, false, "", service.Active), nil
	case "service_enabled":
		service := machine.resolveUnit(argument)
		return yesNo(step.Options, service != nil && service.Enabled, "enabled", "disabled"), nil
	case "service_port":
		if service := machine.resolveUnit(argument); service != nil {
			if match := execPortPattern.FindStringSubmatch(service.Exec); match != nil {
				return match[1], nil
			}
			for _, listen := range service.Listens {
				return strconv.Itoa(listen.Port), nil
			}
		}

		return "none", nil
	case "port_owner":
		if holder := machine.portHolder(Listen{Addr: "0.0.0.0", Port: atoi(argument)}, ""); holder != nil {
			return holder.Name, nil
		}

		return "none", nil
	case "port_owner_unit":
		if holder := machine.portHolder(Listen{Addr: "0.0.0.0", Port: atoi(argument)}, ""); holder != nil {
			return holder.Unit, nil
		}

		return "none", nil
	case "listen_address":
		if holder := machine.portHolder(Listen{Addr: "0.0.0.0", Port: atoi(argument)}, ""); holder != nil {
			for _, listen := range holder.Listens {
				if listen.Port == atoi(argument) {
					return listen.Addr, nil
				}
			}
		}

		return "none", nil
	case "process_user":
		want := strings.TrimSuffix(argument, " worker")
		for _, proc := range machine.ProcsByName(want) {
			if !strings.HasSuffix(argument, " worker") || proc.User == "www-data" {
				return proc.User, nil
			}
		}

		return "none", nil
	case "process_state":
		for _, proc := range machine.Procs {
			if proc.Name == argument {
				return proc.State, nil
			}
		}

		return "none", nil
	case "top_cpu_process":
		return machine.topProcs()[0].Name, nil
	case "signal_ignored":
		for _, proc := range machine.ProcsByName(argument) {
			for _, ignored := range proc.Ignores {
				if ignored == "TERM" {
					return "the process ignores SIGTERM", nil
				}
			}
		}

		return "the PID is wrong", nil
	case "respawner":
		for _, proc := range machine.Procs {
			if proc.Name != argument || proc.State == "Z" {
				continue
			}
			if proc.RespawnedBy != "" {
				return "cron", nil
			}
			if service := machine.Services[proc.Unit]; service != nil && service.Restart == "always" {
				return "systemd", nil
			}
		}

		return "none", nil
	case "holder_process":
		for _, proc := range machine.Procs {
			for _, held := range proc.HoldsOpen {
				if held == argument {
					return proc.Name, nil
				}
			}
			if proc.HoldsDeleted != nil && proc.HoldsDeleted.Path == argument {
				return proc.Name, nil
			}
		}

		return "none", nil

	case "path_owner", "path_group", "path_mode":
		node := machine.FS.Get(argument)
		if node == nil {
			return "none", nil
		}
		switch name {
		case "path_owner":
			return node.Owner, nil
		case "path_group":
			return node.Group, nil
		}

		return modeString(node), nil
	case "http_status":
		response := live.fetch(argument)
		if response.ConnErr != "" {
			return "none", nil
		}

		return strconv.Itoa(response.Code), nil

	case "log_last_error", "log_cause":
		return live.logReason(name, argument), nil
	case "log_file_in_error":
		lines := strings.Split(machine.fileText("/var/log/nginx/error.log"), "\n")
		for index := len(lines) - 1; index >= 0; index-- {
			if match := quotedPath.FindStringSubmatch(lines[index]); match != nil {
				return match[1], nil
			}
		}

		return "none", nil
	case "config_error_file":
		_, _, file := machine.parseNginx("")
		return file, nil

	case "archive_count":
		count := 0
		for _, name := range machine.FS.Children(argument) {
			if node := machine.FS.Get(argument + "/" + name); node != nil && node.Archive != nil {
				count++
			}
		}

		return strconv.Itoa(count), nil
	case "archive_newest":
		newest, best := "none", ""
		for _, name := range machine.FS.Children(argument) {
			if date := datePattern.FindString(name); date != "" && date > best {
				best, newest = date, name
			}
		}

		return newest, nil
	case "archive_member":
		if node := machine.FS.Get(argument); node != nil && len(node.Archive) > 0 {
			return node.Archive[0].Name, nil
		}

		return "none", nil

	case "fs_use_percent":
		usedKB, capKB, _, _, _ := machine.DiskUsage(argument)
		return strconv.Itoa(percent(usedKB, capKB)), nil
	case "inode_use_percent":
		_, _, used, capacity, _ := machine.DiskUsage(argument)
		return strconv.Itoa(percent(used, capacity)), nil
	case "biggest_dir":
		best, bestSize := "none", -1
		for _, child := range machine.FS.Children(argument) {
			size := 0
			for _, name := range machine.FS.Under(argument + "/" + child) {
				if node := machine.FS.Lstat(name); node != nil {
					size += node.SizeKB()
				}
			}
			if node := machine.FS.Get(argument + "/" + child); node != nil && node.Dir && size > bestSize {
				best, bestSize = child, size
			}
		}

		return best, nil
	case "file_count":
		count := 0
		for _, name := range machine.FS.Under(argument) {
			if node := machine.FS.Lstat(name); node != nil && !node.Dir && node.Link == "" {
				count++
			}
		}

		return strconv.Itoa(count), nil

	case "file_match":
		file, expression, _ := strings.Cut(argument, "|")
		matcher, err := regexp.Compile(expression)
		if err != nil {
			return "none", nil
		}
		lines := strings.Split(machine.fileText(file), "\n")
		for index := len(lines) - 1; index >= 0; index-- {
			if match := matcher.FindStringSubmatch(lines[index]); match != nil {
				return match[len(match)-1], nil
			}
		}

		return "none", nil

	case "biggest_file":
		best, bestSize := "none", -1
		for _, child := range machine.FS.Children(argument) {
			if node := machine.FS.Get(argument + "/" + child); node != nil && !node.Dir && node.SizeKB() > bestSize {
				best, bestSize = child, node.SizeKB()
			}
		}

		return best, nil
	case "hosts_ip":
		if address, found := machine.hostsLookup(argument); found {
			return address, nil
		}

		return "none", nil
	case "cert_expiry_date":
		if address, found := machine.resolveName(argument); found {
			if host := machine.World[address]; host != nil {
				if remote := host.Ports[443]; remote != nil && remote.TLS != nil {
					return remote.TLS.NotAfter.Format("Jan 2"), nil
				}
			}
		}

		return "none", nil
	case "cert_days_expired":
		address, found := machine.resolveName(argument)
		if !found {
			return "none", nil
		}
		if host := machine.World[address]; host != nil {
			if remote := host.Ports[443]; remote != nil && remote.TLS != nil {
				return strconv.Itoa(int(machine.Now.Sub(remote.TLS.NotAfter).Hours() / 24)), nil
			}
		}

		return "none", nil
	case "nameserver":
		if servers := machine.resolvers(); len(servers) > 0 {
			return servers[0], nil
		}

		return "none", nil
	case "dig_answer":
		server, query, _ := strings.Cut(argument, ",")
		if answer, reachable := machine.dnsQuery(strings.TrimSpace(server), strings.TrimSpace(query)); reachable && answer != "" {
			return answer, nil
		}

		return "none", nil

	case "firewall_state":
		return yesNo(step.Options, machine.Firewall.Active, "active", "inactive"), nil
	case "firewall_ports":
		return strconv.Itoa(machine.firewallPorts()), nil
	case "ssh_error":
		keys := []string{}
		for key, owner := range machine.KeyOwners {
			if owner == "learner" {
				keys = append(keys, key)
			}
		}
		sort.Strings(keys)
		text, ok := machine.sshAttempt("learner", keys[0])
		if ok {
			return "Success", nil
		}
		if strings.Contains(text, "Connection refused") {
			return "Connection refused", nil
		}

		return regexp.MustCompile(`Permission denied \([a-z,]+\)`).FindString(text), nil
	case "auth_log_reason":
		lines := strings.Split(machine.fileText("/var/log/auth.log"), "\n")
		for index := len(lines) - 1; index >= 0; index-- {
			if _, reason, found := strings.Cut(lines[index], "Authentication refused: "); found {
				return strings.ToUpper(reason[:1]) + reason[1:], nil
			}
			if _, reason, found := strings.Cut(lines[index], "sshd["); found && strings.Contains(reason, "Invalid user") {
				return "Invalid user", nil
			}
		}

		return "none", nil
	case "sudo_actor":
		return live.sudoActor(argument), nil
	case "sudoers_commands":
		out := []string{}
		for _, rule := range machine.rulesFor(argument) {
			out = append(out, rule.Commands...)
		}

		return strings.Join(out, ","), nil

	case "line_endings_state":
		if strings.Contains(machine.fileText(argument), "\r\n") {
			return "with CRLF line terminators", nil
		}

		return "with LF line terminators", nil
	case "cron_missing_field":
		for _, line := range strings.Split(machine.fileText(argument), "\n") {
			if fields := strings.Fields(line); len(fields) > cronFieldCount && !strings.HasPrefix(line, "#") {
				if machine.FindUser(fields[cronFieldCount]) == nil {
					return "the user to run as", nil
				}
			}
		}

		return "the schedule", nil
	case "cron_failure_reason":
		file := machine.FS.Get("/etc/cron.d/" + argument)
		switch {
		case file == nil:
			return "none", nil
		case file.Owner != "root" || file.Mode&0o022 != 0:
			return "file has wrong mode, ignored", nil
		}
		for _, line := range strings.Split(file.Content, "\n") {
			if fields := strings.Fields(line); len(fields) > cronFieldCount && machine.FindUser(fields[cronFieldCount]) == nil {
				return "user does not exist", nil
			}
		}

		return "none", nil
	case "run_error":
		return live.runError(argument), nil
	}

	return "", fmt.Errorf("answer template %q is not implemented (step %d)", name, step.N)
}

// fileText reads a file for log templates, ignoring permissions.
func (machine *Machine) fileText(name string) string {
	content, _ := machine.ReadFile(name)
	return content
}

// logReason returns the stated reason of the newest relevant error.
func (live *liveSession) logReason(kind string, unit string) string {
	machine := live.machine
	var lines []string
	if kind == "log_cause" {
		lines = strings.Split(machine.fileText("/var/log/nginx/error.log"), "\n")
	} else {
		lines = machine.Journal[strings.TrimSuffix(unit, ".service")]
	}
	for index := len(lines) - 1; index >= 0; index-- {
		line := lines[index]
		if match := errorReasonPattern.FindStringSubmatch(line); match != nil {
			return match[1]
		}
		if strings.Contains(line, "Address already in use") {
			return "Address already in use"
		}
		if strings.Contains(line, "unknown directive") || strings.Contains(line, "not terminated") {
			return "Config syntax error"
		}
	}

	return "none"
}

var sudoUserPattern = regexp.MustCompile(`sudo:\s+(\S+)\s+:`)

// sudoActor finds the user who ran a sudo command in the auth log, or the hour when asked.
func (live *liveSession) sudoActor(argument string) string {
	wantHour := strings.HasPrefix(argument, "hour of ")
	command := strings.TrimPrefix(argument, "hour of ")
	lines := strings.Split(live.machine.fileText("/var/log/auth.log"), "\n")
	for index := len(lines) - 1; index >= 0; index-- {
		line := lines[index]
		if !strings.Contains(line, "COMMAND=/usr/bin/"+command) {
			continue
		}
		if wantHour {
			return strconv.Itoa(atoi(strings.SplitN(strings.Fields(line)[2], ":", 2)[0]))
		}
		if match := sudoUserPattern.FindStringSubmatch(line); match != nil {
			return match[1]
		}
	}

	return "none"
}

// runError reports what running a script would say first, without running it.
func (live *liveSession) runError(file string) string {
	machine := live.machine
	node := machine.FS.Get(file)
	switch {
	case node == nil:
		return "No such file or directory"
	case !machine.access("learner", file, 1):
		return "Permission denied"
	case strings.HasPrefix(node.Content, "#!") && strings.Contains(strings.SplitN(node.Content, "\n", 2)[0], "\r"):
		return "bad interpreter: No such file or directory"
	}

	return "none"
}

var _ = path.Base
