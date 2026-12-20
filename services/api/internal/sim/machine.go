package sim

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
)

// User is one account.
type User struct {
	Name   string
	UID    int
	Shell  string
	Groups []string // supplementary groups
	Home   bool
	Locked bool // password locked with usermod -L or passwd -l
}

// Machine is the whole virtual computer. Every change goes through commands, so replay from seed plus log is exact.
type Machine struct {
	Hostname    string
	IP          string
	Now         time.Time
	Users       []*User
	Groups      map[string]int
	FS          *FS
	Procs       []*Proc
	Services    map[string]*Service
	Journal     map[string][]string
	Firewall    Firewall
	LocalDNS    map[string]string
	LocalDNSAt  string
	PublicKeys  map[string]string // user to public key text
	KeyOwners   map[string]string // private key path to user
	Baseline    map[string]string // path to content hash at start, for file_unchanged
	CronWrote   map[string]time.Time
	Nginx       *NginxState
	Docker      *DockerState
	K8s         *K8sState
	Repo        *RepoState
	World       map[string]*RemoteHost
	ChallengeID string
	Values      Values
	Seed        int64
	nextUID     int
	nextGID     int
	nextPID     int
}

func newMachine() *Machine {
	return &Machine{
		Groups:     map[string]int{"root": 0, "adm": 4, "sudo": 27, "www-data": 33, "learner": 1000},
		FS:         newFS(),
		Services:   map[string]*Service{},
		Journal:    map[string][]string{},
		LocalDNS:   map[string]string{},
		PublicKeys: map[string]string{},
		KeyOwners:  map[string]string{},
		Baseline:   map[string]string{},
		CronWrote:  map[string]time.Time{},
		nextUID:    1001,
		nextGID:    1001,
		nextPID:    400,
	}
}

func (machine *Machine) addGroup(name string) {
	if _, exists := machine.Groups[name]; !exists {
		machine.Groups[name] = machine.nextGID
		machine.nextGID++
	}
}

// addUser creates an account with its own primary group and, optionally, a home folder.
func (machine *Machine) addUser(name string, shell string, groups []string, home bool) *User {
	user := &User{Name: name, UID: machine.nextUID, Shell: shell, Groups: groups, Home: home}
	machine.nextUID++
	machine.Users = append(machine.Users, user)
	machine.addGroup(name)
	for _, group := range groups {
		machine.addGroup(group)
	}
	if home {
		machine.FS.MkdirAll("/home/"+name, name, name, 0o755, machine.Now)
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

// DeleteUser removes the account and its primary group; withHome also removes the home folder.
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
		for _, name := range machine.FS.Under("/home/" + name) {
			machine.FS.Remove(name)
		}
	}
}

// HasGroup reports membership as primary or supplementary group.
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

// ReadFile returns a file's content. Account files are generated from live state.
func (machine *Machine) ReadFile(name string) (string, bool) {
	switch name {
	case "/etc/passwd":
		return machine.PasswdText(), true
	case "/etc/group":
		return machine.GroupText(), true
	case "/etc/hostname":
		return machine.Hostname + "\n", true
	}
	node := machine.FS.Get(name)
	if node == nil || node.Dir {
		return "", false
	}

	return node.Content, true
}

// WriteFile writes content as the given owner, keeping existing metadata when the file exists.
func (machine *Machine) WriteFile(name string, content string, owner string) error {
	node := machine.FS.Get(name)
	if node == nil {
		machine.FS.MkdirAll(pathDir(name), "root", "root", 0o755, machine.Now)
		node = &Node{Owner: owner, Group: owner, Mode: 0o644}
		if owner == "root" {
			node.Group = "root"
		}
	}
	updated := *node
	updated.Content = content
	updated.ExtraKB = 0
	updated.MTime = machine.Now

	return machine.FS.Put(name, &updated)
}

func pathDir(name string) string {
	index := strings.LastIndex(name, "/")
	if index <= 0 {
		return "/"
	}

	return name[:index]
}

// access reports whether a user may read (4), write (2) or execute (1) a path, checking every folder on the way.
func (machine *Machine) access(userName string, name string, want int) bool {
	if userName == "root" {
		return true
	}
	user := machine.FindUser(userName)
	if user == nil {
		return false
	}

	// Every parent folder must be searchable.
	for parent := pathDir(name); parent != "/" && parent != ""; parent = pathDir(parent) {
		if node := machine.FS.Get(parent); node != nil && !machine.bits(user, node, 1) {
			return false
		}
	}
	node := machine.FS.Get(name)
	if node == nil {
		return false
	}

	return machine.bits(user, node, want)
}

func (machine *Machine) bits(user *User, node *Node, want int) bool {
	shift := 0
	switch {
	case node.Owner == user.Name:
		shift = 6
	case user.HasGroup(node.Group):
		shift = 3
	}

	return (node.Mode>>shift)&want == want
}

// canCreateIn reports whether a user may create files inside a folder.
func (machine *Machine) canCreateIn(userName string, dir string) bool {
	node := machine.FS.Get(dir)
	return node != nil && node.Dir && machine.access(userName, dir, 3)
}

// hash returns a short content hash for tamper checks.
func hash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:8])
}

// MountOf returns the mount holding a path, or nil for the root filesystem.
func (machine *Machine) MountOf(name string) *Mount { return machine.FS.mountFor(name) }

// heldKB is the space still held by processes through files that were deleted.
func (machine *Machine) heldKB(mount *Mount) int {
	total := 0
	for _, proc := range machine.Procs {
		if proc.HoldsDeleted != nil && machine.FS.mountFor(proc.HoldsDeleted.Path) == mount {
			total += proc.HoldsDeleted.SizeKB
		}
	}

	return total
}

// DiskUsage returns used and capacity in KB, and used and capacity inodes for a path's filesystem.
func (machine *Machine) DiskUsage(name string) (usedKB int, capKB int, usedInodes int, capInodes int, mountPath string) {
	mount := machine.FS.mountFor(name)
	if mount == nil {
		kb, inodes := 0, 0
		for node, value := range machine.FS.nodes {
			if machine.FS.mountFor(node) == nil {
				kb += value.SizeKB()
				inodes++
			}
		}

		return 9_000_000 + kb, 40_000_000, 200_000 + inodes, 2_500_000, "/"
	}
	kb, inodes := machine.FS.usage(mount)
	capInodes = mount.InodeCap
	if capInodes == 0 {
		capInodes = 3_000_000
	}

	return kb + machine.heldKB(mount), mount.CapKB, inodes, capInodes, mount.Path
}
