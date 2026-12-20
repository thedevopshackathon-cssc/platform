package sim

import (
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"
)

// The git and CI part of the simulator: one repository in the working folder, a remote called origin, and a workflow engine that
// reads .github/workflows/*.yml from every pushed commit and records what a GitHub Actions run would have done.

// Commit is one commit with the whole tree it contains.
type Commit struct {
	ID      string
	Parent  string
	Message string
	Author  string
	Time    time.Time
	Files   map[string]string
}

// RepoState is the repository.
type RepoState struct {
	Root     string
	Org      string
	Name     string
	Branch   string
	Branches map[string]string // local branches to commit ids
	Remote   map[string]string // origin branches to commit ids
	Tracking map[string]bool   // local branches that have an upstream
	Commits  map[string]*Commit
	Index    map[string]string // what the next commit would contain
	Secrets  map[string]string
	Runs     []*GitRun
	nextRun  int
	counter  int
	machine  *Machine
	Author   string
	// Baseline is the hash of each file at the start, for "left alone" checks.
	Baseline map[string]string
}

func newRepoState(machine *Machine, root string, org string, name string) *RepoState {
	return &RepoState{Root: root, Org: org, Name: name, Branch: "main", Branches: map[string]string{}, Remote: map[string]string{}, Tracking: map[string]bool{}, Commits: map[string]*Commit{}, Index: map[string]string{}, Secrets: map[string]string{}, Baseline: map[string]string{}, machine: machine, nextRun: 4000 + int(machine.Seed%900), Author: "Night Shift <night@gcpd.example>"}
}

func (repo *RepoState) head() *Commit {
	return repo.Commits[repo.Branches[repo.Branch]]
}

func (repo *RepoState) headFiles() map[string]string {
	if head := repo.head(); head != nil {
		return head.Files
	}

	return map[string]string{}
}

// worktree reads the working folder as a map of relative path to content, leaving out .git and ignored files.
func (repo *RepoState) worktree() map[string]string {
	files := map[string]string{}
	patterns := []string{}
	if text, ok := repo.machine.ReadFile(repo.Root + "/.gitignore"); ok {
		for _, line := range strings.Split(text, "\n") {
			if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
				patterns = append(patterns, line)
			}
		}
	}
	for _, name := range repo.machine.FS.Under(repo.Root) {
		node := repo.machine.FS.Get(name)
		if node == nil || node.Dir || node.Link != "" {
			continue
		}
		relative := strings.TrimPrefix(name, repo.Root+"/")
		if strings.HasPrefix(relative, ".git/") || ignored(patterns, relative) {
			continue
		}
		files[relative] = node.Content
	}

	return files
}

func (repo *RepoState) putFile(relative string, content string) {
	full := repo.Root + "/" + relative
	repo.machine.FS.MkdirAll(path.Dir(full), "learner", "learner", 0o755, repo.machine.Now)
	repo.machine.FS.nodes[full] = &Node{Content: content, Owner: "learner", Group: "learner", Mode: 0o644, MTime: repo.machine.Now}
}

func (repo *RepoState) removeFile(relative string) {
	repo.machine.FS.Remove(repo.Root + "/" + relative)
}

func (repo *RepoState) newID(word string) string {
	repo.counter++

	seed := fmt.Sprintf("%s|%d|%d", word, repo.counter, repo.machine.Seed)
	sum := hash(seed) + hash(seed+"a") + hash(seed+"b")

	return sum[:40]
}

// commit records the index as a new commit on the current branch.
func (repo *RepoState) commit(message string, at time.Time) *Commit {
	tree := map[string]string{}
	for name, content := range repo.Index {
		tree[name] = content
	}
	created := &Commit{ID: repo.newID(message), Parent: repo.Branches[repo.Branch], Message: message, Author: repo.Author, Time: at, Files: tree}
	repo.Commits[created.ID] = created
	repo.Branches[repo.Branch] = created.ID

	return created
}

// checkout puts a commit's files in the working folder. Files that were tracked and are not in the target disappear.
func (repo *RepoState) checkout(target *Commit) {
	for name := range repo.headFiles() {
		if _, kept := target.Files[name]; !kept {
			repo.removeFile(name)
		}
	}
	for name, content := range target.Files {
		repo.putFile(name, content)
	}
	repo.Index = map[string]string{}
	for name, content := range target.Files {
		repo.Index[name] = content
	}
}

// dirty lists the tracked changes that a branch switch would overwrite.
func (repo *RepoState) dirty() []string {
	changed := []string{}
	work := repo.worktree()
	for name, content := range repo.Index {
		if work[name] != content {
			changed = append(changed, name)
		}
	}
	for name, content := range repo.headFiles() {
		if repo.Index[name] != content {
			changed = append(changed, name)
		}
	}
	sort.Strings(changed)

	return changed
}

func (repo *RepoState) shortID(id string) string {
	if len(id) < 7 {
		return id
	}

	return id[:7]
}

func (repo *RepoState) url() string {
	return fmt.Sprintf("https://github.com/%s/%s.git", repo.Org, repo.Name)
}

// log lists commits from a branch tip back to the first.
func (repo *RepoState) log(branch string) []*Commit {
	list := []*Commit{}
	for id := repo.Branches[branch]; id != ""; id = repo.Commits[id].Parent {
		list = append(list, repo.Commits[id])
	}

	return list
}

func (repo *RepoState) isAncestor(ancestor string, descendant string) bool {
	for id := descendant; id != ""; id = repo.Commits[id].Parent {
		if id == ancestor {
			return true
		}
	}

	return false
}

func sortedStringKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	return keys
}

func jsonText(value any) string {
	encoded, _ := json.MarshalIndent(value, "", "  ")

	return string(encoded) + "\n"
}
