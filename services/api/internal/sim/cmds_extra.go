package sim

import (
	"fmt"
	"sort"
	"strings"
)

// registerExtra adds the convenience commands; it is called from the main init so the map exists.
func registerExtra() {
	builtins["clear"] = func(c *cmd) result { return result{} }
	builtins["history"] = func(c *cmd) result { return result{} }
	builtins["exit"] = func(c *cmd) result { return result{out: "logout\n"} }
	builtins["type"] = cmdType
	builtins["env"] = cmdEnv
	builtins["printenv"] = cmdEnv
	builtins["man"] = func(c *cmd) result {
		return result{out: "This lab terminal has no manual pages. Try the command with --help, or read the hints.\n", status: 1}
	}
	builtins["ip"] = cmdIP
	builtins["ifconfig"] = func(c *cmd) result { return cmdIP(&cmd{args: []string{"addr"}, eff: c.eff, shell: c.shell}) }
	builtins["ping"] = cmdPing
	builtins["groups"] = cmdGroups
	builtins["service"] = cmdService
	builtins["tr"] = cmdTr
	builtins["export"] = cmdExport
}

func cmdType(c *cmd) result {
	out := strings.Builder{}
	status := 0
	for _, name := range c.args {
		if found, ok := c.shell.lookup(name); ok {
			out.WriteString(fmt.Sprintf("%s is %s\n", name, found))
		} else {
			out.WriteString(fmt.Sprintf("bash: type: %s: not found\n", name))
			status = 1
		}
	}

	return result{out: out.String(), status: status}
}

func cmdEnv(c *cmd) result {
	names := make([]string, 0, len(c.shell.env))
	for name := range c.shell.env {
		names = append(names, name)
	}
	sort.Strings(names)
	out := strings.Builder{}
	for _, name := range names {
		out.WriteString(name + "=" + c.shell.env[name] + "\n")
	}

	return result{out: out.String()}
}

func cmdIP(c *cmd) result {
	machine := c.machine()
	if len(c.args) == 0 || (c.args[0] != "a" && c.args[0] != "addr" && c.args[0] != "address") {
		return result{out: "Usage: ip [ OPTIONS ] OBJECT { COMMAND | help }\nthis lab supports: ip addr\n", status: 1}
	}

	return result{out: fmt.Sprintf("1: lo: <LOOPBACK,UP,LOWER_UP> mtu 65536 qdisc noqueue state UNKNOWN\n    inet 127.0.0.1/8 scope host lo\n2: eth0: <BROADCAST,MULTICAST,UP,LOWER_UP> mtu 1500 qdisc mq state UP\n    inet %s/24 brd 172.18.255.255 scope global eth0\n", machine.IP)}
}

func cmdPing(c *cmd) result {
	machine := c.machine()
	target := ""
	for _, arg := range c.args {
		if !strings.HasPrefix(arg, "-") && target == "" {
			target = arg
		}
	}
	if target == "" {
		return result{out: "ping: usage error: Destination address required\n", status: 2}
	}
	address := target
	if target != "localhost" && target != "127.0.0.1" && target != machine.IP && target != machine.Hostname {
		resolved, found := machine.getentHosts(target)
		if !found {
			return result{out: "ping: " + target + ": Temporary failure in name resolution\n", status: 2}
		}
		address = resolved
	}

	return result{out: fmt.Sprintf("PING %s (%s) 56(84) bytes of data.\n64 bytes from %s: icmp_seq=1 ttl=64 time=0.05 ms\n\n--- %s ping statistics ---\n1 packets transmitted, 1 received, 0%% packet loss\n", target, address, address, target)}
}

func cmdGroups(c *cmd) result {
	machine := c.machine()
	name := c.eff
	if len(c.args) > 0 {
		name = c.args[0]
	}
	user := machine.FindUser(name)
	if user == nil {
		return result{out: fmt.Sprintf("groups: '%s': no such user\n", name), status: 1}
	}

	return result{out: strings.Join(append([]string{user.Name}, user.Groups...), " ") + "\n"}
}
