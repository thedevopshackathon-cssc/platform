package sim

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var statusText = map[int]string{200: "OK", 403: "Forbidden", 404: "Not Found", 502: "Bad Gateway", 500: "Internal Server Error"}

func authRequired(verb string, unit string) result {
	return result{out: fmt.Sprintf("Failed to %s %s.service: Interactive authentication required.\nSee system logs and 'systemctl status %s.service' for details.\n", verb, unit, unit), status: 1}
}

func cmdSystemctl(c *cmd) result {
	machine := c.machine()
	_, rest := splitFlags(c.args, "")
	flagNow := false
	words := []string{}
	for _, arg := range c.args {
		switch {
		case arg == "--now":
			flagNow = true
		case strings.HasPrefix(arg, "-"):
		default:
			words = append(words, arg)
		}
	}
	_ = rest
	if len(words) == 0 {
		return result{out: "UNIT LOAD ACTIVE SUB DESCRIPTION\n"}
	}
	verb, units := words[0], words[1:]
	if verb == "daemon-reload" {
		if c.eff != "root" {
			return result{out: "Failed to reload daemon: Interactive authentication required.\n", status: 1}
		}
		for _, service := range machine.Services {
			machine.reloadUnit(service)
		}

		return result{}
	}
	if len(units) == 0 {
		return result{out: "Too few arguments.\n", status: 1}
	}

	out, status := strings.Builder{}, 0
	for _, name := range units {
		if verb == "status" && regexp.MustCompile(`^\d+$`).MatchString(name) {
			proc := machine.ProcByPID(atoi(name))
			if proc == nil || proc.Unit == "" {
				out.WriteString("Failed to get unit for PID " + name + ": PID " + name + " does not belong to any loaded unit.\n")
				status = 1
				continue
			}
			name = proc.Unit
		}
		service := machine.resolveUnit(name)
		unit := strings.TrimSuffix(name, ".service")
		if service == nil {
			switch verb {
			case "status", "is-active":
				if verb == "is-active" {
					out.WriteString("inactive\n")
				} else {
					out.WriteString(fmt.Sprintf("Unit %s.service could not be found.\n", unit))
				}
				status = 4
			case "is-enabled":
				out.WriteString("Failed to get unit file state for " + unit + ".service: No such file or directory\n")
				status = 1
			default:
				out.WriteString(fmt.Sprintf("Failed to %s %s.service: Unit %s.service not found.\n", verb, unit, unit))
				status = 5
			}
			continue
		}

		switch verb {
		case "status":
			out.WriteString(machine.statusText(service))
			if service.Active != "active" {
				status = 3
			}
		case "is-active":
			out.WriteString(service.Active + "\n")
			if service.Active != "active" {
				status = 3
			}
		case "is-enabled":
			if service.Enabled {
				out.WriteString("enabled\n")
			} else {
				out.WriteString("disabled\n")
				status = 1
			}
		case "cat":
			content, _ := machine.ReadFile(service.unitFile())
			out.WriteString("# " + service.unitFile() + "\n" + content)
		case "start", "stop", "restart", "reload", "enable", "disable", "mask", "unmask":
			if c.eff != "root" {
				return authRequired(verb, unit)
			}
			message := machine.serviceVerb(service, verb, flagNow)
			if message != "" {
				out.WriteString(message)
				status = 1
			}
		default:
			out.WriteString(fmt.Sprintf("Unknown command verb %s.\n", verb))
			status = 1
		}
	}

	return result{out: out.String(), status: status}
}

// serviceVerb applies a state changing systemctl verb and returns an error message (empty on success).
func (machine *Machine) serviceVerb(service *Service, verb string, now bool) string {
	failedJob := fmt.Sprintf("Job for %s.service failed because the control process exited with error code.\nSee \"systemctl status %s.service\" and \"journalctl -xeu %s.service\" for details.\n", service.Name, service.Name, service.Name)
	switch verb {
	case "start":
		if machine.startService(service) != "" {
			return failedJob
		}
	case "stop":
		machine.stopService(service)
	case "restart":
		machine.stopService(service)
		if machine.startService(service) != "" {
			return failedJob
		}
	case "reload":
		if service.Active != "active" {
			return fmt.Sprintf("Failed to reload %s.service: Job type reload is not applicable for unit %s.service.\n", service.Name, service.Name)
		}
		if service.Name == "nginx" {
			state, problem, _ := machine.parseNginx("")
			if problem != "" {
				machine.journal("nginx", "nginx: [emerg] "+problem)
				return fmt.Sprintf("Job for nginx.service failed because the control process exited with error code.\nSee \"systemctl status nginx.service\" and \"journalctl -xeu nginx.service\" for details.\n")
			}
			machine.Nginx = state
			for _, proc := range machine.serviceProcs("nginx") {
				if proc.User == "root" {
					proc.Listens = nginxListens(state)
				}
			}
		}
	case "mask":
		service.Masked, service.Enabled = true, false
		machine.stopService(service)
	case "unmask":
		service.Masked = false
	case "enable":
		service.Enabled = true
		if now && machine.startService(service) != "" {
			return failedJob
		}
	case "disable":
		service.Enabled = false
		if now {
			machine.stopService(service)
		}
	}

	return ""
}

func cmdJournalctl(c *cmd) result {
	flags, _ := splitFlags(c.args, "un")
	unit := flags['u']
	if unit == "" {
		return result{out: "-- No entries --\n"}
	}
	lines := c.machine().Journal[strings.TrimSuffix(unit, ".service")]
	if count := atoi(flags['n']); count > 0 && len(lines) > count {
		lines = lines[len(lines)-count:]
	}
	if len(lines) == 0 {
		return result{out: "-- No entries --\n"}
	}

	return result{out: strings.Join(lines, "\n") + "\n"}
}

func procCommand(proc *Proc) string {
	if proc.State == "Z" {
		return "[" + proc.Name + "] <defunct>"
	}

	return proc.Cmdline
}

func cmdPs(c *cmd) result {
	machine := c.machine()
	procs := append([]*Proc(nil), machine.Procs...)
	sort.Slice(procs, func(left int, right int) bool { return procs[left].PID < procs[right].PID })
	flags, rest := splitFlags(c.args, "uo")
	_ = rest
	columns := ""
	if value, set := flags['o']; set {
		columns = value
	}
	// ps aux and ps -ef come through as words, not flags.
	style := ""
	for _, arg := range c.args {
		if arg == "aux" || arg == "-ef" || arg == "-aux" || arg == "auxf" {
			style = arg
		}
	}
	if flags['e'] == "" && flags['A'] == "" && style == "" && columns == "" && flags['u'] == "" {
		procs = []*Proc{{PID: 4001, PPID: 1, Name: "bash", Cmdline: "-bash", User: "learner"}, {PID: 4090, PPID: 4001, Name: "ps", Cmdline: "ps", User: "learner"}}
	}
	if user := flags['u']; user != "" && flags['e'] == "" {
		filtered := []*Proc{}
		for _, proc := range procs {
			if proc.User == user {
				filtered = append(filtered, proc)
			}
		}
		procs = filtered
	}

	out := strings.Builder{}
	switch {
	case columns != "":
		names := strings.Split(columns, ",")
		headers := make([]string, len(names))
		for index, name := range names {
			headers[index] = map[string]string{"pid": "PID", "ppid": "PPID", "stat": "STAT", "comm": "COMMAND", "user": "USER", "args": "COMMAND", "cmd": "CMD", "%cpu": "%CPU"}[name]
		}
		out.WriteString(strings.Join(headers, " ") + "\n")
		for _, proc := range procs {
			fields := make([]string, len(names))
			for index, name := range names {
				switch name {
				case "pid":
					fields[index] = strconv.Itoa(proc.PID)
				case "ppid":
					fields[index] = strconv.Itoa(proc.PPID)
				case "stat":
					fields[index] = proc.State
				case "comm":
					fields[index] = proc.Name
					if proc.State == "Z" {
						fields[index] = proc.Name + " <defunct>"
					}
				case "user":
					fields[index] = proc.User
				case "args", "cmd":
					fields[index] = procCommand(proc)
				case "%cpu":
					fields[index] = fmt.Sprintf("%d.0", proc.CPU)
				}
			}
			out.WriteString(strings.Join(fields, " ") + "\n")
		}
	case style == "-ef":
		out.WriteString("UID          PID    PPID  C STIME TTY          TIME CMD\n")
		for _, proc := range procs {
			out.WriteString(fmt.Sprintf("%-8s %7d %7d %2d 21:00 ?        00:00:00 %s\n", proc.User, proc.PID, proc.PPID, proc.CPU, procCommand(proc)))
		}
	default:
		out.WriteString("USER         PID %CPU %MEM    VSZ   RSS TTY      STAT START   TIME COMMAND\n")
		for _, proc := range procs {
			out.WriteString(fmt.Sprintf("%-8s %7d %4d.0  0.1  12345  2345 ?        %s    21:00   0:00 %s\n", proc.User, proc.PID, proc.CPU, proc.State, procCommand(proc)))
		}
	}

	return result{out: out.String()}
}

func cmdTop(c *cmd) result {
	machine := c.machine()
	out := strings.Builder{}
	out.WriteString(fmt.Sprintf("top - %s up 1 day,  1 user,  load average: 1.20, 0.90, 0.60\nTasks: %d total,   2 running, %d sleeping,   0 stopped,   %d zombie\n%%Cpu(s): 95.0 us,  3.0 sy,  0.0 ni,  2.0 id\n\n", machine.Now.Format("15:04:05"), len(machine.Procs), len(machine.Procs)-2, countZombies(machine)))
	out.WriteString("    PID USER      PR  NI    VIRT    RES    SHR S  %CPU  %MEM     TIME+ COMMAND\n")
	for index, proc := range machine.topProcs() {
		if index >= 12 {
			break
		}
		out.WriteString(fmt.Sprintf("%7d %-9s 20   0   12345   2345   1234 %s %5d.0   0.1   0:10.00 %s\n", proc.PID, proc.User, proc.State, proc.CPU, proc.Name))
	}

	return result{out: out.String()}
}

func countZombies(machine *Machine) int {
	count := 0
	for _, proc := range machine.Procs {
		if proc.State == "Z" {
			count++
		}
	}

	return count
}

func cmdPgrep(c *cmd) result {
	flags, rest := splitFlags(c.args, "u")
	if len(rest) == 0 {
		return result{out: "pgrep: no matching criteria specified\n", status: 2}
	}
	out := strings.Builder{}
	for _, proc := range c.machine().Procs {
		matched := false
		switch {
		case flags['x'] != "":
			matched = proc.Name == rest[0]
		case flags['f'] != "":
			matched = strings.Contains(proc.Cmdline, rest[0])
		default:
			matched = strings.Contains(proc.Name, rest[0])
		}
		if matched && proc.State != "Z" {
			if flags['l'] != "" {
				out.WriteString(fmt.Sprintf("%d %s\n", proc.PID, proc.Name))
			} else {
				out.WriteString(fmt.Sprintf("%d\n", proc.PID))
			}
		}
	}
	if out.Len() == 0 {
		return result{status: 1}
	}

	return result{out: out.String()}
}

var signalNames = map[string]string{"9": "KILL", "KILL": "KILL", "SIGKILL": "KILL", "15": "TERM", "TERM": "TERM", "SIGTERM": "TERM", "1": "HUP", "HUP": "HUP", "SIGHUP": "HUP", "2": "INT", "INT": "INT", "SIGINT": "INT", "0": "NONE"}

func cmdKill(c *cmd) result {
	signal := "TERM"
	pids := []string{}
	for index := 0; index < len(c.args); index++ {
		arg := c.args[index]
		switch {
		case arg == "-s" && index+1 < len(c.args):
			index++
			signal = signalNames[c.args[index]]
		case strings.HasPrefix(arg, "-") && signalNames[strings.TrimPrefix(arg, "-")] != "":
			signal = signalNames[strings.TrimPrefix(arg, "-")]
		case strings.HasPrefix(arg, "-"):
			return result{out: "bash: kill: " + strings.TrimPrefix(arg, "-") + ": invalid signal specification\n", status: 1}
		default:
			pids = append(pids, arg)
		}
	}
	if len(pids) == 0 {
		return result{out: "kill: usage: kill [-s sigspec | -n signum | -sigspec] pid | jobspec ... or kill -l [sigspec]\n", status: 2}
	}
	machine := c.machine()
	out, status := strings.Builder{}, 0
	for _, text := range pids {
		proc := machine.ProcByPID(atoi(text))
		switch {
		case proc == nil:
			out.WriteString(fmt.Sprintf("bash: kill: (%s) - No such process\n", text))
			status = 1
		case c.eff != "root" && proc.User != c.eff:
			out.WriteString(fmt.Sprintf("bash: kill: (%s) - Operation not permitted\n", text))
			status = 1
		case signal != "NONE":
			machine.signalProc(proc, signal)
		}
	}

	return result{out: out.String(), status: status}
}

func cmdPkill(c *cmd) result {
	signal := "TERM"
	full := false
	names := []string{}
	for _, arg := range c.args {
		switch {
		case arg == "-f":
			full = true
		case strings.HasPrefix(arg, "-") && signalNames[strings.TrimPrefix(arg, "-")] != "":
			signal = signalNames[strings.TrimPrefix(arg, "-")]
		case strings.HasPrefix(arg, "-"):
		default:
			names = append(names, arg)
		}
	}
	if len(names) == 0 {
		return result{out: "pkill: no matching criteria specified\n", status: 2}
	}
	machine := c.machine()
	killed := false
	for _, proc := range append([]*Proc(nil), machine.Procs...) {
		matched := proc.Name == names[0] || (full && strings.Contains(proc.Cmdline, names[0]))
		if matched && proc.State != "Z" && (c.eff == "root" || proc.User == c.eff) {
			machine.signalProc(proc, signal)
			killed = true
		}
	}
	if !killed {
		return result{status: 1}
	}

	return result{}
}

func cmdSs(c *cmd) result {
	machine := c.machine()
	showProcess := false
	for _, arg := range c.args {
		if strings.HasPrefix(arg, "-") && strings.Contains(arg, "p") {
			showProcess = true
		}
	}
	type row struct {
		addr string
		port int
		proc *Proc
	}
	rows := []row{}
	for _, proc := range machine.Procs {
		for _, listen := range proc.Listens {
			rows = append(rows, row{listen.Addr, listen.Port, proc})
		}
	}
	sort.Slice(rows, func(left int, right int) bool { return rows[left].port < rows[right].port })
	out := strings.Builder{}
	out.WriteString("Netid State  Recv-Q Send-Q Local Address:Port  Peer Address:Port Process\n")
	for _, entry := range rows {
		process := ""
		if showProcess && (c.eff == "root" || entry.proc.User == c.eff) {
			process = fmt.Sprintf("users:((\"%s\",pid=%d,fd=6))", entry.proc.Name, entry.proc.PID)
		}
		out.WriteString(fmt.Sprintf("tcp   LISTEN 0      511    %15s:%-5d 0.0.0.0:*     %s\n", entry.addr, entry.port, process))
	}

	return result{out: out.String()}
}

func cmdLsof(c *cmd) result {
	machine := c.machine()
	if c.eff != "root" {
		return result{status: 1}
	}
	header := "COMMAND   PID USER   FD   TYPE DEVICE SIZE/OFF NLINK  NODE NAME\n"
	out := strings.Builder{}
	switch {
	case len(c.args) > 0 && c.args[0] == "+L1":
		for _, proc := range machine.Procs {
			if proc.HoldsDeleted != nil {
				out.WriteString(fmt.Sprintf("%-9s %3d %-6s 3w   REG   0,45 %8d     0  1234 %s (deleted)\n", proc.Name, proc.PID, proc.User, proc.HoldsDeleted.SizeKB*1024, proc.HoldsDeleted.Path))
			}
		}
	case len(c.args) > 0 && strings.HasPrefix(c.args[0], "-i"):
		spec := strings.TrimPrefix(c.args[0], "-i")
		if spec == "" && len(c.args) > 1 {
			spec = c.args[1]
		}
		port := atoi(spec[strings.LastIndex(spec, ":")+1:])
		for _, proc := range machine.Procs {
			for _, listen := range proc.Listens {
				if listen.Port == port {
					out.WriteString(fmt.Sprintf("%-9s %3d %-6s 6u  IPv4  12345      0t0  TCP *:%d (LISTEN)\n", proc.Name, proc.PID, proc.User, port))
				}
			}
		}
	case len(c.args) > 0:
		target := c.abs(c.args[len(c.args)-1])
		for _, proc := range machine.Procs {
			for _, held := range proc.HoldsOpen {
				if held == target {
					out.WriteString(fmt.Sprintf("%-9s %3d %-6s 4w   REG   0,45        0  1234 %s\n", proc.Name, proc.PID, proc.User, target))
				}
			}
		}
	}
	if out.Len() == 0 {
		return result{status: 1}
	}

	return result{out: header + out.String()}
}

func cmdFuser(c *cmd) result {
	if c.eff != "root" || len(c.args) == 0 {
		return result{status: 1}
	}
	target := c.abs(c.args[len(c.args)-1])
	for _, proc := range c.machine().Procs {
		for _, held := range proc.HoldsOpen {
			if held == target {
				return result{out: fmt.Sprintf("%s: %d\n", target, proc.PID)}
			}
		}
	}

	return result{status: 1}
}

var urlPattern = regexp.MustCompile(`^(?:https?://)?([^/:]+)(?::(\d+))?(/.*)?$`)

func cmdCurl(c *cmd) result {
	machine := c.machine()
	silent, failOnError, head, showError := false, false, false, false
	target := ""
	for index := 0; index < len(c.args); index++ {
		arg := c.args[index]
		switch {
		case arg == "--max-time" || arg == "-m" || arg == "-o":
			index++
		case strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--"):
			for _, letter := range arg[1:] {
				switch letter {
				case 's':
					silent = true
				case 'f':
					failOnError = true
				case 'I':
					head = true
				case 'S':
					showError = true
				case 'L', 'k', 'v':
				default:
					return result{out: fmt.Sprintf("curl: option -%c: is unknown\n", letter), status: 2}
				}
			}
		case strings.HasPrefix(arg, "--"):
		default:
			target = arg
		}
	}
	match := urlPattern.FindStringSubmatch(target)
	if target == "" || match == nil {
		return result{out: "curl: try 'curl --help' for more information\n", status: 2}
	}
	host, port := match[1], 80
	if match[2] != "" {
		port = atoi(match[2])
	}
	local := host == "localhost" || host == "127.0.0.1" || host == machine.IP || host == machine.Hostname
	if !local {
		address, found := machine.getentHosts(host)
		if !found {
			return result{out: map[bool]string{true: "", false: fmt.Sprintf("curl: (6) Could not resolve host: %s\n", host)}[silent && !showError], status: 6}
		}
		_ = address
	}
	response := machine.httpGet(host, port, false)
	if response.ConnErr != "" {
		message := fmt.Sprintf("curl: (7) Failed to connect to %s port %d after 0 ms: %s\n", host, port, response.ConnErr)
		if silent && !showError {
			message = ""
		}

		return result{out: message, status: 7}
	}
	if failOnError && response.Code >= 400 {
		message := fmt.Sprintf("curl: (22) The requested URL returned error: %d\n", response.Code)
		if silent && !showError {
			message = ""
		}

		return result{out: message, status: 22}
	}
	if head {
		return result{out: fmt.Sprintf("HTTP/1.1 %d %s\nServer: nginx/1.18.0 (Ubuntu)\nContent-Type: text/html\nContent-Length: %d\n\n", response.Code, statusText[response.Code], len(response.Body))}
	}

	return result{out: response.Body}
}

func cmdDig(c *cmd) result {
	machine := c.machine()
	server, name, short := "", "", false
	for _, arg := range c.args {
		switch {
		case strings.HasPrefix(arg, "@"):
			server = strings.TrimPrefix(arg, "@")
		case arg == "+short":
			short = true
		case strings.HasPrefix(arg, "+"):
		default:
			name = arg
		}
	}
	if name == "" {
		return result{out: ";; no name given\n", status: 1}
	}
	if server == "" {
		if servers := machine.resolvers(); len(servers) > 0 {
			server = servers[0]
		}
	}
	answer, reachable := machine.dnsQuery(server, name)
	if !reachable {
		return result{out: fmt.Sprintf(";; communications error to %s#53: timed out\n;; no servers could be reached\n", server), status: 9}
	}
	if short {
		if answer == "" {
			return result{}
		}

		return result{out: answer + "\n"}
	}
	out := fmt.Sprintf("; <<>> DiG 9.18.18 <<>> @%s %s\n;; Got answer:\n;; ->>HEADER<<- opcode: QUERY, status: NOERROR\n\n", server, name)
	if answer != "" {
		out += fmt.Sprintf(";; ANSWER SECTION:\n%s.\t\t0\tIN\tA\t%s\n", name, answer)
	}

	return result{out: out + fmt.Sprintf("\n;; SERVER: %s#53(%s)\n", server, server)}
}

func cmdUfw(c *cmd) result {
	machine := c.machine()
	if c.eff != "root" {
		return result{out: "ERROR: You need to be root to run this script\n", status: 1}
	}
	words := []string{}
	for _, arg := range c.args {
		if !strings.HasPrefix(arg, "--") {
			words = append(words, arg)
		}
	}
	if len(words) == 0 {
		return result{out: "ERROR: not enough args\n", status: 1}
	}
	firewall := &machine.Firewall
	switch words[0] {
	case "status":
		return result{out: machine.ufwStatus(len(words) > 1 && words[1] == "verbose")}
	case "enable":
		firewall.Active = true
		return result{out: "Firewall is active and enabled on system startup\n"}
	case "disable":
		firewall.Active = false
		return result{out: "Firewall stopped and disabled on system startup\n"}
	case "default":
		if len(words) < 3 {
			return result{out: "ERROR: not enough args\n", status: 1}
		}
		if words[2] == "incoming" {
			firewall.DefaultIncoming = map[string]string{"allow": "allow", "deny": "deny", "reject": "deny"}[words[1]]
		}

		return result{out: "Default incoming policy changed to '" + words[1] + "'\n(be sure to update your rules accordingly)\n"}
	case "allow", "deny", "delete":
		return ufwRule(machine, words)
	}

	return result{out: "ERROR: Invalid syntax\n", status: 1}
}

func ufwRule(machine *Machine, words []string) result {
	allow := words[0] != "deny"
	remove := false
	if words[0] == "delete" {
		remove = true
		allow = len(words) > 1 && words[1] == "allow"
		words = words[1:]
	}
	rest := strings.Join(words[1:], " ")
	port, proto := 0, "tcp"
	for index, word := range words {
		if word == "port" && index+1 < len(words) {
			port = atoi(words[index+1])
		}
	}
	if port == 0 {
		spec := words[len(words)-1]
		if named := map[string]int{"ssh": 22, "http": 80, "https": 443, "OpenSSH": 22}[spec]; named != 0 {
			port = named
		} else if number, _, hasProto := strings.Cut(spec, "/"); atoi(number) > 0 {
			port = atoi(number)
			if hasProto {
				_, proto, _ = strings.Cut(spec, "/")
			}
		}
	}
	if port == 0 {
		if strings.Contains(rest, "from any") && allow {
			machine.Firewall.AllowAll = true
			return result{out: "Rule added\nRule added (v6)\n"}
		}

		return result{out: "ERROR: Bad port\n", status: 1}
	}
	rules := machine.Firewall.Rules[:0]
	for _, rule := range machine.Firewall.Rules {
		if rule.Port != port {
			rules = append(rules, rule)
		}
	}
	machine.Firewall.Rules = rules
	if remove {
		return result{out: "Rule deleted\nRule deleted (v6)\n"}
	}
	machine.Firewall.Rules = append(machine.Firewall.Rules, FWRule{Port: port, Proto: proto, Allow: allow})

	return result{out: "Rule added\nRule added (v6)\n"}
}

func cmdSsh(c *cmd) result {
	machine := c.machine()
	key, target := "", ""
	loginUser := c.eff
	remote := []string{}
	for index := 0; index < len(c.args); index++ {
		arg := c.args[index]
		switch {
		case arg == "-i" && index+1 < len(c.args):
			index++
			key = c.abs(c.args[index])
		case arg == "-o" || arg == "-p" || arg == "-l":
			index++
		case strings.HasPrefix(arg, "-"):
		case target == "":
			target = arg
		default:
			remote = append(remote, arg)
		}
	}
	if target == "" {
		return result{out: "usage: ssh [-i identity_file] [-o option] [user@]hostname [command]\n", status: 255}
	}
	host := target
	if user, name, found := strings.Cut(target, "@"); found {
		loginUser, host = user, name
	}
	if host != "localhost" && host != "127.0.0.1" && host != machine.IP && host != machine.Hostname {
		return result{out: "ssh: Could not resolve hostname " + host + ": Name or service not known\n", status: 255}
	}
	text, ok := machine.sshAttempt(loginUser, key)
	if !ok {
		return result{out: text, status: 255}
	}
	if len(remote) == 0 {
		return result{out: "Welcome to Ubuntu 22.04.3 LTS\n"}
	}
	sub := &Shell{machine: machine, user: loginUser, cwd: "/home/" + loginUser, env: c.shell.env, depth: c.shell.depth + 1}

	return result{out: sub.Exec(strings.Join(remote, " "))}
}

func cmdSshd(c *cmd) result {
	if len(c.args) == 1 && c.args[0] == "-t" {
		if c.eff != "root" {
			return result{out: "sshd: no hostkeys available -- exiting.\n", status: 1}
		}
		config, _ := c.machine().ReadFile("/etc/ssh/sshd_config")
		if !sshdConfigValid(config) {
			return result{out: "/etc/ssh/sshd_config: Bad configuration option\n/etc/ssh/sshd_config: terminating, 1 bad configuration options\n", status: 255}
		}

		return result{}
	}

	return result{out: "sshd: only sshd -t is supported here\n", status: 1}
}

func cmdNginx(c *cmd) result {
	machine := c.machine()
	if len(c.args) == 0 {
		return result{out: "nginx: [emerg] bind() to 0.0.0.0:80 failed (13: Permission denied)\n", status: 1}
	}
	if c.eff != "root" {
		return result{out: "nginx: [alert] could not open error log file: open() \"/var/log/nginx/error.log\" failed (13: Permission denied)\nnginx: [emerg] open() \"/run/nginx.pid\" failed (13: Permission denied)\n", status: 1}
	}
	switch c.args[0] {
	case "-t":
		text, ok := machine.nginxTest("")
		return result{out: text, status: map[bool]int{true: 0, false: 1}[ok]}
	case "-s":
		if len(c.args) == 2 && c.args[1] == "reload" {
			if service := machine.Services["nginx"]; service != nil && service.Active == "active" {
				return result{out: machine.serviceVerb(service, "reload", false)}
			}

			return result{out: "nginx: [error] invalid PID number \"\" in \"/run/nginx.pid\"\n", status: 1}
		}
	}

	return result{out: "nginx: invalid option: \"" + c.args[0] + "\"\n", status: 1}
}

func cmdCrontab(c *cmd) result {
	if len(c.args) == 1 && c.args[0] == "-l" {
		return result{out: "no crontab for " + c.eff + "\n", status: 1}
	}

	return result{out: "crontab: this lab uses /etc/cron.d files\n", status: 1}
}

var _ = path.Base
var _ = time.Second

// cmdService is the old SysV style wrapper: service NAME start|stop|restart|reload|status.
func cmdService(c *cmd) result {
	if len(c.args) != 2 {
		return result{out: "Usage: service < option > | --status-all | [ service_name [ command | --full-restart ] ]\n", status: 1}
	}
	if c.args[1] == "status" {
		return cmdSystemctl(&cmd{args: []string{"status", c.args[0]}, eff: c.eff, shell: c.shell})
	}
	if c.eff != "root" {
		return result{out: "service: Interactive authentication required.\n", status: 1}
	}

	return cmdSystemctl(&cmd{args: []string{c.args[1], c.args[0]}, eff: c.eff, shell: c.shell})
}

// cmdTr supports tr -d CHARS, which is how \r is stripped from a file.
func cmdTr(c *cmd) result {
	if len(c.args) == 2 && c.args[0] == "-d" {
		set := strings.NewReplacer(`\r`, "\r", `\n`, "\n", `\t`, "\t").Replace(c.args[1])
		return result{out: strings.Map(func(character rune) rune {
			if strings.ContainsRune(set, character) {
				return -1
			}

			return character
		}, c.stdin)}
	}

	return result{out: "tr: only tr -d SET is supported in this lab\n", status: 1}
}

// cmdExport sets an environment variable for the rest of the session: export NAME=value.
func cmdExport(c *cmd) result {
	for _, arg := range c.args {
		if name, value, found := strings.Cut(arg, "="); found {
			c.shell.env[name] = value
		}
	}

	return result{}
}
