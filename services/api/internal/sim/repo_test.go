package sim

import (
	"strings"
	"testing"
)

// git, gh and npm behave like the real tools where a beginner looks.
func TestGitAndGhMessages(t *testing.T) {
	sim := newSim(t)
	team := newPlayer(t, sim, "ci", "cicd-the-workflow-that-never-starts", 4)
	live, _ := sim.find(team.session.ID)
	project, branch := live.values["proj"], live.values["branch"]
	need := func(label string, output string, wanted ...string) {
		t.Helper()
		for _, text := range wanted {
			if !strings.Contains(output, text) {
				t.Fatalf("%s: want %q in:\n%s", label, text, output)
			}
		}
	}

	need("outside a repository", team.run("git status"), "not a git repository")
	team.run("cd /home/learner/" + project)
	need("a clean tree", team.run("git status"), "On branch main", "up to date with 'origin/main'", "nothing to commit, working tree clean")
	need("no runs yet", team.run("gh run list"), "no runs found")
	need("nothing to commit", team.run("git commit -m x"), "nothing to commit")

	team.run("echo '<p>news</p>' >> index.html")
	need("a modified file", team.run("git status"), "Changes not staged for commit", "modified:   index.html")
	team.run("echo draft > notes.txt")
	need("an untracked file", team.run("git status"), "Untracked files", "notes.txt")
	need("short status", team.run("git status -s"), " M index.html", "?? notes.txt")

	// A branch switch with unsaved changes is refused, as git does.
	need("dirty switch", team.run("git switch -c "+branch), "Switched to a new branch")
	team.run("git switch main")
	need("a push without an upstream", team.run("git switch "+branch+" && git push"), "has no upstream branch", "git push --set-upstream origin "+branch)
	team.run("git add index.html")
	need("commit", team.run("git commit -m 'Add news'"), "["+branch, "Add news", "1 file changed")
	need("push", team.run("git push -u origin "+branch), "[new branch]", "set up to track")
	need("up to date", team.run("git push"), "Everything up-to-date")
	need("log", team.run("git log --oneline"), "Add news", "origin/"+branch)
	need("a missing secret value", team.run("gh secret set TOKEN"), "no value specified")
	need("secret", team.run("gh secret set TOKEN --body abc"), "Set Actions secret TOKEN")
	need("secret list", team.run("gh secret list"), "TOKEN")
}

// npm install writes a lock file that npm ci accepts, and npm ci refuses one that is out of step.
func TestNpmLockFile(t *testing.T) {
	sim := newSim(t)
	team := newPlayer(t, sim, "ci", "cicd-green-locally-red-in-ci", 3)
	live, _ := sim.find(team.session.ID)
	team.run("cd /home/learner/" + live.values["proj"])
	if output := team.run("npm ci"); !strings.Contains(output, "in sync") || !strings.Contains(output, "Missing: "+live.values["dep_pkg"]) {
		t.Fatalf("npm ci must complain about the missing package, got %q", output)
	}
	if output := team.run("npm test"); !strings.Contains(output, "All checks passed") {
		t.Fatalf("the tests pass on this computer, got %q", output)
	}
	team.run("npm install")
	if output := team.run("npm ci"); strings.Contains(output, "ERR") {
		t.Fatalf("after npm install the lock file is in step, got %q", output)
	}
	if output := team.run("node --version"); !strings.Contains(output, "v20") {
		t.Fatalf("the local node is 20, got %q", output)
	}
}

// A workflow with an indentation mistake is reported with the line a person would fix.
func TestWorkflowErrorsPointAtTheRightLine(t *testing.T) {
	cases := []struct {
		text string
		want int
	}{
		{"name: CI\non: push\njobs:\n  a:\n    runs-on: x\n    steps:\n      - run: echo a\n   b:\n    runs-on: x\n", 8},
		{"name: CI\non:\n  push:\n    branches: [main]\njobs:\n  build:\n    steps:\n      - name: T\n        run: |\n          echo one\n          echo two\n  deploy:\n    needs: build\n   runs-on: x\n", 14},
	}
	for _, check := range cases {
		var document map[string]any
		err := yamlUnmarshal(check.text, &document)
		if err == nil {
			t.Fatalf("this file must be invalid:\n%s", check.text)
		}
		if got := problemLine(check.text, err); got != check.want {
			t.Fatalf("want line %d, got %d for:\n%s", check.want, got, check.text)
		}
	}
}
