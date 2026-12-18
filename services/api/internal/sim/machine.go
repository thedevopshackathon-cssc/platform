package sim

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// User is one account on the virtual machine.
type User struct {
	Name   string
	UID    int
	Shell  string
	Groups []string // supplementary groups
	Home   bool
}

// Machine is the virtual machine state. Every change goes through shell commands, so replay is exact.
type Machine struct {
	Hostname string
	IP       string
	Users    []*User
	Groups   map[string]int // group name to gid
	Files    map[string]string
	Dirs     map[string]bool
	nextUID  int
	nextGID  int
}

// NewMachine builds the starting state: the base image plus the challenge's machine block.
func NewMachine(challenge *Challenge, values Values, seed int64) *Machine {
	machine := &Machine{
		Hostname: values.Text(challenge.Machine.Hostname),
		IP:       fmt.Sprintf("172.18.%d.%d", 1+seed%200, 2+(seed/7)%250),
		Groups:   map[string]int{"root": 0, "adm": 4, "sudo": 27, "learner": 1000},
		Files:    map[string]string{},
		Dirs:     map[string]bool{"/": true, "/etc": true, "/home": true, "/tmp": true, "/home/learner": true},
		nextUID:  1001,
		nextGID:  1001,
	}
	if machine.Hostname == "" {
		machine.Hostname = "web-01"
	}

	// Base image accounts. learner has passwordless sudo through the sudo group.
	machine.Users = []*User{
		{Name: "root", UID: 0, Shell: "/bin/bash"},
		{Name: "daemon", UID: 1, Shell: "/usr/sbin/nologin"},
		{Name: "learner", UID: 1000, Shell: "/bin/bash", Groups: []string{"sudo"}, Home: true},
	}

	for _, group := range challenge.Machine.Groups {
		machine.addGroup(values.Text(group))
	}

	for _, spec := range challenge.Machine.Users {
		copies := 1
		if spec.Repeat != nil {
			copies, _ = strconv.Atoi(values.Text(fmt.Sprint(spec.Repeat)))
		}

		for copyNumber := 1; copyNumber <= copies; copyNumber++ {
			// {{i}} is the loop counter, not a seed value, so it is replaced before the other placeholders.
			name := values.Text(strings.ReplaceAll(spec.Name, "{{i}}", strconv.Itoa(copyNumber)))

			groups := make([]string, 0, len(spec.Groups))
			for _, group := range spec.Groups {
				groups = append(groups, values.Text(group))
			}

			home := spec.Home == nil || *spec.Home
			machine.addUser(name, values.Text(spec.Shell), groups, home)
		}
	}

	for path, file := range challenge.Machine.Files {
		resolved := values.Text(path)
		if file.Dir {
			machine.Dirs[resolved] = true
		} else {
			machine.Files[resolved] = values.Text(file.Content)
		}
	}

	return machine
}

func (machine *Machine) addGroup(name string) {
	if _, exists := machine.Groups[name]; !exists {
		machine.Groups[name] = machine.nextGID
		machine.nextGID++
	}
}

// addUser creates an account with its own primary group and optional home folder.
func (machine *Machine) addUser(name string, shell string, groups []string, home bool) *User {
	user := &User{Name: name, UID: machine.nextUID, Shell: shell, Groups: groups, Home: home}
	machine.nextUID++
	machine.Users = append(machine.Users, user)
	machine.addGroup(name)

	for _, group := range groups {
		machine.addGroup(group)
	}

	if home {
		machine.Dirs["/home/"+name] = true
	}

	return user
}

// FindUser returns the account or nil.
func (machine *Machine) FindUser(name string) *User {
	for _, user := range machine.Users {
		if user.Name == name {
			return user
		}
	}

	return nil
}

// DeleteUser removes the account, and its primary group; withHome also removes its home folder.
func (machine *Machine) DeleteUser(name string, withHome bool) {
	kept := machine.Users[:0]
	for _, user := range machine.Users {
		if user.Name != name {
			kept = append(kept, user)
		}
	}
	machine.Users = kept
	delete(machine.Groups, name)

	if withHome {
		prefix := "/home/" + name
		for path := range machine.Files {
			if path == prefix || strings.HasPrefix(path, prefix+"/") {
				delete(machine.Files, path)
			}
		}
		for path := range machine.Dirs {
			if path == prefix || strings.HasPrefix(path, prefix+"/") {
				delete(machine.Dirs, path)
			}
		}
	}
}

// HasGroup reports whether the user is in the group, as a primary or supplementary member.
func (user *User) HasGroup(group string) bool {
	if user.Name == group {
		return true
	}

	for _, member := range user.Groups {
		if member == group {
			return true
		}
	}

	return false
}

// GroupMembers lists accounts with the group as a supplementary group.
func (machine *Machine) GroupMembers(group string) []string {
	members := []string{}
	for _, user := range machine.Users {
		for _, member := range user.Groups {
			if member == group {
				members = append(members, user.Name)
			}
		}
	}

	return members
}

// UsersWithShell counts accounts that use the shell.
func (machine *Machine) UsersWithShell(shell string) int {
	count := 0
	for _, user := range machine.Users {
		if user.Shell == shell {
			count++
		}
	}

	return count
}

// PasswdText renders /etc/passwd.
func (machine *Machine) PasswdText() string {
	lines := make([]string, 0, len(machine.Users))
	for _, user := range machine.Users {
		home := "/nonexistent"
		if user.Name == "root" {
			home = "/root"
		} else if user.Home {
			home = "/home/" + user.Name
		}

		lines = append(lines, fmt.Sprintf("%s:x:%d:%d::%s:%s", user.Name, user.UID, machine.Groups[user.Name], home, user.Shell))
	}

	return strings.Join(lines, "\n") + "\n"
}

// GroupText renders /etc/group.
func (machine *Machine) GroupText() string {
	names := make([]string, 0, len(machine.Groups))
	for name := range machine.Groups {
		names = append(names, name)
	}
	sort.Slice(names, func(left int, right int) bool { return machine.Groups[names[left]] < machine.Groups[names[right]] })

	lines := make([]string, 0, len(names))
	for _, name := range names {
		lines = append(lines, fmt.Sprintf("%s:x:%d:%s", name, machine.Groups[name], strings.Join(machine.GroupMembers(name), ",")))
	}

	return strings.Join(lines, "\n") + "\n"
}

// ReadFile returns a file's content. Some files are generated from live state.
func (machine *Machine) ReadFile(path string) (string, bool) {
	switch path {
	case "/etc/passwd":
		return machine.PasswdText(), true
	case "/etc/group":
		return machine.GroupText(), true
	case "/etc/hostname":
		return machine.Hostname + "\n", true
	case "/etc/os-release":
		return "PRETTY_NAME=\"Ubuntu 22.04.3 LTS\"\nNAME=\"Ubuntu\"\nVERSION_ID=\"22.04\"\nVERSION=\"22.04.3 LTS (Jammy Jellyfish)\"\nID=ubuntu\n", true
	}

	content, found := machine.Files[path]

	return content, found
}

// Children lists names directly inside a folder.
func (machine *Machine) Children(directory string) []string {
	prefix := strings.TrimSuffix(directory, "/") + "/"
	seen := map[string]bool{}

	add := func(path string) {
		if strings.HasPrefix(path, prefix) && path != prefix {
			name := strings.SplitN(strings.TrimPrefix(path, prefix), "/", 2)[0]
			if name != "" {
				seen[name] = true
			}
		}
	}
	for path := range machine.Files {
		add(path)
	}
	for path := range machine.Dirs {
		add(path)
	}

	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)

	return names
}
