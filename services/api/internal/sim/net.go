package sim

import (
	"fmt"
	"strings"
)

// FWRule is one ufw rule.
type FWRule struct {
	Port  int
	Proto string
	Allow bool
}

// Firewall models ufw.
type Firewall struct {
	Active          bool
	DefaultIncoming string
	Rules           []FWRule
	AllowAll        bool // "ufw allow from any" style rule
}

// firewallAllows reports whether the firewall lets traffic to a port in. An inactive firewall filters nothing,
// but the gates that ask this also require the firewall to be active.
func (machine *Machine) firewallAllows(port int) bool {
	firewall := machine.Firewall
	if !firewall.Active {
		return false
	}
	if firewall.AllowAll {
		return true
	}
	for _, rule := range firewall.Rules {
		if rule.Port == port {
			return rule.Allow
		}
	}

	return firewall.DefaultIncoming == "allow"
}

// firewallPorts counts distinct ports with an allow rule.
func (machine *Machine) firewallPorts() int {
	seen := map[int]bool{}
	for _, rule := range machine.Firewall.Rules {
		if rule.Allow {
			seen[rule.Port] = true
		}
	}

	return len(seen)
}

// ufwStatus renders ufw status.
func (machine *Machine) ufwStatus(verbose bool) string {
	firewall := machine.Firewall
	if !firewall.Active {
		return "Status: inactive\n"
	}
	out := "Status: active\n"
	if verbose {
		out += fmt.Sprintf("Logging: on (low)\nDefault: %s (incoming), allow (outgoing), disabled (routed)\nNew profiles: skip\n", firewall.DefaultIncoming)
	}
	out += "\nTo                         Action      From\n--                         ------      ----\n"
	for _, rule := range firewall.Rules {
		action := "ALLOW"
		if !rule.Allow {
			action = "DENY"
		}
		out += fmt.Sprintf("%-26s %-11s Anywhere\n", fmt.Sprintf("%d/%s", rule.Port, rule.Proto), action)
	}
	for _, rule := range firewall.Rules {
		action := "ALLOW"
		if !rule.Allow {
			action = "DENY"
		}
		out += fmt.Sprintf("%-26s %-11s Anywhere (v6)\n", fmt.Sprintf("%d/%s (v6)", rule.Port, rule.Proto), action)
	}
	if firewall.AllowAll {
		out += fmt.Sprintf("%-26s %-11s Anywhere\n", "Anywhere", "ALLOW")
	}

	return out
}

// startSSH checks the config and starts sshd.
func (machine *Machine) startSSH() string {
	config, _ := machine.ReadFile("/etc/ssh/sshd_config")
	if !sshdConfigValid(config) {
		return "sshd: /etc/ssh/sshd_config: bad configuration options"
	}
	listen := Listen{Addr: "0.0.0.0", Port: 22}
	if machine.portHolder(listen, "") != nil {
		return "sshd: error: Bind to port 22 on 0.0.0.0 failed: Address already in use."
	}
	machine.spawn(&Proc{Name: "sshd", Cmdline: "sshd: /usr/sbin/sshd -D", User: "root", Unit: "ssh", Listens: []Listen{listen}})

	return ""
}

func sshdConfigValid(config string) bool {
	known := map[string]bool{"Port": true, "PermitRootLogin": true, "PasswordAuthentication": true, "UsePAM": true, "PubkeyAuthentication": true, "AllowUsers": true, "X11Forwarding": true}
	for _, line := range strings.Split(config, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if !known[fields[0]] || len(fields) < 2 {
			return false
		}
	}

	return true
}

func (machine *Machine) passwordLoginOn() bool {
	config, _ := machine.ReadFile("/etc/ssh/sshd_config")
	for _, line := range strings.Split(config, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "PasswordAuthentication no") {
			return false
		}
	}

	return true
}

// sshAttempt tries a key login to this machine. It returns the text ssh would print and whether it worked.
func (machine *Machine) sshAttempt(loginUser string, keyPath string) (string, bool) {
	service := machine.Services["ssh"]
	if service == nil || service.Active != "active" {
		return "ssh: connect to host localhost port 22: Connection refused\n", false
	}

	denied := "Permission denied (publickey)."
	if machine.passwordLoginOn() {
		denied = "Permission denied (publickey,password)."
	}
	prefix := ""
	if keyPath != "" && !machine.FS.Exists(keyPath) {
		prefix = fmt.Sprintf("Warning: Identity file %s not accessible: No such file or directory.\n", keyPath)
	}
	fail := func(reason string) (string, bool) {
		if reason != "" {
			machine.appendLog("/var/log/auth.log", fmt.Sprintf("%s %s sshd[%d]: %s", machine.Now.Format("Jan _2 15:04:05"), machine.Hostname, machine.nextPID+2, reason))
		}

		return prefix + loginUser + "@localhost: " + denied + "\n", false
	}

	owner := machine.KeyOwners[keyPath]
	pub := machine.PublicKeys[owner]
	if owner == "" || pub == "" {
		return fail("")
	}
	if machine.FindUser(loginUser) == nil {
		return fail("Invalid user " + loginUser)
	}

	// StrictModes: home, .ssh and authorized_keys must be owned by the user and not writable by others.
	home := "/home/" + loginUser
	for _, check := range []struct{ path, kind string }{{home, "directory"}, {home + "/.ssh", "directory"}, {home + "/.ssh/authorized_keys", "file"}} {
		node := machine.FS.Get(check.path)
		if node != nil && (node.Mode&0o022 != 0 || node.Owner != loginUser && node.Owner != "root") {
			return fail(fmt.Sprintf("Authentication refused: bad ownership or modes for %s %s", check.kind, check.path))
		}
	}
	keys, found := machine.ReadFile(home + "/.ssh/authorized_keys")
	if !found || !strings.Contains(keys, pub) {
		return fail("Failed publickey for " + loginUser + " from 127.0.0.1 port 40022 ssh2")
	}

	machine.appendLog("/var/log/auth.log", fmt.Sprintf("%s %s sshd[%d]: Accepted publickey for %s from 127.0.0.1 port 40022 ssh2", machine.Now.Format("Jan _2 15:04:05"), machine.Hostname, machine.nextPID+2, loginUser))

	return "", true
}

// resolvers lists the nameservers in /etc/resolv.conf.
func (machine *Machine) resolvers() []string {
	text, _ := machine.ReadFile("/etc/resolv.conf")
	servers := []string{}
	for _, line := range strings.Split(text, "\n") {
		if fields := strings.Fields(line); len(fields) == 2 && fields[0] == "nameserver" {
			servers = append(servers, fields[1])
		}
	}

	return servers
}

// hostsLookup returns the first address /etc/hosts gives for a name.
func (machine *Machine) hostsLookup(name string) (string, bool) {
	text, _ := machine.ReadFile("/etc/hosts")
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
		fields := strings.Fields(line)
		for _, alias := range fields[min(1, len(fields)):] {
			if strings.EqualFold(alias, name) {
				return fields[0], true
			}
		}
	}

	return "", false
}

// dnsQuery asks one server. reachable is false for a server that does not answer.
func (machine *Machine) dnsQuery(server string, name string) (answer string, reachable bool) {
	if server != machine.LocalDNSAt || server == "" {
		return "", false
	}

	return machine.LocalDNS[strings.ToLower(name)], true
}

// getentHosts resolves a name the way glibc does: hosts file first, then each nameserver in order.
func (machine *Machine) getentHosts(name string) (string, bool) {
	if address, found := machine.hostsLookup(name); found {
		return address, true
	}
	for _, server := range machine.resolvers() {
		answer, reachable := machine.dnsQuery(server, name)
		if reachable {
			return answer, answer != ""
		}
	}

	return "", false
}

// httpResult is the outcome of one request made by curl or a probe.
type httpResult struct {
	Code    int
	Body    string
	ConnErr string
}

// httpGet connects to a port. fromOutside means a client on another machine, which the firewall filters.
func (machine *Machine) httpGet(host string, port int, fromOutside bool) httpResult {
	if fromOutside && !machine.firewallAllowsExternal(port) {
		return httpResult{ConnErr: "Connection timed out"}
	}
	for _, proc := range machine.Procs {
		for _, listen := range proc.Listens {
			if listen.Port != port || (fromOutside && listen.Addr != "0.0.0.0") {
				continue
			}
			if proc.Name == "docker-proxy" && machine.Docker != nil {
				if served, ok := machine.Docker.serve(port); ok {
					return served
				}

				continue
			}
			if proc.Name == "nginx" {
				if code, body, ok := machine.nginxServe(port, fromOutside, host); ok {
					return httpResult{Code: code, Body: body}
				}

				continue
			}
			if proc.ServeDir != "" {
				if content, found := machine.ReadFile(proc.ServeDir + "/index.html"); found {
					return httpResult{Code: 200, Body: content}
				}

				return httpResult{Code: 404, Body: "Error response\nError code: 404\n"}
			}

			return httpResult{Code: 200, Body: ""}
		}
	}

	if machine.K8s != nil {
		if served, ok := machine.K8s.serveNodePort(port); ok {
			return served
		}
	}

	return httpResult{ConnErr: "Connection refused"}
}

// firewallAllowsExternal is the firewall check for traffic from another machine: no firewall means allowed.
func (machine *Machine) firewallAllowsExternal(port int) bool {
	if !machine.Firewall.Active {
		return true
	}

	return machine.firewallAllows(port)
}
