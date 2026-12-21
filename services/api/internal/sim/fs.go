package sim

import (
	"errors"
	"path"
	"sort"
	"strings"
	"time"
)

// ErrNoSpace is returned when a write would exceed a mount's space or inode limit.
var ErrNoSpace = errors.New("No space left on device")

// Node is one file, folder or symlink in the virtual filesystem.
type Node struct {
	Dir     bool
	Content string
	ExtraKB int // filler size, so a log can be 30 MB without storing 30 MB
	Owner   string
	Group   string
	Mode    int
	Link    string
	Archive []ArchiveMember
	MTime   time.Time
}

// ArchiveMember is one entry of a tar.gz file.
type ArchiveMember struct {
	Name    string
	Content string
}

// Mount is a small separate filesystem with its own space and inode limits (0 inodes means unlimited).
type Mount struct {
	Path     string
	CapKB    int
	InodeCap int
}

// FS is the virtual filesystem.
type FS struct {
	nodes  map[string]*Node
	mounts []*Mount
}

func newFS() *FS {
	return &FS{nodes: map[string]*Node{}}
}

// Clean makes a path absolute and tidy. Relative paths start from cwd.
func Clean(cwd string, name string) string {
	if name == "" {
		return cwd
	}
	if strings.HasPrefix(name, "~") {
		name = "/home/learner" + strings.TrimPrefix(name, "~")
	}
	if !strings.HasPrefix(name, "/") {
		name = cwd + "/" + name
	}

	return path.Clean(name)
}

// Get returns the node at a path, following symlinks.
func (fs *FS) Get(name string) *Node {
	for hops := 0; hops < 5; hops++ {
		node := fs.nodes[name]
		if node == nil || node.Link == "" {
			return node
		}
		name = Clean(path.Dir(name), node.Link)
	}

	return nil
}

// Lstat returns the node without following a final symlink.
func (fs *FS) Lstat(name string) *Node { return fs.nodes[name] }

// Exists reports whether anything is at the path.
func (fs *FS) Exists(name string) bool { return fs.Get(name) != nil }

// SizeKB is the node's size in kilobytes, rounded up.
func (node *Node) SizeKB() int {
	if node.Dir {
		return 0
	}

	return node.ExtraKB + (len(node.Content)+1023)/1024
}

// mountFor returns the mount that holds a path, or nil for the root filesystem.
func (fs *FS) mountFor(name string) *Mount {
	var best *Mount
	for _, mount := range fs.mounts {
		if name == mount.Path || strings.HasPrefix(name, mount.Path+"/") {
			if best == nil || len(mount.Path) > len(best.Path) {
				best = mount
			}
		}
	}

	return best
}

// usage counts space and inodes below a mount, ignoring nested mounts.
func (fs *FS) usage(mount *Mount) (int, int) {
	kb, inodes := 0, 0
	for name, node := range fs.nodes {
		if name == mount.Path || !strings.HasPrefix(name, mount.Path+"/") || fs.mountFor(name) != mount {
			continue
		}
		kb += node.SizeKB()
		inodes++
	}

	return kb, inodes
}

// Limits on what one machine may really hold in memory, whatever the pretend disk sizes say. A command such as
// "cat f f f f > g" run over and over could otherwise double a file until the whole api runs out of memory.
const (
	maxMachineBytes = 16 << 20
	maxMachineNodes = 20000
)

// realBytes is the memory a node's content takes (the pretend ExtraKB filler takes none).
func (node *Node) realBytes() int {
	total := len(node.Content)
	for _, member := range node.Archive {
		total += len(member.Content)
	}

	return total
}

// Put stores a node, enforcing space and inode limits for new data. mtime is set to now by the caller.
func (fs *FS) Put(name string, node *Node) error {
	old := fs.nodes[name]
	if grow := node.realBytes(); grow > 0 && (old == nil || grow > old.realBytes()) {
		total := 0
		for _, existing := range fs.nodes {
			total += existing.realBytes()
		}
		if old != nil {
			total -= old.realBytes()
		}
		if total+grow > maxMachineBytes || (old == nil && len(fs.nodes) >= maxMachineNodes) {
			return ErrNoSpace
		}
	}
	if mount := fs.mountFor(name); mount != nil {
		usedKB, usedInodes := fs.usage(mount)
		deltaKB, deltaInodes := node.SizeKB(), 1
		if old != nil {
			deltaKB -= old.SizeKB()
			deltaInodes = 0
		}
		if deltaKB > 0 && usedKB+deltaKB > mount.CapKB {
			return ErrNoSpace
		}
		if mount.InodeCap > 0 && usedInodes+deltaInodes > mount.InodeCap {
			return ErrNoSpace
		}
	}
	fs.nodes[name] = node

	return nil
}

// MkdirAll creates a folder and any missing parents as root:root 755.
func (fs *FS) MkdirAll(name string, owner string, group string, mode int, now time.Time) {
	for current := name; current != "/" && current != "."; current = path.Dir(current) {
		if fs.nodes[current] == nil {
			fs.nodes[current] = &Node{Dir: true, Owner: owner, Group: group, Mode: mode, MTime: now}
		}
	}
	if fs.nodes["/"] == nil {
		fs.nodes["/"] = &Node{Dir: true, Owner: "root", Group: "root", Mode: 0o755, MTime: now}
	}
}

// Remove deletes one node.
func (fs *FS) Remove(name string) { delete(fs.nodes, name) }

// Children lists the names directly inside a folder.
func (fs *FS) Children(dir string) []string {
	prefix := strings.TrimSuffix(dir, "/") + "/"
	names := []string{}
	for name := range fs.nodes {
		if strings.HasPrefix(name, prefix) && name != dir && !strings.Contains(strings.TrimPrefix(name, prefix), "/") {
			names = append(names, strings.TrimPrefix(name, prefix))
		}
	}
	sort.Strings(names)

	return names
}

// Under lists every path at or below a folder, sorted.
func (fs *FS) Under(dir string) []string {
	prefix := strings.TrimSuffix(dir, "/") + "/"
	names := []string{}
	for name := range fs.nodes {
		if name == dir || strings.HasPrefix(name, prefix) {
			names = append(names, name)
		}
	}
	sort.Strings(names)

	return names
}

// Glob returns files in a folder whose names match a simple pattern such as *.conf or *.
func (fs *FS) Glob(dir string, pattern string) []string {
	matches := []string{}
	for _, name := range fs.Children(dir) {
		if ok, _ := path.Match(pattern, name); ok && !fs.nodes[dir+"/"+name].Dir {
			matches = append(matches, dir+"/"+name)
		}
	}

	return matches
}
