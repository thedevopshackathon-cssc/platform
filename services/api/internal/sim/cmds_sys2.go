package sim

import (
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
)

func init() {
	for name, handler := range map[string]func(*cmd) result{
		"uptime": cmdUptime, "free": cmdFree, "who": cmdWho, "w": cmdW, "last": cmdLast, "nproc": cmdNproc,
		"lscpu": cmdLscpu, "lsblk": cmdLsblk, "mount": cmdMount, "umount": cmdUmount, "dmesg": cmdDmesg,
		"timedatectl": cmdTimedatectl, "hostnamectl": cmdHostnamectl, "iptables": cmdIptables,
		"nslookup": cmdNslookup, "host": cmdHost, "wget": cmdWget, "apt": cmdApt, "apt-get": cmdApt,
		"dpkg": cmdDpkg, "snap": cmdSnap, "lsb_release": cmdLsbRelease, "vmstat": cmdVmstat,
		"lastlog": cmdLastlog, "groupdel": cmdGroupdel, "chage": cmdChage,
	} {
		builtins[name] = handler
	}
}

func cmdUptime(c *cmd) result {
	machine := c.machine()

	return result{out: fmt.Sprintf(" %s up 1 day,  2:14,  1 user,  load average: 0.52, 0.48, 0.44\n", machine.Now.Format("15:04:05"))}
}

func cmdFree(c *cmd) result {
	flags, _ := splitFlags(c.args, "")
	header := "               total        used        free      shared  buff/cache   available\n"
	switch {
	case flags['h'] != "" || hasLongFlag(c.args, "--human"):
		return result{out: header + "Mem:           3.8Gi       793Mi       1.9Gi       1.0Mi       1.1Gi       2.8Gi\nSwap:          2.0Gi          0B       2.0Gi\n"}
	case flags['m'] != "":
		return result{out: header + "Mem:            3877         793        1964           1        1118        2823\nSwap:           2047           0        2047\n"}
	}

	return result{out: header + "Mem:         3969864      812340     2012112        1264     1145412     2891028\nSwap:        2097148           0     2097148\n"}
}

func hasLongFlag(args []string, flag string) bool {
	for _, arg := range args {
		if arg == flag {
			return true
		}
	}

	return false
}

func cmdWho(c *cmd) result {
	machine := c.machine()

	return result{out: fmt.Sprintf("learner  pts/0        %s (10.0.2.2)\n", machine.Now.Format("2006-01-02 15:04"))}
}

func cmdW(c *cmd) result {
	machine := c.machine()

	return result{out: fmt.Sprintf(" %s up 1 day,  2:14,  1 user,  load average: 0.52, 0.48, 0.44\nUSER     TTY      FROM             LOGIN@   IDLE   JCPU   PCPU WHAT\nlearner  pts/0    10.0.2.2         %s    0.00s  0.04s  0.00s w\n", machine.Now.Format("15:04:05"), machine.Now.Format("15:04"))}
}

func cmdLast(c *cmd) result {
	machine := c.machine()
	stamp := machine.Now.Format("Mon Jan _2 15:04")

	return result{out: fmt.Sprintf("learner  pts/0        10.0.2.2         %s   still logged in\nreboot   system boot  5.15.0-101-gener Mon Jan  1 00:00   still running\n\nwtmp begins Mon Jan  1 00:00:00 2024\n", stamp)}
}

func cmdLastlog(c *cmd) result {
	return result{out: "Username         Port     From             Latest\nroot                                       **Never logged in**\nlearner          pts/0    10.0.2.2         Mon Jan  1 00:00:00 +0000 2024\n"}
}

func cmdNproc(c *cmd) result { return result{out: "2\n"} }

func cmdLscpu(c *cmd) result {
	return result{out: "Architecture:                    x86_64\nCPU op-mode(s):                  32-bit, 64-bit\nCPU(s):                          2\nThread(s) per core:              1\nCore(s) per socket:              2\nModel name:                      Virtual CPU @ 2.40GHz\n"}
}

func cmdVmstat(c *cmd) result {
	return result{out: "procs -----------memory---------- ---swap-- -----io---- -system-- ------cpu-----\n r  b   swpd   free   buff  cache   si   so    bi    bo   in   cs us sy id wa st\n 1  0      0 2012112  91344 1054068    0    0    12     8   92  140  3  1 96  0  0\n"}
}

func cmdLsblk(c *cmd) result {
	machine := c.machine()
	out := strings.Builder{}
	out.WriteString("NAME   MAJ:MIN RM  SIZE RO TYPE MOUNTPOINTS\nsda      8:0    0   40G  0 disk \n└─sda1   8:1    0   40G  0 part /\n")
	for index, mount := range machine.FS.mounts {
		out.WriteString(fmt.Sprintf("sd%c      8:%d   0 %5s  0 disk %s\n", 'b'+index, 16*(index+1), humanKB(mount.CapKB), mount.Path))
	}

	return result{out: out.String()}
}

func cmdMount(c *cmd) result {
	machine := c.machine()
	if len(c.args) > 0 {
		if c.eff != "root" {
			return result{out: "mount: only root can do that\n", status: 1}
		}

		return result{out: "mount: this lab terminal cannot attach new disks\n", status: 1}
	}
	out := strings.Builder{}
	out.WriteString("/dev/sda1 on / type ext4 (rw,relatime)\nproc on /proc type proc (rw,nosuid,nodev,noexec,relatime)\nsysfs on /sys type sysfs (rw,nosuid,nodev,noexec,relatime)\n")
	for _, mount := range machine.FS.mounts {
		out.WriteString(fmt.Sprintf("tmpfs on %s type tmpfs (rw,relatime,size=%dk)\n", mount.Path, mount.CapKB))
	}

	return result{out: out.String()}
}

func cmdUmount(c *cmd) result {
	if len(c.args) == 0 {
		return result{out: "umount: bad usage\nTry 'umount --help' for more information.\n", status: 1}
	}
	if c.eff != "root" {
		return result{out: fmt.Sprintf("umount: %s: must be superuser to unmount.\n", c.args[0]), status: 1}
	}

	return result{out: fmt.Sprintf("umount: %s: target is busy.\n", c.args[0]), status: 32}
}

func cmdDmesg(c *cmd) result {
	if c.eff != "root" {
		return result{out: "dmesg: read kernel buffer failed: Operation not permitted\n", status: 1}
	}

	return result{out: "[    0.000000] Linux version 5.15.0-101-generic\n[    1.204518] EXT4-fs (sda1): mounted filesystem with ordered data mode\n[    5.318224] systemd[1]: Started Journal Service.\n"}
}

func cmdTimedatectl(c *cmd) result {
	machine := c.machine()

	return result{out: fmt.Sprintf("               Local time: %s\n           Universal time: %s\n                 Time zone: Etc/UTC (UTC, +0000)\nSystem clock synchronized: yes\n              NTP service: active\n", machine.Now.Format("Mon 2006-01-02 15:04:05 UTC"), machine.Now.Format("Mon 2006-01-02 15:04:05 UTC"))}
}

func cmdHostnamectl(c *cmd) result {
	machine := c.machine()

	return result{out: fmt.Sprintf("   Static hostname: %s\n         Icon name: computer-vm\n  Operating System: Ubuntu 22.04.4 LTS\n            Kernel: Linux 5.15.0-101-generic\n      Architecture: x86-64\n", machine.Hostname)}
}

func cmdLsbRelease(c *cmd) result {
	return result{out: "Distributor ID:\tUbuntu\nDescription:\tUbuntu 22.04.4 LTS\nRelease:\t22.04\nCodename:\tjammy\n"}
}

func cmdIptables(c *cmd) result {
	if c.eff != "root" {
		return result{out: "iptables v1.8.7 (nf_tables): Could not fetch rule set generation id: Permission denied (you must be root)\n", status: 4}
	}

	return result{out: "iptables: this server uses ufw; use 'ufw status' to read the firewall\n", status: 1}
}

func cmdNslookup(c *cmd) result {
	if len(c.args) == 0 {
		return result{out: "nslookup: interactive mode is not available here\n", status: 1}
	}
	answer := cmdDig(&cmd{args: []string{"+short", c.args[0]}, eff: c.eff, shell: c.shell})
	address := strings.TrimSpace(answer.out)
	if address == "" {
		return result{out: fmt.Sprintf("Server:\t\t127.0.0.53\nAddress:\t127.0.0.53#53\n\n** server can't find %s: NXDOMAIN\n\n", c.args[0]), status: 1}
	}

	return result{out: fmt.Sprintf("Server:\t\t127.0.0.53\nAddress:\t127.0.0.53#53\n\nNon-authoritative answer:\nName:\t%s\nAddress: %s\n\n", c.args[0], strings.Split(address, "\n")[0])}
}

func cmdHost(c *cmd) result {
	if len(c.args) == 0 {
		return result{out: "Usage: host [-aCdilrTvVw] [-c class] [-N ndots] [-t type] [-W time]\n            [-R number] [-m flag] hostname [server]\n", status: 1}
	}
	answer := cmdDig(&cmd{args: []string{"+short", c.args[0]}, eff: c.eff, shell: c.shell})
	address := strings.TrimSpace(answer.out)
	if address == "" {
		return result{out: fmt.Sprintf("Host %s not found: 3(NXDOMAIN)\n", c.args[0]), status: 1}
	}

	return result{out: fmt.Sprintf("%s has address %s\n", c.args[0], strings.Split(address, "\n")[0])}
}

// cmdWget fetches a page into a file, using the same lab web as curl.
func cmdWget(c *cmd) result {
	_, rest := splitFlags(c.args, "O")
	if len(rest) == 0 {
		return result{out: "wget: missing URL\nUsage: wget [OPTION]... [URL]...\n", status: 1}
	}
	page := cmdCurl(&cmd{args: []string{"-s", rest[len(rest)-1]}, eff: c.eff, shell: c.shell})
	if page.status != 0 {
		return result{out: fmt.Sprintf("--  %s\nConnecting... failed: Connection refused.\n", rest[len(rest)-1]), status: 4}
	}
	name := "index.html"
	if base := path.Base(strings.TrimSuffix(strings.SplitN(rest[len(rest)-1], "?", 2)[0], "/")); strings.Contains(base, ".") && !strings.Contains(base, ":") {
		name = base
	}
	if err := c.machine().WriteFile(c.abs(name), page.out, c.eff); err != nil {
		return result{out: "wget: " + name + ": " + err.Error() + "\n", status: 3}
	}

	return result{out: fmt.Sprintf("'%s' saved [%d]\n", name, len(page.out))}
}

var knownPackages = map[string]bool{"nginx": true, "curl": true, "openssh-server": true, "ufw": true, "cron": true, "nano": true, "vim": true, "net-tools": true, "sudo": true, "bash": true, "coreutils": true, "grep": true, "sed": true, "tar": true}

// cmdApt answers the way a server without internet access does.
func cmdApt(c *cmd) result {
	args := []string{}
	for _, arg := range c.args {
		if !strings.HasPrefix(arg, "-") {
			args = append(args, arg)
		}
	}
	if len(args) == 0 {
		return result{out: "apt 2.4.12 (amd64)\nUsage: apt [options] command\n\nMost used commands:\n  list - list packages based on package names\n  update - update list of available packages\n  install - install packages\n  remove - remove packages\n", status: 0}
	}
	action := args[0]
	if action == "list" || action == "search" || action == "show" || action == "policy" {
		return result{out: "Listing... Done\n"}
	}
	if c.eff != "root" {
		return result{out: "E: Could not open lock file /var/lib/dpkg/lock-frontend - open (13: Permission denied)\nE: Unable to acquire the dpkg frontend lock (/var/lib/dpkg/lock-frontend), are you root?\n", status: 100}
	}
	switch action {
	case "update":
		return result{out: "Hit:1 http://archive.ubuntu.com/ubuntu jammy InRelease\nHit:2 http://security.ubuntu.com/ubuntu jammy-security InRelease\nReading package lists... Done\nBuilding dependency tree... Done\nAll packages are up to date.\n"}
	case "upgrade", "dist-upgrade", "full-upgrade":
		return result{out: "Reading package lists... Done\nBuilding dependency tree... Done\nCalculating upgrade... Done\n0 upgraded, 0 newly installed, 0 to remove and 0 not upgraded.\n"}
	case "install", "remove", "purge", "autoremove":
		out := strings.Builder{}
		out.WriteString("Reading package lists... Done\nBuilding dependency tree... Done\n")
		for _, name := range args[1:] {
			if action == "install" && knownPackages[name] {
				out.WriteString(fmt.Sprintf("%s is already the newest version.\n0 upgraded, 0 newly installed, 0 to remove and 0 not upgraded.\n", name))
			} else if action == "install" {
				out.WriteString(fmt.Sprintf("Err:1 http://archive.ubuntu.com/ubuntu jammy/main amd64 %s\n  Temporary failure resolving 'archive.ubuntu.com'\nE: Failed to fetch package lists. This lab server has no internet access.\n", name))

				return result{out: out.String(), status: 100}
			} else {
				out.WriteString(fmt.Sprintf("Package '%s' is not installed, so not removed\n", name))
			}
		}

		return result{out: out.String()}
	}

	return result{out: fmt.Sprintf("E: Invalid operation %s\n", action), status: 100}
}

func cmdDpkg(c *cmd) result {
	if len(c.args) > 0 && (c.args[0] == "-l" || c.args[0] == "--list") {
		return result{out: "Desired=Unknown/Install/Remove/Purge/Hold\n| Status=Not/Inst/Conf-files/Unpacked/halF-conf/Half-inst/trig-aWait/Trig-pend\n|/ Err?=(none)/Reinst-required (Status,Err: uppercase=bad)\n||/ Name           Version       Architecture Description\n+++-==============-=============-============-=================================\nii  bash           5.1-6ubuntu1  amd64        GNU Bourne Again SHell\nii  curl           7.81.0-1ubuntu1 amd64      command line tool for transferring data\nii  nginx          1.18.0-6ubuntu14 amd64     small, powerful, scalable web/proxy server\nii  openssh-server 1:8.9p1-3ubuntu0 amd64     secure shell (SSH) server\nii  ufw            0.36.1-4ubuntu0 all        program for managing a Netfilter firewall\n"}
	}

	return result{out: "dpkg: error: need an action option\n", status: 2}
}

func cmdSnap(c *cmd) result {
	return result{out: "No snaps are installed yet. Try 'snap install hello-world'.\n"}
}

func cmdGroupdel(c *cmd) result {
	if c.eff != "root" {
		return result{out: "groupdel: Permission denied.\ngroupdel: cannot lock /etc/group; try again later.\n", status: 1}
	}
	if len(c.args) == 0 {
		return result{out: "Usage: groupdel [options] GROUP\n", status: 2}
	}
	machine := c.machine()
	if _, found := machine.Groups[c.args[0]]; !found {
		return result{out: fmt.Sprintf("groupdel: group '%s' does not exist\n", c.args[0]), status: 6}
	}
	delete(machine.Groups, c.args[0])
	for _, user := range machine.Users {
		kept := []string{}
		for _, group := range user.Groups {
			if group != c.args[0] {
				kept = append(kept, group)
			}
		}
		user.Groups = kept
	}

	return result{}
}

func cmdChage(c *cmd) result {
	if c.eff != "root" {
		return result{out: "chage: Permission denied.\n", status: 1}
	}

	return result{}
}

// ---- files and shell helpers ----

func cmdStat(c *cmd) result {
	if len(c.args) == 0 {
		return result{out: "stat: missing operand\nTry 'stat --help' for more information.\n", status: 1}
	}
	machine := c.machine()
	out, status := strings.Builder{}, 0

	// -c FORMAT prints only the fields asked for.
	names, format := c.args, ""
	if len(names) > 1 && (names[0] == "-c" || names[0] == "--format") {
		format, names = names[1], names[2:]
	} else if len(names) > 0 && strings.HasPrefix(names[0], "--format=") {
		format, names = strings.TrimPrefix(names[0], "--format="), names[1:]
	}

	for _, name := range names {
		full := c.abs(name)
		node := machine.FS.Lstat(full)
		if node == nil {
			out.WriteString(fmt.Sprintf("stat: cannot statx '%s': No such file or directory\n", name))
			status = 1
			continue
		}
		kind := "regular file"
		if node.Dir {
			kind = "directory"
		} else if node.Link != "" {
			kind = "symbolic link"
		}
		size := len(node.Content) + node.ExtraKB*1024
		if node.Dir {
			size = 4096
		}
		if format != "" {
			fields := strings.NewReplacer(
				"%a", fmt.Sprintf("%o", node.Mode&0o7777),
				"%A", modeString(node),
				"%U", node.Owner,
				"%G", node.Group,
				"%s", strconv.Itoa(size),
				"%n", name,
				"%F", kind,
			)
			out.WriteString(fields.Replace(format) + "\n")
			continue
		}
		stamp := node.MTime.Format("2006-01-02 15:04:05.000000000 -0700")
		out.WriteString(fmt.Sprintf("  File: %s\n  Size: %-10d\tBlocks: 8          IO Block: 4096   %s\nDevice: 801h/2049d\tInode: 131074      Links: 1\nAccess: (%04o/%s)  Uid: (%5d/%8s)   Gid: (%5d/%8s)\nAccess: %s\nModify: %s\nChange: %s\n Birth: -\n", name, size, kind, node.Mode&0o7777, modeString(node), uidOf(machine, node.Owner), node.Owner, uidOf(machine, node.Group), node.Group, stamp, stamp, stamp))
	}

	return result{out: out.String(), status: status}
}

func uidOf(machine *Machine, name string) int {
	if name == "root" {
		return 0
	}
	if user := machine.FindUser(name); user != nil {
		return user.UID
	}
	if gid, found := machine.Groups[name]; found {
		return gid
	}

	return 1000
}

func cmdRealpath(c *cmd) result {
	flags, names := splitFlags(c.args, "")
	_ = flags
	out, status := strings.Builder{}, 0
	for _, name := range names {
		full := c.abs(name)
		node := c.machine().FS.Lstat(full)
		if node != nil && node.Link != "" {
			full = Clean(path.Dir(full), node.Link)
		}
		if !c.machine().FS.Exists(full) {
			status = 1
			continue
		}
		out.WriteString(full + "\n")
	}

	return result{out: out.String(), status: status}
}

func cmdMktemp(c *cmd) result {
	machine := c.machine()
	name := fmt.Sprintf("/tmp/tmp.%08x", uint32(machine.Seed)+uint32(len(machine.FS.nodes))*2654435761)
	_, rest := splitFlags(c.args, "")
	for _, arg := range c.args {
		if arg == "-d" {
			machine.FS.MkdirAll(name, c.eff, c.eff, 0o700, machine.Now)

			return result{out: name + "\n"}
		}
	}
	_ = rest
	if err := machine.WriteFile(name, "", c.eff); err != nil {
		return result{out: "mktemp: failed to create file via template '/tmp/tmp.XXXXXXXXXX': " + err.Error() + "\n", status: 1}
	}

	return result{out: name + "\n"}
}

func cmdTree(c *cmd) result {
	machine := c.machine()
	root := "."
	if len(c.args) > 0 {
		root = c.args[len(c.args)-1]
	}
	full := c.abs(root)
	if !machine.FS.Exists(full) {
		return result{out: root + " [error opening dir]\n\n0 directories, 0 files\n", status: 2}
	}
	out, dirs, files := strings.Builder{}, 0, 0
	out.WriteString(root + "\n")
	var walk func(dir string, prefix string, depth int)
	walk = func(dir string, prefix string, depth int) {
		children := machine.FS.Children(dir)
		visible := []string{}
		for _, child := range children {
			if !strings.HasPrefix(path.Base(child), ".") {
				visible = append(visible, child)
			}
		}
		for index, child := range visible {
			branch, next := "├── ", "│   "
			if index == len(visible)-1 {
				branch, next = "└── ", "    "
			}
			out.WriteString(prefix + branch + path.Base(child) + "\n")
			if node := machine.FS.Lstat(child); node != nil && node.Dir && depth < 6 {
				dirs++
				walk(child, prefix+next, depth+1)
			} else {
				files++
			}
		}
	}
	walk(full, "", 0)
	out.WriteString(fmt.Sprintf("\n%d directories, %d files\n", dirs, files))

	return result{out: out.String()}
}

func cmdTimeout(c *cmd) result {
	args := c.args
	if len(args) > 0 && strings.HasPrefix(args[0], "-") {
		args = args[1:]
	}
	if len(args) < 2 {
		return result{out: "timeout: missing operand\nTry 'timeout --help' for more information.\n", status: 125}
	}

	return c.shell.run(args[1:], c.stdin, c.eff)
}

func cmdNohup(c *cmd) result {
	args := []string{}
	for _, arg := range c.args {
		if arg != "&" {
			args = append(args, arg)
		}
	}
	if len(args) == 0 {
		return result{out: "nohup: missing operand\nTry 'nohup --help' for more information.\n", status: 125}
	}

	return c.shell.run(args, c.stdin, c.eff)
}

// cmdSource reads a file of commands into the current shell, so its variables and aliases stay.
func cmdSource(c *cmd) result {
	if len(c.args) == 0 {
		return result{out: "bash: source: filename argument required\n", status: 2}
	}
	content, problem := c.read(c.args[0])
	if problem != "" {
		return result{out: "bash: " + c.args[0] + ": " + strings.TrimPrefix(problem, c.args[0]+": ") + "\n", status: 1}
	}
	out := strings.Builder{}
	for _, line := range splitLines(content) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out.WriteString(c.shell.Exec(line))
	}

	return result{out: out.String()}
}

func cmdWhereis(c *cmd) result {
	out := strings.Builder{}
	for _, name := range c.args {
		if found, ok := c.shell.lookup(name); ok {
			out.WriteString(fmt.Sprintf("%s: %s\n", name, found))
		} else {
			out.WriteString(name + ":\n")
		}
	}

	return result{out: out.String()}
}

var arithmetic = regexp.MustCompile(`^(-?[0-9]+)\s*([-+*/%])\s*(-?[0-9]+)$`)

func cmdExpr(c *cmd) result {
	match := arithmetic.FindStringSubmatch(strings.Join(c.args, " "))
	if match == nil {
		return result{out: "expr: syntax error: unexpected argument\n", status: 2}
	}
	left, _ := strconv.Atoi(match[1])
	right, _ := strconv.Atoi(match[3])
	value := 0
	switch match[2] {
	case "+":
		value = left + right
	case "-":
		value = left - right
	case "*":
		value = left * right
	case "/", "%":
		if right == 0 {
			return result{out: "expr: division by zero\n", status: 2}
		}
		if match[2] == "/" {
			value = left / right
		} else {
			value = left % right
		}
	}
	status := 0
	if value == 0 {
		status = 1
	}

	return result{out: strconv.Itoa(value) + "\n", status: status}
}

// cmdTest handles test and [ ... ] with one condition, as scripts and one-liners use it.
func cmdTest(c *cmd) result {
	args := c.args
	if len(args) > 0 && args[len(args)-1] == "]" {
		args = args[:len(args)-1]
	}
	negate := false
	if len(args) > 0 && args[0] == "!" {
		negate, args = true, args[1:]
	}
	truth := false
	machine := c.machine()
	switch {
	case len(args) == 1:
		truth = args[0] != ""
	case len(args) == 2:
		node := machine.FS.Get(c.abs(args[1]))
		switch args[0] {
		case "-e":
			truth = node != nil
		case "-f":
			truth = node != nil && !node.Dir
		case "-d":
			truth = node != nil && node.Dir
		case "-s":
			truth = node != nil && (len(node.Content) > 0 || node.ExtraKB > 0)
		case "-r":
			truth = node != nil && machine.access(c.eff, c.abs(args[1]), 4)
		case "-w":
			truth = node != nil && machine.access(c.eff, c.abs(args[1]), 2)
		case "-x":
			truth = node != nil && machine.access(c.eff, c.abs(args[1]), 1)
		case "-z":
			truth = args[1] == ""
		case "-n":
			truth = args[1] != ""
		}
	case len(args) == 3:
		left, right := args[0], args[2]
		leftNumber, leftErr := strconv.Atoi(left)
		rightNumber, rightErr := strconv.Atoi(right)
		bothNumbers := leftErr == nil && rightErr == nil
		switch args[1] {
		case "=", "==":
			truth = left == right
		case "!=":
			truth = left != right
		case "-eq":
			truth = bothNumbers && leftNumber == rightNumber
		case "-ne":
			truth = bothNumbers && leftNumber != rightNumber
		case "-gt":
			truth = bothNumbers && leftNumber > rightNumber
		case "-lt":
			truth = bothNumbers && leftNumber < rightNumber
		case "-ge":
			truth = bothNumbers && leftNumber >= rightNumber
		case "-le":
			truth = bothNumbers && leftNumber <= rightNumber
		}
	}
	if truth == negate {
		return result{status: 1}
	}

	return result{}
}
