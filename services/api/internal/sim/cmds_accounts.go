package sim

import (
	"fmt"
	"strings"
)

func cmdHostname(c *cmd) result {
	machine := c.machine()
	if len(c.args) == 1 && c.args[0] == "-I" {
		return result{out: machine.IP + " \n"}
	}
	if len(c.args) > 0 {
		return result{out: "hostname: you must be root to change the host name\n", status: 1}
	}

	return result{out: machine.Hostname + "\n"}
}

func cmdWhoami(c *cmd) result { return result{out: c.eff + "\n"} }

func cmdUname(c *cmd) result {
	return result{out: "Linux " + c.machine().Hostname + " 5.15.0-91-generic #101-Ubuntu SMP x86_64 GNU/Linux\n"}
}

func cmdID(c *cmd) result {
	machine := c.machine()
	name := c.eff
	if len(c.args) > 0 {
		name = c.args[0]
	}
	user := machine.FindUser(name)
	if user == nil {
		return result{out: fmt.Sprintf("id: '%s': no such user\n", name), status: 1}
	}
	groups := []string{fmt.Sprintf("%d(%s)", machine.Groups[user.Name], user.Name)}
	for _, group := range user.Groups {
		groups = append(groups, fmt.Sprintf("%d(%s)", machine.Groups[group], group))
	}

	return result{out: fmt.Sprintf("uid=%d(%s) gid=%d(%s) groups=%s\n", user.UID, user.Name, machine.Groups[user.Name], user.Name, strings.Join(groups, ","))}
}

func cmdGetent(c *cmd) result {
	machine := c.machine()
	if len(c.args) == 0 {
		return result{out: "Usage: getent [OPTION...] database [key ...]\n", status: 1}
	}
	switch c.args[0] {
	case "passwd", "group":
		text, _ := machine.ReadFile("/etc/" + c.args[0])
		if len(c.args) == 1 {
			return result{out: text}
		}
		for _, line := range strings.Split(text, "\n") {
			if strings.HasPrefix(line, c.args[1]+":") {
				return result{out: line + "\n"}
			}
		}

		return result{status: 2}
	case "hosts":
		if len(c.args) < 2 {
			return result{status: 2}
		}
		if address, found := machine.getentHosts(c.args[1]); found {
			return result{out: fmt.Sprintf("%-15s %s\n", address, c.args[1])}
		}

		return result{status: 2}
	}

	return result{out: "Unknown database: " + c.args[0] + "\n", status: 1}
}

func accounts(c *cmd, program string) result {
	machine := c.machine()
	if c.eff != "root" {
		return result{out: program + ": Permission denied.\n" + program + ": cannot lock /etc/passwd; try again later.\n", status: 1}
	}
	shellPath, home, removeHome, appendGroups := "/bin/sh", false, false, false
	hasShell := false
	groups, positional := []string{}, []string{}
	delGroup := false
	for index := 0; index < len(c.args); index++ {
		arg := c.args[index]
		next := func() string {
			if index+1 < len(c.args) {
				index++
				return c.args[index]
			}
			return ""
		}
		switch {
		case arg == "-m" && program == "useradd":
			home = true
		case arg == "-s":
			shellPath, hasShell = next(), true
		case arg == "-G" || arg == "-aG" || arg == "-Ga":
			appendGroups = strings.Contains(arg, "a")
			groups = append(groups, strings.Split(next(), ",")...)
		case arg == "-a" || arg == "-L" || arg == "-U":
			appendGroups = appendGroups || arg == "-a"
		case arg == "-d" && program == "gpasswd":
			delGroup = true
		case (arg == "-r" || arg == "-f") && program == "userdel":
			removeHome = removeHome || arg == "-r"
		case strings.HasPrefix(arg, "-"):
			return result{out: fmt.Sprintf("%s: invalid option -- '%s'\n", program, strings.TrimPrefix(arg, "-")), status: 2}
		default:
			positional = append(positional, arg)
		}
	}

	switch program {
	case "groupadd":
		if len(positional) != 1 {
			return result{out: "Usage: groupadd [options] GROUP\n", status: 2}
		}
		machine.addGroup(positional[0])

		return result{}
	case "gpasswd", "deluser":
		if len(positional) != 2 {
			return result{out: "Usage: " + program + " user group\n", status: 2}
		}
		userName, group := positional[0], positional[1]
		if program == "gpasswd" {
			userName, group = positional[1], positional[0]
		}
		user := machine.FindUser(userName)
		if user == nil {
			return result{out: fmt.Sprintf("%s: user '%s' does not exist\n", program, userName), status: 6}
		}
		_ = delGroup
		kept := []string{}
		for _, member := range user.Groups {
			if member != group {
				kept = append(kept, member)
			}
		}
		user.Groups = kept

		return result{}
	}

	if len(positional) != 1 {
		return result{out: "Usage: " + program + " [options] LOGIN\n", status: 2}
	}
	name := positional[0]
	for _, group := range groups {
		if _, exists := machine.Groups[group]; !exists {
			return result{out: fmt.Sprintf("%s: group '%s' does not exist\n", program, group), status: 6}
		}
	}

	switch program {
	case "useradd":
		if machine.FindUser(name) != nil {
			return result{out: fmt.Sprintf("useradd: user '%s' already exists\n", name), status: 9}
		}
		machine.addUser(name, shellPath, groups, home)
	case "usermod":
		user := machine.FindUser(name)
		if user == nil {
			return result{out: fmt.Sprintf("usermod: user '%s' does not exist\n", name), status: 6}
		}
		if len(groups) > 0 {
			if appendGroups {
				user.Groups = unique(append(user.Groups, groups...))
			} else {
				user.Groups = groups
			}
		}
		if hasShell {
			user.Shell = shellPath
		}
	case "userdel":
		if machine.FindUser(name) == nil {
			return result{out: fmt.Sprintf("userdel: user '%s' does not exist\n", name), status: 6}
		}
		for _, proc := range machine.Procs {
			if proc.User == name {
				return result{out: fmt.Sprintf("userdel: user %s is currently used by process %d\n", name, proc.PID), status: 8}
			}
		}
		machine.DeleteUser(name, removeHome)
	}

	return result{}
}

func unique(items []string) []string {
	seen := map[string]bool{}
	kept := []string{}
	for _, item := range items {
		if !seen[item] {
			seen[item] = true
			kept = append(kept, item)
		}
	}

	return kept
}

func cmdVisudo(c *cmd) result {
	if len(c.args) == 1 && c.args[0] == "-c" {
		machine := c.machine()
		if c.eff != "root" {
			return result{out: "visudo: /etc/sudoers: Permission denied\n", status: 1}
		}
		if _, problems := machine.sudoRules(); len(problems) > 0 {
			return result{out: "visudo: >>> " + problems[0] + " <<<\nparse error in " + problems[0] + "\n", status: 1}
		}
		out := "/etc/sudoers: parsed OK\n"
		for _, file := range machine.FS.Glob("/etc/sudoers.d", "*") {
			out += file + ": parsed OK\n"
		}

		return result{out: out}
	}

	return result{out: "visudo: this lab only supports visudo -c; edit /etc/sudoers.d files with sed or tee\n", status: 1}
}
