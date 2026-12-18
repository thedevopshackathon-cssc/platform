package sim

import (
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var builtins map[string]func(*cmd) result

func init() {
	builtins = map[string]func(*cmd) result{
		"cat": cmdCat, "ls": cmdLs, "cd": cmdCd, "pwd": cmdPwd, "mkdir": cmdMkdir, "touch": cmdTouch, "rm": cmdRm,
		"mv": cmdMv, "cp": cmdCp, "ln": cmdLn, "chmod": cmdChmod, "chown": cmdChown, "chgrp": cmdChgrp,
		"file": cmdFile, "namei": cmdNamei, "du": cmdDu, "df": cmdDf, "truncate": cmdTruncate, "tar": cmdTar,
		"find": cmdFind, "sed": cmdSed, "tee": cmdTee, "dos2unix": cmdDos2unix, "head": cmdHead, "tail": cmdTail,
		"grep": cmdGrep, "wc": cmdWc, "echo": cmdEcho, "printf": cmdPrintf, "date": cmdDate, "sleep": cmdSleep,
		"true": cmdTrue, ":": cmdTrue, "false": cmdFalse, "which": cmdWhich, "command": cmdCommand, "less": cmdCat, "more": cmdCat,
		"nano": cmdNano, "pico": cmdNano, "vim": cmdVi, "vi": cmdVi, "sh": cmdSh, "bash": cmdSh,
		"hostname": cmdHostname, "whoami": cmdWhoami, "uname": cmdUname, "id": cmdID, "getent": cmdGetent,
		"visudo":    cmdVisudo,
		"systemctl": cmdSystemctl, "journalctl": cmdJournalctl, "ps": cmdPs, "top": cmdTop, "pgrep": cmdPgrep,
		"pkill": cmdPkill, "killall": cmdPkill, "kill": cmdKill, "ss": cmdSs, "netstat": cmdSs, "lsof": cmdLsof,
		"fuser": cmdFuser, "curl": cmdCurl, "dig": cmdDig, "ufw": cmdUfw, "ssh": cmdSsh, "sshd": cmdSshd,
		"nginx": cmdNginx, "crontab": cmdCrontab,
	}
	for _, name := range []string{"useradd", "usermod", "userdel", "deluser", "gpasswd", "groupadd", "adduser"} {
		program := name
		builtins[program] = func(c *cmd) result { return accounts(c, program) }
	}
	registerExtra()
	builtins["passwd"] = cmdPasswd
}

// abs makes a path absolute against the shell's folder.
func (c *cmd) abs(name string) string { return Clean(c.shell.cwd, name) }

func (c *cmd) machine() *Machine { return c.shell.machine }

// read returns a file's content or the error text cat would print.
func (c *cmd) read(name string) (string, string) {
	full := c.abs(name)
	machine := c.machine()
	node := machine.FS.Get(full)
	switch {
	case full == "/etc/passwd" || full == "/etc/group" || full == "/etc/hostname":
		content, _ := machine.ReadFile(full)
		return content, ""
	case node == nil:
		return "", name + ": No such file or directory"
	case node.Dir:
		return "", name + ": Is a directory"
	case !machine.access(c.eff, full, 4):
		return "", name + ": Permission denied"
	}

	return node.Content, ""
}

// flags splits args into single-letter flags and positional words. valued flags consume the next word.
func splitFlags(args []string, valued string) (map[rune]string, []string) {
	flags := map[rune]string{}
	rest := []string{}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if len(arg) > 1 && arg[0] == '-' && !strings.HasPrefix(arg, "--") && arg != "-" {
			for position, letter := range arg[1:] {
				if strings.ContainsRune(valued, letter) {
					if position+2 < len(arg) {
						flags[letter] = arg[position+2:]
					} else if index+1 < len(args) {
						index++
						flags[letter] = args[index]
					}
					break
				}
				flags[letter] = "1"
			}
			continue
		}
		rest = append(rest, arg)
	}

	return flags, rest
}

func cmdCat(c *cmd) result {
	if len(c.args) == 0 {
		return result{out: c.stdin}
	}
	out, status := strings.Builder{}, 0
	for _, name := range c.args {
		content, problem := c.read(name)
		if problem != "" {
			out.WriteString("cat: " + problem + "\n")
			status = 1
			continue
		}
		out.WriteString(content)
	}

	return result{out: out.String(), status: status}
}

func modeString(node *Node) string {
	if node == nil {
		return "----------"
	}
	kind := "-"
	if node.Dir {
		kind = "d"
	} else if node.Link != "" {
		kind = "l"
	}
	letters := "rwxrwxrwx"
	out := []byte(kind)
	for position := 0; position < 9; position++ {
		if node.Mode&(1<<(8-position)) != 0 {
			out = append(out, letters[position])
		} else {
			out = append(out, '-')
		}
	}

	return string(out)
}

func cmdLs(c *cmd) result {
	flags, targets := splitFlags(c.args, "")
	if len(targets) == 0 {
		targets = []string{"."}
	}
	machine := c.machine()
	out, status := strings.Builder{}, 0
	for _, target := range targets {
		full := c.abs(target)
		if listing, handled := procFdListing(machine, c.eff, full, flags['l'] != ""); handled {
			out.WriteString(listing)
			continue
		}
		node := machine.FS.Lstat(full)
		if node == nil {
			out.WriteString(fmt.Sprintf("ls: cannot access '%s': No such file or directory\n", target))
			status = 2
			continue
		}
		names := []string{path.Base(full)}
		base := pathDir(full)
		if node.Dir && flags['d'] == "" {
			if !machine.access(c.eff, full, 4) {
				out.WriteString(fmt.Sprintf("ls: cannot open directory '%s': Permission denied\n", target))
				status = 2
				continue
			}
			names, base = machine.FS.Children(full), full
			if len(targets) > 1 {
				out.WriteString(target + ":\n")
			}
		}
		for _, name := range names {
			if strings.HasPrefix(name, ".") && flags['a'] == "" {
				continue
			}
			child := machine.FS.Lstat(strings.TrimSuffix(base, "/") + "/" + name)
			if child == nil {
				continue
			}
			if flags['l'] != "" {
				out.WriteString(fmt.Sprintf("%s 1 %-8s %-8s %8d %s %s\n", modeString(child), child.Owner, child.Group, entrySize(child), child.MTime.Format("Jan _2 15:04"), name))
			} else {
				out.WriteString(name + "\n")
			}
		}
	}

	return result{out: out.String(), status: status}
}

func cmdCd(c *cmd) result {
	target := "~"
	if len(c.args) > 0 {
		target = c.args[0]
	}
	full := c.abs(target)
	node := c.machine().FS.Get(full)
	if node == nil || !node.Dir {
		return result{out: "bash: cd: " + target + ": No such file or directory\n", status: 1}
	}
	c.shell.cwd = full

	return result{}
}

func cmdPwd(c *cmd) result { return result{out: c.shell.cwd + "\n"} }

// fail formats a "cmd: target: reason" line.
func fail(command string, target string, reason string) result {
	return result{out: fmt.Sprintf("%s: %s: %s\n", command, target, reason), status: 1}
}

func cmdMkdir(c *cmd) result {
	flags, targets := splitFlags(c.args, "m")
	machine := c.machine()
	for _, target := range targets {
		full := c.abs(target)
		if machine.FS.Exists(full) {
			if flags['p'] == "" {
				return fail("mkdir", "cannot create directory '"+target+"'", "File exists")
			}
			continue
		}
		parent := pathDir(full)
		if !machine.FS.Exists(parent) && flags['p'] == "" {
			return fail("mkdir", "cannot create directory '"+target+"'", "No such file or directory")
		}
		if machine.FS.Exists(parent) && !machine.canCreateIn(c.eff, parent) {
			return fail("mkdir", "cannot create directory '"+target+"'", "Permission denied")
		}
		machine.FS.MkdirAll(full, c.eff, c.eff, 0o755, machine.Now)
	}

	return result{}
}

func cmdTouch(c *cmd) result {
	machine := c.machine()
	for _, target := range c.args {
		full := c.abs(target)
		if node := machine.FS.Get(full); node != nil {
			node.MTime = machine.Now
			continue
		}
		if !machine.canCreateIn(c.eff, pathDir(full)) {
			if !machine.FS.Exists(pathDir(full)) {
				return fail("touch", "cannot touch '"+target+"'", "No such file or directory")
			}

			return fail("touch", "cannot touch '"+target+"'", "Permission denied")
		}
		if err := machine.FS.Put(full, &Node{Owner: c.eff, Group: c.eff, Mode: 0o644, MTime: machine.Now}); err != nil {
			return fail("touch", "cannot touch '"+target+"'", err.Error())
		}
	}

	return result{}
}

func cmdRm(c *cmd) result {
	flags, targets := splitFlags(c.args, "")
	machine := c.machine()
	recursive := flags['r'] != "" || flags['R'] != ""
	for _, target := range targets {
		full := c.abs(target)
		if full == "/" {
			return result{out: "rm: it is dangerous to operate recursively on '/'\nrm: use --no-preserve-root to override this failsafe\n", status: 1}
		}
		node := machine.FS.Lstat(full)
		if node == nil {
			if flags['f'] == "" {
				return fail("rm", "cannot remove '"+target+"'", "No such file or directory")
			}
			continue
		}
		if node.Dir && !recursive {
			return fail("rm", "cannot remove '"+target+"'", "Is a directory")
		}
		if !machine.canCreateIn(c.eff, pathDir(full)) {
			return fail("rm", "cannot remove '"+target+"'", "Permission denied")
		}
		for _, name := range machine.FS.Under(full) {
			machine.deleteNode(name)
		}
	}

	return result{}
}

// deleteNode removes a file; a process that still has it open keeps holding its space.
func (machine *Machine) deleteNode(name string) {
	node := machine.FS.Lstat(name)
	if node == nil {
		return
	}
	for _, proc := range machine.Procs {
		for index, held := range proc.HoldsOpen {
			if held == name {
				proc.HoldsOpen = append(proc.HoldsOpen[:index], proc.HoldsOpen[index+1:]...)
				proc.HoldsDeleted = &HeldDeleted{Path: name, SizeKB: node.SizeKB()}
				break
			}
		}
	}
	machine.FS.Remove(name)
}

func cmdMv(c *cmd) result {
	if len(c.args) < 2 {
		return result{out: "mv: missing file operand\n", status: 1}
	}

	return moveOrCopy(c, true, c.args)
}

func cmdCp(c *cmd) result {
	flags, rest := splitFlags(c.args, "")
	_ = flags
	if len(rest) < 2 {
		return result{out: "cp: missing file operand\n", status: 1}
	}

	return moveOrCopy(c, false, rest)
}

func moveOrCopy(c *cmd, move bool, args []string) result {
	machine := c.machine()
	destination := c.abs(args[len(args)-1])
	for _, source := range args[:len(args)-1] {
		from := c.abs(source)
		if !machine.FS.Exists(from) {
			return fail(map[bool]string{true: "mv", false: "cp"}[move], "cannot stat '"+source+"'", "No such file or directory")
		}
		target := destination
		if node := machine.FS.Get(destination); node != nil && node.Dir {
			target = destination + "/" + path.Base(from)
		}
		if !machine.canCreateIn(c.eff, pathDir(target)) {
			return fail("mv", "cannot create '"+target+"'", "Permission denied")
		}
		for _, name := range machine.FS.Under(from) {
			node := *machine.FS.Lstat(name)
			node.MTime = machine.Now
			if !move {
				node.Owner, node.Group = c.eff, c.eff
			}
			if err := machine.FS.Put(target+strings.TrimPrefix(name, from), &node); err != nil {
				return fail("cp", target, err.Error())
			}
			if move {
				machine.FS.Remove(name)
			}
		}
	}

	return result{}
}

func cmdLn(c *cmd) result {
	flags, rest := splitFlags(c.args, "")
	if len(rest) != 2 {
		return result{out: "ln: missing file operand\n", status: 1}
	}
	machine := c.machine()
	link := c.abs(rest[1])
	if node := machine.FS.Get(link); node != nil && node.Dir {
		link += "/" + path.Base(rest[0])
	}
	if machine.FS.Exists(link) {
		return fail("ln", "failed to create symbolic link '"+rest[1]+"'", "File exists")
	}
	if !machine.canCreateIn(c.eff, pathDir(link)) {
		return fail("ln", "failed to create symbolic link '"+rest[1]+"'", "Permission denied")
	}
	if flags['s'] == "" {
		return result{out: "ln: only symbolic links are supported here; use ln -s\n", status: 1}
	}
	target := rest[0]
	_ = machine.FS.Put(link, &Node{Link: target, Owner: c.eff, Group: c.eff, Mode: 0o777, MTime: machine.Now})

	return result{}
}

var symbolicMode = regexp.MustCompile(`^([ugoa]*)([+\-=])([rwxX]*)$`)

// applyMode returns the new permission bits after an octal or symbolic mode string.
func applyMode(current int, spec string, isDir bool) (int, bool) {
	if number, err := strconv.ParseInt(spec, 8, 32); err == nil {
		return int(number), true
	}
	mode := current
	for _, part := range strings.Split(spec, ",") {
		match := symbolicMode.FindStringSubmatch(part)
		if match == nil {
			return 0, false
		}
		who, op, perms := match[1], match[2], match[3]
		if who == "" || who == "a" {
			who = "ugo"
		}
		bits := 0
		for _, perm := range perms {
			if perm == 'X' {
				if isDir || current&0o111 != 0 {
					bits |= 1
				}

				continue
			}
			bits |= map[rune]int{'r': 4, 'w': 2, 'x': 1}[perm]
		}
		for _, target := range who {
			shift := map[rune]int{'u': 6, 'g': 3, 'o': 0}[target]
			switch op {
			case "+":
				mode |= bits << shift
			case "-":
				mode &^= bits << shift
			case "=":
				mode = mode&^(7<<shift) | bits<<shift
			}
		}
	}

	return mode, true
}

func cmdChmod(c *cmd) result {
	flags, rest := splitFlags(c.args, "")
	if len(rest) < 2 {
		return result{out: "chmod: missing operand\n", status: 1}
	}
	machine := c.machine()
	for _, target := range rest[1:] {
		full := c.abs(target)
		if machine.FS.Get(full) == nil {
			return fail("chmod", "cannot access '"+target+"'", "No such file or directory")
		}
		names := []string{full}
		if flags['R'] != "" {
			names = machine.FS.Under(full)
		}
		for _, name := range names {
			node := machine.FS.Lstat(name)
			if node == nil || node.Link != "" {
				continue
			}
			if c.eff != "root" && node.Owner != c.eff {
				return fail("chmod", "changing permissions of '"+target+"'", "Operation not permitted")
			}
			mode, ok := applyMode(node.Mode, rest[0], node.Dir)
			if !ok {
				return result{out: "chmod: invalid mode: '" + rest[0] + "'\n", status: 1}
			}
			node.Mode = mode
		}
	}

	return result{}
}

func chownCommon(c *cmd, name string, owner string, group string) result {
	flags, rest := splitFlags(c.args, "")
	_ = flags
	if len(rest) < 2 {
		return result{out: name + ": missing operand\n", status: 1}
	}
	if c.eff != "root" {
		return fail(name, "changing ownership of '"+rest[1]+"'", "Operation not permitted")
	}
	machine := c.machine()
	owner, group = "", ""
	spec := rest[0]
	if name == "chgrp" {
		group = spec
	} else {
		owner, group, _ = strings.Cut(spec, ":")
	}
	if owner != "" && machine.FindUser(owner) == nil {
		return result{out: fmt.Sprintf("%s: invalid user: '%s'\n", name, spec), status: 1}
	}
	if group != "" {
		if _, exists := machine.Groups[group]; !exists {
			return result{out: fmt.Sprintf("%s: invalid group: '%s'\n", name, spec), status: 1}
		}
	}
	for _, target := range rest[1:] {
		full := c.abs(target)
		if machine.FS.Get(full) == nil {
			return fail(name, "cannot access '"+target+"'", "No such file or directory")
		}
		names := []string{full}
		if flags['R'] != "" {
			names = machine.FS.Under(full)
		}
		for _, entry := range names {
			node := machine.FS.Lstat(entry)
			if node == nil {
				continue
			}
			if owner != "" {
				node.Owner = owner
			}
			if group != "" {
				node.Group = group
			}
		}
	}

	return result{}
}

func cmdChown(c *cmd) result { return chownCommon(c, "chown", "", "") }
func cmdChgrp(c *cmd) result { return chownCommon(c, "chgrp", "", "") }

func cmdFile(c *cmd) result {
	machine := c.machine()
	out := strings.Builder{}
	for _, target := range c.args {
		node := machine.FS.Get(c.abs(target))
		switch {
		case node == nil:
			out.WriteString(target + ": cannot open `" + target + "' (No such file or directory)\n")
		case node.Dir:
			out.WriteString(target + ": directory\n")
		case node.Content == "" && node.ExtraKB == 0:
			out.WriteString(target + ": empty\n")
		default:
			kind := "ASCII text"
			if strings.HasPrefix(node.Content, "#!/bin/bash") {
				kind = "Bourne-Again shell script, ASCII text executable"
			} else if strings.HasPrefix(node.Content, "#!/bin/sh") {
				kind = "POSIX shell script, ASCII text executable"
			}
			if strings.Contains(node.Content, "\r\n") {
				kind += ", with CRLF line terminators"
			}
			out.WriteString(target + ": " + kind + "\n")
		}
	}

	return result{out: out.String()}
}

func cmdNamei(c *cmd) result {
	_, targets := splitFlags(c.args, "")
	if len(targets) == 0 {
		return result{out: "namei: missing pathname\n", status: 1}
	}
	machine := c.machine()
	full := c.abs(targets[0])
	out := strings.Builder{}
	out.WriteString("f: " + full + "\n")
	current := ""
	root := machine.FS.Get("/")
	if root == nil {
		root = &Node{Owner: "?", Group: "?"}
	}
	out.WriteString(fmt.Sprintf(" %s %-5s %-5s /\n", modeString(root), root.Owner, root.Group))
	for _, part := range strings.Split(strings.Trim(full, "/"), "/") {
		current += "/" + part
		node := machine.FS.Get(current)
		if node == nil {
			out.WriteString(fmt.Sprintf(" %s - No such file or directory\n", part))
			break
		}
		out.WriteString(fmt.Sprintf(" %s %-5s %-5s %s\n", modeString(node), node.Owner, node.Group, part))
	}

	return result{out: out.String()}
}

func humanKB(kb int) string {
	switch {
	case kb >= 1024*1024:
		return fmt.Sprintf("%.1fG", float64(kb)/1024/1024)
	case kb >= 1024:
		return fmt.Sprintf("%dM", (kb+1023)/1024)
	}

	return fmt.Sprintf("%dK", kb)
}

func cmdDu(c *cmd) result {
	flags, targets := splitFlags(c.args, "")
	_ = flags
	if len(targets) == 0 {
		targets = []string{"."}
	}
	machine := c.machine()
	out := strings.Builder{}
	for _, target := range targets {
		full := c.abs(target)
		if !machine.FS.Exists(full) {
			out.WriteString(fmt.Sprintf("du: cannot access '%s': No such file or directory\n", target))
			continue
		}
		total := 0
		for _, name := range machine.FS.Under(full) {
			if node := machine.FS.Lstat(name); node != nil {
				total += node.SizeKB()
			}
		}
		if flags['h'] != "" {
			out.WriteString(fmt.Sprintf("%s\t%s\n", humanKB(max(total, 4)), target))
		} else {
			out.WriteString(fmt.Sprintf("%d\t%s\n", total, target))
		}
	}

	return result{out: out.String()}
}

func cmdDf(c *cmd) result {
	flags, targets := splitFlags(c.args, "")
	machine := c.machine()
	paths := []string{"/"}
	for _, mount := range machine.FS.mounts {
		paths = append(paths, mount.Path)
	}
	if len(targets) > 0 {
		paths = []string{c.abs(targets[0])}
	}
	out := strings.Builder{}
	if flags['i'] != "" {
		out.WriteString("Filesystem      Inodes IUsed   IFree IUse% Mounted on\n")
	} else {
		out.WriteString("Filesystem      Size  Used Avail Use% Mounted on\n")
	}
	for _, name := range paths {
		usedKB, capKB, usedInodes, capInodes, mount := machine.DiskUsage(name)
		device := "/dev/sda1"
		if mount != "/" {
			device = "tmpfs"
		}
		if flags['i'] != "" {
			out.WriteString(fmt.Sprintf("%-14s %7d %5d %7d %4d%% %s\n", device, capInodes, usedInodes, capInodes-usedInodes, percent(usedInodes, capInodes), mount))
		} else if flags['h'] != "" {
			out.WriteString(fmt.Sprintf("%-14s %5s %5s %5s %3d%% %s\n", device, humanKB(capKB), humanKB(usedKB), humanKB(capKB-usedKB), percent(usedKB, capKB), mount))
		} else {
			out.WriteString(fmt.Sprintf("%-14s %9d %9d %9d %3d%% %s\n", device, capKB, usedKB, capKB-usedKB, percent(usedKB, capKB), mount))
		}
	}

	return result{out: out.String()}
}

// percent rounds up, as df does.
func percent(used int, total int) int {
	if total == 0 {
		return 0
	}

	return (used*100 + total - 1) / total
}

// truncateProc empties the file behind /proc/PID/fd/N.
func (machine *Machine) truncateProc(name string) bool {
	parts := strings.Split(strings.Trim(name, "/"), "/")
	if len(parts) != 4 || parts[0] != "proc" || parts[2] != "fd" {
		return false
	}
	proc := machine.ProcByPID(atoi(parts[1]))
	if proc == nil {
		return false
	}
	if proc.HoldsDeleted != nil {
		proc.HoldsDeleted.SizeKB = 0
		return true
	}
	if atoi(parts[3]) >= 3 && len(proc.HoldsOpen) > atoi(parts[3])-3 {
		if node := machine.FS.Get(proc.HoldsOpen[atoi(parts[3])-3]); node != nil {
			node.Content, node.ExtraKB = "", 0
			return true
		}
	}

	return false
}

func cmdTruncate(c *cmd) result {
	flags, rest := splitFlags(c.args, "s")
	if flags['s'] == "" || len(rest) != 1 {
		return result{out: "truncate: you must specify either '--size' or '--reference'\n", status: 1}
	}
	machine := c.machine()
	full := c.abs(rest[0])
	if strings.HasPrefix(full, "/proc/") {
		if c.eff == "root" && machine.truncateProc(full) {
			return result{}
		}

		return fail("truncate", "cannot open '"+rest[0]+"' for writing", "Permission denied")
	}
	node := machine.FS.Get(full)
	if node == nil {
		return fail("truncate", "cannot open '"+rest[0]+"' for writing", "No such file or directory")
	}
	if !machine.access(c.eff, full, 2) {
		return fail("truncate", "cannot open '"+rest[0]+"' for writing", "Permission denied")
	}
	if atoi(flags['s']) == 0 {
		node.Content, node.ExtraKB = "", 0
	}

	return result{}
}

func cmdEcho(c *cmd) result {
	args := c.args
	newline := "\n"
	if len(args) > 0 && args[0] == "-n" {
		args, newline = args[1:], ""
	}

	return result{out: strings.Join(args, " ") + newline}
}

func cmdPrintf(c *cmd) result {
	if len(c.args) == 0 {
		return result{out: "printf: usage: printf [-v var] format [arguments]\n", status: 2}
	}
	text := strings.NewReplacer(`\n`, "\n", `\t`, "\t", `\r`, "\r").Replace(c.args[0])
	rest := make([]any, 0, len(c.args)-1)
	for _, arg := range c.args[1:] {
		rest = append(rest, arg)
	}
	if len(rest) > 0 {
		text = fmt.Sprintf(strings.ReplaceAll(text, "%s", "%s"), rest...)
	}

	return result{out: text}
}

func cmdDate(c *cmd) result {
	now := c.machine().Now
	if len(c.args) > 0 && strings.HasPrefix(c.args[0], "+") {
		replacer := strings.NewReplacer("%F", "2006-01-02", "%T", "15:04:05", "%H", "15", "%M", "04", "%S", "05", "%Y", "2006", "%m", "01", "%d", "02")
		layout := replacer.Replace(strings.TrimPrefix(c.args[0], "+"))
		if c.args[0] == "+%s" {
			return result{out: strconv.FormatInt(now.Unix(), 10) + "\n"}
		}

		return result{out: now.Format(layout) + "\n"}
	}

	return result{out: now.Format("Mon Jan _2 15:04:05 MST 2006") + "\n"}
}

func cmdSleep(c *cmd) result {
	if len(c.args) != 1 {
		return result{out: "sleep: missing operand\n", status: 1}
	}
	seconds, err := strconv.Atoi(c.args[0])
	if err != nil {
		return result{out: "sleep: invalid time interval '" + c.args[0] + "'\n", status: 1}
	}
	c.machine().Advance(time.Duration(min(seconds, 3600)) * time.Second)

	return result{}
}

func cmdTrue(c *cmd) result  { return result{} }
func cmdFalse(c *cmd) result { return result{status: 1} }

// lookup finds a command on the shell's PATH.
func (shell *Shell) lookup(name string) (string, bool) {
	if _, found := builtins[name]; found {
		return "/usr/bin/" + name, true
	}
	for _, dir := range strings.Split(shell.env["PATH"], ":") {
		if shell.machine.FS.Exists(dir + "/" + name) {
			return dir + "/" + name, true
		}
	}

	return "", false
}

func cmdWhich(c *cmd) result {
	out, status := strings.Builder{}, 0
	for _, name := range c.args {
		if found, ok := c.shell.lookup(name); ok {
			out.WriteString(found + "\n")
		} else {
			status = 1
		}
	}

	return result{out: out.String(), status: status}
}

func cmdCommand(c *cmd) result {
	if len(c.args) >= 2 && c.args[0] == "-v" {
		return cmdWhich(&cmd{args: c.args[1:], eff: c.eff, shell: c.shell})
	}

	return result{out: "command: usage: command -v name\n", status: 1}
}

func cmdNano(c *cmd) result {
	if c.shell.depth > 0 || c.shell.inCron || c.stdin != "" {
		return result{out: "Too many errors from stdin\n", status: 1}
	}
	name := ""
	for _, arg := range c.args {
		if !strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "+") {
			name = arg
		}
	}
	editor, problem := OpenEditor(c.machine(), c.eff, c.shell.cwd, name)
	if editor == nil {
		return result{out: problem, status: 1}
	}
	c.shell.pending = editor

	return result{}
}

func cmdVi(c *cmd) result {
	return result{out: "vim is not installed in this lab terminal. Use nano instead, for example: nano FILE\n", status: 1}
}

func cmdSh(c *cmd) result {
	if len(c.args) >= 2 && c.args[0] == "-c" {
		sub := &Shell{machine: c.machine(), user: c.eff, cwd: c.shell.cwd, env: c.shell.env, inCron: c.shell.inCron, depth: c.shell.depth + 1}
		if sub.depth > 4 {
			return result{status: 1}
		}

		return result{out: sub.Exec(c.args[1])}
	}

	return result{out: "bash: interactive shells are not available here\n", status: 1}
}

func cmdWc(c *cmd) result {
	text := c.stdin
	if len(c.args) > 1 {
		content, problem := c.read(c.args[len(c.args)-1])
		if problem != "" {
			return result{out: "wc: " + problem + "\n", status: 1}
		}
		text = content
	}
	if len(c.args) > 0 && c.args[0] == "-l" {
		return result{out: fmt.Sprintf("%d\n", strings.Count(text, "\n"))}
	}

	return result{out: "wc: only wc -l is supported in this lab\n", status: 1}
}

func headTail(c *cmd, head bool) result {
	name := map[bool]string{true: "head", false: "tail"}[head]
	count, fromStart, negative := 10, false, false
	args := c.args
	if len(args) >= 2 && args[0] == "-n" {
		spec := args[1]
		args = args[2:]
		switch {
		case strings.HasPrefix(spec, "+"):
			fromStart, spec = true, spec[1:]
		case strings.HasPrefix(spec, "-"):
			negative, spec = true, spec[1:]
		}
		number, err := strconv.Atoi(spec)
		if err != nil || number < 0 {
			return result{out: fmt.Sprintf("%s: invalid number of lines: '%s'\n", name, spec), status: 1}
		}
		count = number
	}
	text := c.stdin
	if len(args) > 0 {
		content, problem := c.read(args[0])
		if problem != "" {
			return result{out: name + ": cannot open '" + args[0] + "' for reading: " + strings.SplitN(problem, ": ", 2)[len(strings.SplitN(problem, ": ", 2))-1] + "\n", status: 1}
		}
		text = content
	}
	if text == "" {
		return result{}
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	total := len(lines)
	switch {
	case head && negative:
		lines = lines[:max(0, total-count)]
	case head:
		lines = lines[:min(count, total)]
	case fromStart:
		lines = lines[min(max(count-1, 0), total):]
	default:
		lines = lines[max(0, total-count):]
	}
	if len(lines) == 0 {
		return result{}
	}

	return result{out: strings.Join(lines, "\n") + "\n"}
}

func cmdHead(c *cmd) result { return headTail(c, true) }
func cmdTail(c *cmd) result { return headTail(c, false) }

func cmdGrep(c *cmd) result {
	quiet, count, ignoreCase, invert, recursive, extended := false, false, false, false, false, false
	positional := []string{}
	for _, arg := range c.args {
		if strings.HasPrefix(arg, "-") && len(positional) == 0 && len(arg) > 1 {
			for _, flag := range arg[1:] {
				switch flag {
				case 'q':
					quiet = true
				case 'c':
					count = true
				case 'i':
					ignoreCase = true
				case 'v':
					invert = true
				case 'E':
					extended = true
				case 'r', 'R', 'n', 'w', 'H':
					recursive = recursive || flag == 'r' || flag == 'R'
				default:
					return result{out: fmt.Sprintf("grep: invalid option -- '%c'\n", flag), status: 2}
				}
			}
			continue
		}
		positional = append(positional, arg)
	}
	_ = recursive
	if len(positional) == 0 {
		return result{out: "Usage: grep [OPTION]... PATTERNS [FILE]...\n", status: 2}
	}
	pattern := positional[0]
	if !extended {
		pattern = breToGo(pattern)
	}
	if ignoreCase {
		pattern = "(?i)" + pattern
	}
	expression, err := regexp.Compile(pattern)
	if err != nil {
		return result{out: "grep: Invalid regular expression\n", status: 2}
	}
	text := c.stdin
	if len(positional) > 1 {
		content, problem := c.read(positional[1])
		if problem != "" {
			return result{out: "grep: " + problem + "\n", status: 2}
		}
		text = content
	}
	matches := []string{}
	for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		if line != "" && expression.MatchString(line) != invert {
			matches = append(matches, line)
		}
	}
	status := 1
	if len(matches) > 0 {
		status = 0
	}
	switch {
	case quiet:
		return result{status: status}
	case count:
		return result{out: fmt.Sprintf("%d\n", len(matches)), status: status}
	case len(matches) == 0:
		return result{status: status}
	}

	return result{out: strings.Join(matches, "\n") + "\n"}
}

func cmdTee(c *cmd) result {
	flags, targets := splitFlags(c.args, "")
	machine := c.machine()
	for _, target := range targets {
		full := c.abs(target)
		content := c.stdin
		if flags['a'] != "" {
			if existing, found := machine.ReadFile(full); found {
				content = existing + content
			}
		}
		node := machine.FS.Get(full)
		if (node != nil && !machine.access(c.eff, full, 2)) || (node == nil && !machine.canCreateIn(c.eff, pathDir(full))) {
			return fail("tee", target, "Permission denied")
		}
		if err := machine.WriteFile(full, content, c.eff); err != nil {
			return fail("tee", target, err.Error())
		}
	}

	return result{out: c.stdin}
}

func cmdDos2unix(c *cmd) result {
	machine := c.machine()
	out := strings.Builder{}
	for _, target := range c.args {
		full := c.abs(target)
		node := machine.FS.Get(full)
		if node == nil {
			return result{out: "dos2unix: " + target + ": No such file or directory\n", status: 1}
		}
		if !machine.access(c.eff, full, 2) {
			return result{out: "dos2unix: Failed to open temporary output file: Permission denied, skipping file " + target + "\n", status: 1}
		}
		node.Content = strings.ReplaceAll(node.Content, "\r\n", "\n")
		out.WriteString("dos2unix: converting file " + target + " to Unix format...\n")
	}

	return result{out: out.String()}
}

// entrySize is the byte size ls shows: real content length plus any filler, or 4096 for a folder.
func entrySize(node *Node) int {
	if node.Dir {
		return 4096
	}

	return len(node.Content) + node.ExtraKB*1024
}

var procFdPattern = regexp.MustCompile(`^/proc/(\d+)/fd/?$`)

// procFdListing shows /proc/PID/fd, which is how a learner finds the number of a deleted file a process still holds.
func procFdListing(machine *Machine, user string, full string, long bool) (string, bool) {
	match := procFdPattern.FindStringSubmatch(full)
	if match == nil {
		return "", false
	}
	proc := machine.ProcByPID(atoi(match[1]))
	if proc == nil {
		return fmt.Sprintf("ls: cannot access '%s': No such file or directory\n", full), true
	}
	if user != "root" && proc.User != user {
		return fmt.Sprintf("ls: cannot open directory '%s': Permission denied\n", full), true
	}
	type entry struct{ fd, target string }
	entries := []entry{{"0", "/dev/null"}, {"1", "/dev/null"}, {"2", "/dev/null"}}
	next := 3
	for _, held := range proc.HoldsOpen {
		entries = append(entries, entry{strconv.Itoa(next), held})
		next++
	}
	if proc.HoldsDeleted != nil {
		entries = append(entries, entry{strconv.Itoa(next), proc.HoldsDeleted.Path + " (deleted)"})
	}
	out := strings.Builder{}
	for _, item := range entries {
		if long {
			out.WriteString(fmt.Sprintf("lrwx------ 1 %-8s %-8s 64 Dec 18 21:00 %s -> %s\n", proc.User, proc.User, item.fd, item.target))
		} else {
			out.WriteString(item.fd + "\n")
		}
	}

	return out.String(), true
}
