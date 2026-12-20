package sim

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

func registerGit() {
	builtins["git"] = cmdGit
	builtins["gh"] = cmdGh
	builtins["npm"] = cmdNpm
	builtins["node"] = cmdNode
	for _, name := range []string{"git", "gh", "npm", "node"} {
		delete(notInstalled, name)
	}
}

const notARepo = "fatal: not a git repository (or any of the parent directories): .git\n"

func (c *cmd) repo() *RepoState {
	repo := c.machine().Repo
	if repo == nil || c.shell.cwd != repo.Root && !strings.HasPrefix(c.shell.cwd, repo.Root+"/") {
		return nil
	}

	return repo
}

// relative turns a path given in the shell into a path inside the repository.
func (c *cmd) relative(repo *RepoState, name string) string {
	full := c.abs(name)
	if full == repo.Root {
		return ""
	}

	return strings.TrimPrefix(full, repo.Root+"/")
}

func cmdGit(c *cmd) result {
	if len(c.args) == 0 || c.args[0] == "--help" || c.args[0] == "help" {
		return result{out: "usage: git [--version] [--help] <command> [<args>]\n\nThese are common Git commands used in various situations:\n\nwork on the current change\n   add        Add file contents to the index\n   restore    Restore working tree files\n\nexamine the history and state\n   log        Show commit logs\n   status     Show the working tree status\n\ngrow, mark and tweak your common history\n   branch     List, create, or delete branches\n   commit     Record changes to the repository\n   merge      Join two or more development histories together\n   switch     Switch branches\n\ncollaborate\n   pull       Fetch from and integrate with another repository or a local branch\n   push       Update remote refs along with associated objects\n"}
	}
	if c.args[0] == "--version" || c.args[0] == "version" {
		return result{out: "git version 2.43.0\n"}
	}
	repo := c.repo()
	if c.args[0] == "config" && repo == nil {
		return result{}
	}
	if repo == nil {
		return result{out: notARepo, status: 128}
	}
	sub, args := c.args[0], c.args[1:]
	switch sub {
	case "status":
		return repo.status(args)
	case "add":
		return repo.add(c, args)
	case "commit":
		return repo.commitCommand(args)
	case "log":
		return repo.logCommand(args)
	case "branch":
		return repo.branchCommand(args)
	case "switch", "checkout":
		return repo.switchCommand(c, sub, args)
	case "push":
		return repo.push(args)
	case "remote":
		return result{out: fmt.Sprintf("origin\t%s (fetch)\norigin\t%s (push)\n", repo.url(), repo.url())}
	case "diff":
		return repo.diff(args)
	case "mv":
		return repo.move(c, args)
	case "rm":
		return repo.remove(c, args)
	case "merge":
		return repo.merge(args)
	case "pull":
		return result{out: "Already up to date.\n"}
	case "fetch":
		return result{}
	case "restore":
		return repo.restore(c, args)
	case "config":
		return repo.config(args)
	}

	// A mistyped word gets the same hint real git gives.
	hint := ""
	if close := closestWords(sub, []string{"status", "add", "commit", "branch", "switch", "checkout", "push", "pull", "merge", "mv", "log", "diff", "restore", "remote", "config", "init", "clone", "fetch", "rm", "stash", "tag", "reset"}); len(close) == 1 {
		hint = "\nThe most similar command is\n\t" + close[0] + "\n"
	} else if len(close) > 1 {
		hint = "\nThe most similar commands are\n\t" + strings.Join(close, "\n\t") + "\n"
	}

	return result{out: fmt.Sprintf("git: '%s' is not a git command. See 'git --help'.\n%s", sub, hint), status: 1}
}

func (repo *RepoState) config(args []string) result {
	if len(args) == 0 {
		return result{out: "usage: git config [<options>]\n", status: 129}
	}
	values := []string{}
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			values = append(values, arg)
		}
	}
	name, _, _ := strings.Cut(repo.Author, " <")
	email := strings.TrimSuffix(strings.TrimPrefix(repo.Author[strings.Index(repo.Author, "<"):], "<"), ">")
	switch {
	case len(values) == 1 && values[0] == "user.name":
		return result{out: name + "\n"}
	case len(values) == 1 && values[0] == "user.email":
		return result{out: email + "\n"}
	case len(values) == 2 && values[0] == "user.name":
		repo.Author = values[1] + " <" + email + ">"
	case len(values) == 2 && values[0] == "user.email":
		repo.Author = name + " <" + values[1] + ">"
	case contains(args, "--list") || contains(args, "-l"):
		return result{out: "user.name=" + name + "\nuser.email=" + email + "\nremote.origin.url=" + repo.url() + "\n"}
	}

	return result{}
}

// lineDifference counts the lines only in the new text and the lines only in the old text.
func lineDifference(old string, updated string) (int, int) {
	remaining := map[string]int{}
	for _, line := range strings.Split(old, "\n") {
		remaining[line]++
	}
	added := 0
	for _, line := range strings.Split(updated, "\n") {
		if remaining[line] > 0 {
			remaining[line]--
		} else if line != "" {
			added++
		}
	}
	removed := 0
	for line, count := range remaining {
		if line != "" {
			removed += count
		}
	}

	return added, removed
}

func lineCount(text string) int {
	if text == "" {
		return 0
	}

	return strings.Count(strings.TrimSuffix(text, "\n"), "\n") + 1
}

func (repo *RepoState) status(args []string) result {
	short := contains(args, "-s") || contains(args, "--short")
	head := repo.headFiles()
	work := repo.worktree()
	staged, unstaged, untracked := [][2]string{}, [][2]string{}, []string{}
	names := map[string]bool{}
	for name := range repo.Index {
		names[name] = true
	}
	for name := range head {
		names[name] = true
	}
	for name := range work {
		names[name] = true
	}
	sorted := make([]string, 0, len(names))
	for name := range names {
		sorted = append(sorted, name)
	}
	sort.Strings(sorted)
	for _, name := range sorted {
		inIndex, inHead := false, false
		indexed, wasHead := "", ""
		if value, found := repo.Index[name]; found {
			inIndex, indexed = true, value
		}
		if value, found := head[name]; found {
			inHead, wasHead = true, value
		}
		workValue, inWork := work[name]
		switch {
		case inIndex && !inHead:
			staged = append(staged, [2]string{"new file", name})
		case inIndex && inHead && indexed != wasHead:
			staged = append(staged, [2]string{"modified", name})
		case !inIndex && inHead:
			staged = append(staged, [2]string{"deleted", name})
		}
		switch {
		case inIndex && !inWork:
			unstaged = append(unstaged, [2]string{"deleted", name})
		case inIndex && inWork && workValue != indexed:
			unstaged = append(unstaged, [2]string{"modified", name})
		case !inIndex && inWork:
			untracked = append(untracked, name)
		}
	}
	out := strings.Builder{}
	if short {
		for _, item := range staged {
			out.WriteString(map[string]string{"new file": "A ", "modified": "M ", "deleted": "D "}[item[0]] + " " + item[1] + "\n")
		}
		for _, item := range unstaged {
			out.WriteString(map[string]string{"modified": " M", "deleted": " D"}[item[0]] + " " + item[1] + "\n")
		}
		for _, name := range untracked {
			out.WriteString("?? " + name + "\n")
		}

		return result{out: out.String()}
	}
	out.WriteString("On branch " + repo.Branch + "\n")
	if repo.Tracking[repo.Branch] {
		remote, local := repo.Remote[repo.Branch], repo.Branches[repo.Branch]
		switch {
		case remote == local:
			out.WriteString(fmt.Sprintf("Your branch is up to date with 'origin/%s'.\n", repo.Branch))
		case repo.isAncestor(remote, local):
			ahead := 0
			for id := local; id != remote && id != ""; id = repo.Commits[id].Parent {
				ahead++
			}
			out.WriteString(fmt.Sprintf("Your branch is ahead of 'origin/%s' by %d commit%s.\n  (use \"git push\" to publish your local commits)\n", repo.Branch, ahead, map[bool]string{true: "", false: "s"}[ahead == 1]))
		}
	}
	out.WriteString("\n")
	if len(staged) > 0 {
		out.WriteString("Changes to be committed:\n  (use \"git restore --staged <file>...\" to unstage)\n")
		for _, item := range staged {
			out.WriteString(fmt.Sprintf("\t%-12s%s\n", item[0]+":", item[1]))
		}
		out.WriteString("\n")
	}
	if len(unstaged) > 0 {
		out.WriteString("Changes not staged for commit:\n  (use \"git add <file>...\" to update what will be committed)\n  (use \"git restore <file>...\" to discard changes in working directory)\n")
		for _, item := range unstaged {
			out.WriteString(fmt.Sprintf("\t%-12s%s\n", item[0]+":", item[1]))
		}
		out.WriteString("\n")
	}
	if len(untracked) > 0 {
		out.WriteString("Untracked files:\n  (use \"git add <file>...\" to include in what will be committed)\n")
		for _, name := range untracked {
			out.WriteString("\t" + name + "\n")
		}
		out.WriteString("\n")
	}
	switch {
	case len(staged) == 0 && len(unstaged) == 0 && len(untracked) == 0:
		out.WriteString("nothing to commit, working tree clean\n")
	case len(staged) == 0 && len(unstaged) == 0:
		out.WriteString("nothing added to commit but untracked files present (use \"git add\" to track)\n")
	case len(staged) == 0:
		out.WriteString("no changes added to commit (use \"git add\" and/or \"git commit -a\")\n")
	}

	return result{out: out.String()}
}

func (repo *RepoState) add(c *cmd, args []string) result {
	work := repo.worktree()
	paths := []string{}
	all := false
	for _, arg := range args {
		switch arg {
		case "-A", "--all", "-u", "--update", ".":
			all = true
		default:
			if !strings.HasPrefix(arg, "-") {
				paths = append(paths, arg)
			}
		}
	}
	if len(paths) == 0 && !all {
		return result{out: "Nothing specified, nothing added.\nhint: Maybe you wanted to say 'git add .'?\n"}
	}
	stage := func(prefix string) bool {
		matched := false
		for name, content := range work {
			if prefix == "" || name == prefix || strings.HasPrefix(name, prefix+"/") {
				repo.Index[name] = content
				matched = true
			}
		}
		for name := range repo.Index {
			if _, present := work[name]; !present && (prefix == "" || name == prefix || strings.HasPrefix(name, prefix+"/")) {
				delete(repo.Index, name)
				matched = true
			}
		}

		return matched
	}
	if all {
		for _, arg := range args {
			if arg == "." {
				stage(c.relative(repo, "."))
			}
		}
		if contains(args, "-A") || contains(args, "--all") || contains(args, "-u") {
			stage("")
		}
	}
	for _, name := range paths {
		if name == "." {
			continue
		}
		if !stage(c.relative(repo, name)) {
			return result{out: fmt.Sprintf("fatal: pathspec '%s' did not match any files\n", name), status: 128}
		}
	}

	return result{}
}

func (repo *RepoState) commitCommand(args []string) result {
	messages := []string{}
	autoStage := false
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "-m" || arg == "--message":
			if index+1 < len(args) {
				index++
				messages = append(messages, args[index])
			}
		case strings.HasPrefix(arg, "-m") && len(arg) > 2 && !strings.HasPrefix(arg, "--"):
			messages = append(messages, arg[2:])
		case arg == "-a" || arg == "--all":
			autoStage = true
		case arg == "-am" || arg == "-ma":
			autoStage = true
			if index+1 < len(args) {
				index++
				messages = append(messages, args[index])
			}
		}
	}
	if autoStage {
		work := repo.worktree()
		for name := range repo.Index {
			if content, present := work[name]; present {
				repo.Index[name] = content
			} else {
				delete(repo.Index, name)
			}
		}
	}
	head := repo.headFiles()
	changes := 0
	insertions, deletions := 0, 0
	for name, content := range repo.Index {
		if old, found := head[name]; !found || old != content {
			changes++
			added, removed := lineDifference(old, content)
			insertions += added
			deletions += removed
		}
	}
	for name, old := range head {
		if _, found := repo.Index[name]; !found {
			changes++
			deletions += lineCount(old)
		}
	}
	if changes == 0 {
		work := repo.worktree()
		for name := range work {
			if _, tracked := repo.Index[name]; !tracked {
				return result{out: fmt.Sprintf("On branch %s\nnothing added to commit but untracked files present (use \"git add\" to track)\n", repo.Branch), status: 1}
			}
		}
		for name, content := range work {
			if repo.Index[name] != content {
				return result{out: fmt.Sprintf("On branch %s\nChanges not staged for commit:\n  (use \"git add <file>...\" to update what will be committed)\n\nno changes added to commit (use \"git add\" and/or \"git commit -a\")\n", repo.Branch), status: 1}
			}
		}

		return result{out: fmt.Sprintf("On branch %s\nnothing to commit, working tree clean\n", repo.Branch), status: 1}
	}
	if len(messages) == 0 {
		return result{out: "Aborting commit due to empty commit message.\n", status: 1}
	}
	created := repo.commit(strings.Join(messages, "\n\n"), repo.machine.Now)

	return result{out: fmt.Sprintf("[%s %s] %s\n %d file%s changed, %d insertions(+), %d deletions(-)\n", repo.Branch, repo.shortID(created.ID), messages[0], changes, map[bool]string{true: "", false: "s"}[changes == 1], insertions, deletions)}
}

func (repo *RepoState) logCommand(args []string) result {
	oneline := contains(args, "--oneline")
	limit := 0
	for index, arg := range args {
		if arg == "-n" && index+1 < len(args) {
			limit = atoi(args[index+1])
		}
		if strings.HasPrefix(arg, "-") && atoi(strings.TrimPrefix(arg, "-")) > 0 {
			limit = atoi(strings.TrimPrefix(arg, "-"))
		}
	}
	commits := repo.log(repo.Branch)
	if len(commits) == 0 {
		return result{out: fmt.Sprintf("fatal: your current branch '%s' does not have any commits yet\n", repo.Branch), status: 128}
	}
	if limit > 0 && limit < len(commits) {
		commits = commits[:limit]
	}
	out := strings.Builder{}
	for index, commit := range commits {
		decoration := ""
		if index == 0 {
			parts := []string{"HEAD -> " + repo.Branch}
			if repo.Remote[repo.Branch] == commit.ID {
				parts = append(parts, "origin/"+repo.Branch)
			}
			decoration = " (" + strings.Join(parts, ", ") + ")"
		}
		if oneline {
			out.WriteString(fmt.Sprintf("%s%s %s\n", repo.shortID(commit.ID), decoration, strings.SplitN(commit.Message, "\n", 2)[0]))
			continue
		}
		out.WriteString(fmt.Sprintf("commit %s%s\nAuthor: %s\nDate:   %s\n\n    %s\n\n", commit.ID, decoration, commit.Author, commit.Time.Format("Mon Jan 2 15:04:05 2006 -0700"), strings.ReplaceAll(commit.Message, "\n", "\n    ")))
	}

	return result{out: out.String()}
}

func (repo *RepoState) branchCommand(args []string) result {
	if contains(args, "--show-current") {
		return result{out: repo.Branch + "\n"}
	}
	names := []string{}
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			names = append(names, arg)
		}
	}
	if len(names) > 0 {
		name := names[0]
		if _, exists := repo.Branches[name]; exists {
			return result{out: fmt.Sprintf("fatal: a branch named '%s' already exists\n", name), status: 128}
		}
		if repo.Branches[repo.Branch] == "" {
			return result{out: "fatal: not a valid object name: '" + repo.Branch + "'\n", status: 128}
		}
		repo.Branches[name] = repo.Branches[repo.Branch]

		return result{}
	}
	list := []string{}
	for name := range repo.Branches {
		list = append(list, name)
	}
	sort.Strings(list)
	out := strings.Builder{}
	for _, name := range list {
		marker := "  "
		if name == repo.Branch {
			marker = "* "
		}
		out.WriteString(marker + name + "\n")
	}
	if contains(args, "-a") || contains(args, "-r") || contains(args, "--all") {
		remotes := []string{}
		for name := range repo.Remote {
			remotes = append(remotes, name)
		}
		sort.Strings(remotes)
		for _, name := range remotes {
			out.WriteString("  remotes/origin/" + name + "\n")
		}
	}

	return result{out: out.String()}
}

func (repo *RepoState) switchCommand(c *cmd, sub string, args []string) result {
	create := false
	names := []string{}
	for _, arg := range args {
		switch arg {
		case "-b", "-c", "--create":
			create = true
		case "--":
		default:
			if !strings.HasPrefix(arg, "-") {
				names = append(names, arg)
			}
		}
	}
	if len(names) == 0 {
		return result{out: "fatal: missing branch name\n", status: 128}
	}
	name := names[0]
	if sub == "checkout" && !create {
		if _, isBranch := repo.Branches[name]; !isBranch {
			// git checkout FILE restores a file from the index.
			if _, tracked := repo.Index[c.relative(repo, name)]; tracked {
				return repo.restore(c, []string{name})
			}
		}
	}
	if create {
		if _, exists := repo.Branches[name]; exists {
			return result{out: fmt.Sprintf("fatal: a branch named '%s' already exists\n", name), status: 128}
		}
		repo.Branches[name] = repo.Branches[repo.Branch]
		repo.Branch = name

		return result{out: fmt.Sprintf("Switched to a new branch '%s'\n", name)}
	}
	target, exists := repo.Branches[name]
	if !exists {
		if remote, onRemote := repo.Remote[name]; onRemote {
			repo.Branches[name], repo.Tracking[name], target = remote, true, remote
		} else {
			return result{out: fmt.Sprintf("fatal: invalid reference: %s\n", name), status: 128}
		}
	}
	if name == repo.Branch {
		return result{out: fmt.Sprintf("Already on '%s'\n", name)}
	}
	if changed := repo.dirty(); len(changed) > 0 {
		return result{out: "error: Your local changes to the following files would be overwritten by checkout:\n\t" + strings.Join(changed, "\n\t") + "\nPlease commit your changes or stash them before you switch branches.\nAborting\n", status: 1}
	}
	repo.Branch = name
	repo.checkout(repo.Commits[target])

	return result{out: fmt.Sprintf("Switched to branch '%s'\n", name)}
}

func (repo *RepoState) push(args []string) result {
	setUpstream := false
	words := []string{}
	for _, arg := range args {
		switch arg {
		case "-u", "--set-upstream":
			setUpstream = true
		case "--force", "-f", "--force-with-lease":
		default:
			if !strings.HasPrefix(arg, "-") {
				words = append(words, arg)
			}
		}
	}
	branch := repo.Branch
	if len(words) >= 1 && words[0] != "origin" {
		return result{out: fmt.Sprintf("fatal: '%s' does not appear to be a git repository\nfatal: Could not read from remote repository.\n", words[0]), status: 128}
	}
	if len(words) >= 2 {
		branch, _, _ = strings.Cut(words[1], ":")
	}
	if len(words) < 2 && !repo.Tracking[branch] && !setUpstream {
		return result{out: fmt.Sprintf("fatal: The current branch %s has no upstream branch.\nTo push the current branch and set the remote as upstream, use\n\n    git push --set-upstream origin %s\n\nTo have this happen automatically for branches without a tracking\nupstream, see 'push.autoSetupRemote' in 'git help config'.\n", branch, branch), status: 128}
	}
	local, exists := repo.Branches[branch]
	if !exists || local == "" {
		return result{out: fmt.Sprintf("error: src refspec %s does not match any\nerror: failed to push some refs to '%s'\n", branch, repo.url()), status: 1}
	}
	remote, onRemote := repo.Remote[branch]
	if onRemote && remote == local {
		if setUpstream {
			repo.Tracking[branch] = true
		}

		return result{out: "Everything up-to-date\n"}
	}
	if onRemote && !repo.isAncestor(remote, local) {
		return result{out: fmt.Sprintf("To %s\n ! [rejected]        %s -> %s (fetch first)\nerror: failed to push some refs to '%s'\n", repo.url(), branch, branch, repo.url()), status: 1}
	}
	repo.Remote[branch] = local
	if setUpstream {
		repo.Tracking[branch] = true
	}
	out := strings.Builder{}
	out.WriteString("Enumerating objects: 7, done.\nCounting objects: 100% (7/7), done.\nWriting objects: 100% (4/4), 512 bytes | 512.00 KiB/s, done.\nTotal 4 (delta 1), reused 0 (delta 0), pack-reused 0\n")
	out.WriteString("To " + repo.url() + "\n")
	if onRemote {
		out.WriteString(fmt.Sprintf("   %s..%s  %s -> %s\n", repo.shortID(remote), repo.shortID(local), branch, branch))
	} else {
		out.WriteString(fmt.Sprintf(" * [new branch]      %s -> %s\n", branch, branch))
	}
	if setUpstream {
		out.WriteString(fmt.Sprintf("branch '%s' set up to track 'origin/%s'.\n", branch, branch))
	}
	repo.onPush(branch, repo.Commits[local])

	return result{out: out.String()}
}

func (repo *RepoState) diff(args []string) result {
	staged := contains(args, "--staged") || contains(args, "--cached")
	left, right := repo.Index, repo.worktree()
	if staged {
		left, right = repo.headFiles(), repo.Index
	}
	names := []string{}
	seen := map[string]bool{}
	for name := range left {
		seen[name] = true
		names = append(names, name)
	}
	for name := range right {
		if !seen[name] {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	out := strings.Builder{}
	for _, name := range names {
		before, hadBefore := left[name]
		after, hasAfter := right[name]
		if hadBefore == hasAfter && before == after || !hadBefore && !staged {
			continue
		}
		out.WriteString(fmt.Sprintf("diff --git a/%s b/%s\n--- a/%s\n+++ b/%s\n", name, name, name, name))
		beforeLines, afterLines := strings.Split(before, "\n"), strings.Split(after, "\n")
		for _, line := range beforeLines {
			if !contains(afterLines, line) && line != "" {
				out.WriteString("-" + line + "\n")
			}
		}
		for _, line := range afterLines {
			if !contains(beforeLines, line) && line != "" {
				out.WriteString("+" + line + "\n")
			}
		}
	}

	return result{out: out.String()}
}

func (repo *RepoState) move(c *cmd, args []string) result {
	words := []string{}
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			words = append(words, arg)
		}
	}
	if len(words) != 2 {
		return result{out: "usage: git mv [<options>] <source>... <destination>\n", status: 129}
	}
	from, to := c.relative(repo, words[0]), c.relative(repo, words[1])
	// Like mv, a destination that is an existing folder receives the source inside it.
	destinationIsFolder := false
	for name := range repo.Index {
		if strings.HasPrefix(name, to+"/") {
			destinationIsFolder = true
		}
	}
	if !destinationIsFolder {
		for name := range repo.worktree() {
			if strings.HasPrefix(name, to+"/") {
				destinationIsFolder = true
			}
		}
	}
	moved := false
	for name, content := range repo.Index {
		if name == from || strings.HasPrefix(name, from+"/") {
			target := to + strings.TrimPrefix(name, from)
			if destinationIsFolder {
				target = to + "/" + baseName(from) + strings.TrimPrefix(name, from)
			}
			repo.removeFile(name)
			repo.putFile(target, content)
			delete(repo.Index, name)
			repo.Index[target] = content
			moved = true
		}
	}
	if !moved {
		return result{out: fmt.Sprintf("fatal: not under version control, source=%s, destination=%s\n", words[0], words[1]), status: 128}
	}

	return result{}
}

func (repo *RepoState) remove(c *cmd, args []string) result {
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			continue
		}
		name := c.relative(repo, arg)
		removed := false
		for tracked := range repo.Index {
			if tracked == name || strings.HasPrefix(tracked, name+"/") {
				repo.removeFile(tracked)
				delete(repo.Index, tracked)
				removed = true
			}
		}
		if !removed {
			return result{out: fmt.Sprintf("fatal: pathspec '%s' did not match any files\n", arg), status: 128}
		}
	}

	return result{}
}

func (repo *RepoState) merge(args []string) result {
	names := []string{}
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			names = append(names, arg)
		}
	}
	if len(names) == 0 {
		return result{out: "fatal: No commit specified and merge.defaultToUpstream not set.\n", status: 128}
	}
	target, exists := repo.Branches[names[0]]
	if !exists {
		return result{out: fmt.Sprintf("merge: %s - not something we can merge\n", names[0]), status: 1}
	}
	current := repo.Branches[repo.Branch]
	if target == current || repo.isAncestor(target, current) {
		return result{out: "Already up to date.\n"}
	}
	if !repo.isAncestor(current, target) {
		return result{out: "fatal: Not possible to fast-forward, aborting.\n", status: 128}
	}
	if changed := repo.dirty(); len(changed) > 0 {
		return result{out: "error: Your local changes would be overwritten by merge. Commit or stash them first.\n", status: 1}
	}
	repo.Branches[repo.Branch] = target
	repo.checkout(repo.Commits[target])

	return result{out: fmt.Sprintf("Updating %s..%s\nFast-forward\n", repo.shortID(current), repo.shortID(target))}
}

func (repo *RepoState) restore(c *cmd, args []string) result {
	staged := contains(args, "--staged") || contains(args, "-S")
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			continue
		}
		name := c.relative(repo, arg)
		if staged {
			if content, found := repo.headFiles()[name]; found {
				repo.Index[name] = content
			} else {
				delete(repo.Index, name)
			}
			continue
		}
		content, found := repo.Index[name]
		if !found {
			return result{out: fmt.Sprintf("error: pathspec '%s' did not match any file(s) known to git\n", arg), status: 1}
		}
		repo.putFile(name, content)
	}

	return result{}
}

// ---- gh ---------------------------------------------------------------------------------------------------------

func runSymbol(conclusion string) string {
	switch conclusion {
	case "success":
		return "✓"
	case "failure":
		return "X"
	case "skipped":
		return "-"
	}

	return "*"
}

func cmdGh(c *cmd) result {
	repo := c.machine().Repo
	if len(c.args) == 0 || c.args[0] == "--help" {
		return result{out: "Work seamlessly with GitHub from the command line.\n\nUSAGE\n  gh <command> <subcommand> [flags]\n\nCORE COMMANDS\n  run:         View details about workflow runs\n  secret:      Manage GitHub secrets\n  workflow:    View details about GitHub Actions workflows\n"}
	}
	if repo == nil {
		return result{out: "failed to determine base repo: no git remotes found\n", status: 1}
	}
	now := c.machine().Now
	switch c.args[0] {
	case "auth":
		return result{out: "github.com\n  ✓ Logged in to github.com account gcpd-night (keyring)\n  - Active account: true\n  - Git operations protocol: https\n"}
	case "run":
		if len(c.args) < 2 {
			return result{out: ghRunUsage, status: 1}
		}
		switch c.args[1] {
		case "list":
			limit, branch := 20, ""
			for index, arg := range c.args {
				if (arg == "--limit" || arg == "-L") && index+1 < len(c.args) {
					limit = atoi(c.args[index+1])
				}
				if (arg == "--branch" || arg == "-b") && index+1 < len(c.args) {
					branch = c.args[index+1]
				}
			}
			rows := [][]string{}
			for index := len(repo.Runs) - 1; index >= 0 && len(rows) < limit; index-- {
				run := repo.Runs[index]
				if branch != "" && run.Branch != branch {
					continue
				}
				rows = append(rows, []string{runSymbol(run.Conclusion), run.Title, run.Workflow, run.Branch, run.Event, strconv.Itoa(run.ID), "21s", humanAgo(now.Sub(run.Created))})
			}
			if len(rows) == 0 {
				return result{out: "no runs found\n", status: 0}
			}

			return result{out: table(append([][]string{{"STATUS", "TITLE", "WORKFLOW", "BRANCH", "EVENT", "ID", "ELAPSED", "AGE"}}, rows...))}
		case "view":
			return repo.runView(c.args[2:], now)
		}

		return result{out: fmt.Sprintf("unknown command \"%s\" for \"gh run\"\n%s\n%s", c.args[1], didYouMean(c.args[1], []string{"list", "view", "watch", "rerun", "cancel", "delete", "download"}), ghRunUsage), status: 1}
	case "secret":
		return repo.secretCommand(c.args[1:], now)
	case "workflow":
		if len(c.args) > 1 && c.args[1] == "list" {
			names := map[string]bool{}
			for file, content := range repo.headFiles() {
				if workflowFile.MatchString(file) {
					names[firstNonEmpty(workflowName(content), file)] = true
				}
			}
			rows := [][]string{}
			for name := range names {
				rows = append(rows, []string{name, "active"})
			}
			sort.Slice(rows, func(left int, right int) bool { return rows[left][0] < rows[right][0] })

			return result{out: table(rows)}
		}
	}

	return result{out: fmt.Sprintf("unknown command \"%s\" for \"gh\"\n%s\nUsage:  gh <command> <subcommand> [flags]\n\nCore commands:\n  auth, run, secret, workflow\n", c.args[0], didYouMean(c.args[0], []string{"auth", "run", "secret", "workflow", "repo", "pr", "issue"})), status: 1}
}

// ghRunUsage is what gh prints for a word it does not know after gh run.
const ghRunUsage = "Usage:  gh run <command> [flags]\n\nAvailable commands:\n  list:  List recent workflow runs\n  view:  View a summary of a workflow run\n"

func workflowName(content string) string {
	var document map[string]any
	if err := yamlUnmarshal(content, &document); err != nil {
		return ""
	}

	return asString(document["name"])
}

func humanAgo(duration time.Duration) string {
	seconds := int(duration.Seconds())
	switch {
	case seconds < 60:
		return "less than a minute ago"
	case seconds < 120:
		return "about 1 minute ago"
	case seconds < 3600:
		return fmt.Sprintf("about %d minutes ago", seconds/60)
	case seconds < 7200:
		return "about 1 hour ago"
	case seconds < 86400:
		return fmt.Sprintf("about %d hours ago", seconds/3600)
	}

	return fmt.Sprintf("about %d days ago", seconds/86400)
}

func (repo *RepoState) runView(args []string, now time.Time) result {
	var run *GitRun
	logs, failedOnly := false, false
	for _, arg := range args {
		switch arg {
		case "--log":
			logs = true
		case "--log-failed":
			logs, failedOnly = true, true
		default:
			if id := atoi(arg); id > 0 {
				for _, candidate := range repo.Runs {
					if candidate.ID == id {
						run = candidate
					}
				}
				if run == nil {
					return result{out: fmt.Sprintf("HTTP 404: Not Found (https://api.github.com/repos/%s/%s/actions/runs/%d)\n", repo.Org, repo.Name, id), status: 1}
				}
			}
		}
	}
	if run == nil {
		if len(repo.Runs) == 0 {
			return result{out: "no runs found\n", status: 1}
		}
		run = repo.Runs[len(repo.Runs)-1]
	}
	out := strings.Builder{}
	if logs {
		if len(run.Jobs) == 0 {
			return result{out: fmt.Sprintf("log not found: run %d has no jobs\n", run.ID), status: 1}
		}
		for _, job := range run.Jobs {
			for _, step := range job.Steps {
				if failedOnly && step.Conclusion != "failure" {
					continue
				}
				if !failedOnly && step.Conclusion == "skipped" {
					continue
				}
				for _, line := range step.Log {
					out.WriteString(fmt.Sprintf("%s\t%s\t%s %s\n", job.Name, step.Name, run.Created.Format("2006-01-02T15:04:05.0000000Z"), line))
				}
			}
		}

		return result{out: out.String()}
	}
	out.WriteString(fmt.Sprintf("%s %s %s · %d\nTriggered via %s %s\n\n", runSymbol(run.Conclusion), run.Branch, run.Workflow, run.ID, run.Event, humanAgo(now.Sub(run.Created))))
	if len(run.Jobs) > 0 {
		out.WriteString("JOBS\n")
		for _, job := range run.Jobs {
			out.WriteString(fmt.Sprintf("%s %s in 12s (ID %d)\n", runSymbol(job.Conclusion), job.Name, job.ID))
			for _, step := range job.Steps {
				out.WriteString(fmt.Sprintf("  %s %s\n", runSymbol(step.Conclusion), step.Name))
			}
		}
		out.WriteString("\n")
	}
	if run.Invalid != "" || run.Conclusion == "failure" {
		out.WriteString("ANNOTATIONS\n")
		if run.Invalid != "" {
			out.WriteString(fmt.Sprintf("X %s\n%s#L%d\n\n", run.Invalid, run.File, run.InvalidLine))
		}
		for _, job := range run.Jobs {
			if job.Conclusion == "failure" {
				out.WriteString(fmt.Sprintf("X Process completed with exit code 1.\n%s: .github#4\n\n", job.Name))
			}
		}
		out.WriteString(fmt.Sprintf("To see what failed, try: gh run view %d --log-failed\n", run.ID))
	}
	out.WriteString(fmt.Sprintf("View this run on GitHub: https://github.com/%s/%s/actions/runs/%d\n", repo.Org, repo.Name, run.ID))

	return result{out: out.String()}
}

func (repo *RepoState) secretCommand(args []string, now time.Time) result {
	if len(args) == 0 {
		return result{out: "usage: gh secret <command>\n", status: 1}
	}
	switch args[0] {
	case "list":
		names := make([]string, 0, len(repo.Secrets))
		for name := range repo.Secrets {
			names = append(names, name)
		}
		sort.Strings(names)
		rows := [][]string{{"NAME", "UPDATED"}}
		for _, name := range names {
			rows = append(rows, []string{name, "about 2 days ago"})
		}

		return result{out: table(rows)}
	case "set":
		name, value := "", ""
		for index := 1; index < len(args); index++ {
			switch {
			case args[index] == "--body" || args[index] == "-b":
				if index+1 < len(args) {
					index++
					value = args[index]
				}
			case !strings.HasPrefix(args[index], "-") && name == "":
				name = args[index]
			}
		}
		if name == "" {
			return result{out: "must pass name argument\n", status: 1}
		}
		if value == "" {
			return result{out: "X no value specified: pass --body VALUE\n", status: 1}
		}
		repo.Secrets[name] = value

		return result{out: fmt.Sprintf("✓ Set Actions secret %s for %s/%s\n", name, repo.Org, repo.Name)}
	case "delete":
		if len(args) > 1 {
			delete(repo.Secrets, args[1])

			return result{out: fmt.Sprintf("✓ Deleted secret %s from %s/%s\n", args[1], repo.Org, repo.Name)}
		}
	}

	return result{out: "unknown secret command\n", status: 1}
}

// ---- npm and node ---------------------------------------------------------------------------------------------

func cmdNode(c *cmd) result {
	if len(c.args) > 0 && (c.args[0] == "--version" || c.args[0] == "-v") {
		return result{out: "v20.11.1\n"}
	}

	return result{out: "node: this lab terminal can only print its version. Use npm to install and test.\n", status: 1}
}

func cmdNpm(c *cmd) result {
	repo := c.machine().Repo
	if len(c.args) > 0 && (c.args[0] == "--version" || c.args[0] == "-v") {
		return result{out: "10.2.4\n"}
	}
	if repo == nil || c.shell.cwd != repo.Root && !strings.HasPrefix(c.shell.cwd, repo.Root+"/") {
		return result{out: "npm ERR! code ENOENT\nnpm ERR! syscall open\nnpm ERR! path " + c.shell.cwd + "/package.json\nnpm ERR! errno -2\nnpm ERR! enoent Could not read package.json: Error: ENOENT: no such file or directory\n", status: 254}
	}
	files := repo.worktree()
	if _, found := files["package.json"]; !found {
		return result{out: "npm ERR! code ENOENT\nnpm ERR! path " + repo.Root + "/package.json\nnpm ERR! enoent Could not read package.json\n", status: 254}
	}
	if len(c.args) == 0 {
		return result{out: "npm <command>\n\nUsage:\n\nnpm install        install all the dependencies in your project\nnpm test           run this project's tests\nnpm run <foo>      run the script named <foo>\n"}
	}
	switch c.args[0] {
	case "install", "i":
		for _, arg := range c.args[1:] {
			if !strings.HasPrefix(arg, "-") {
				pack := packageJSON(files)
				if pack.Dependencies == nil {
					pack.Dependencies = map[string]string{}
				}
				pack.Dependencies[arg] = "^1.0.0"
				files["package.json"] = renderPackage(pack, files["package.json"])
				repo.putFile("package.json", files["package.json"])
			}
		}
		repo.putFile("package-lock.json", writeLock(files))

		return result{out: "\nadded 142 packages, and audited 143 packages in 2s\n\nfound 0 vulnerabilities\n"}
	case "ci":
		if problem := npmLockProblem(files); problem != "" {
			return result{out: problem + "\n", status: 1}
		}

		return result{out: "\nadded 142 packages, and audited 143 packages in 2s\n"}
	case "test", "t", "run", "run-script":
		script := "test"
		if c.args[0] == "run" || c.args[0] == "run-script" {
			if len(c.args) < 2 {
				return result{out: "Scripts available:\n  " + strings.Join(sortedKeys(packageJSON(files).Scripts), "\n  ") + "\n"}
			}
			script = c.args[1]
		}
		pack := packageJSON(files)
		command, found := pack.Scripts[script]
		if !found {
			return result{out: fmt.Sprintf("npm ERR! Missing script: \"%s\"\n", script), status: 1}
		}
		if problem := npmEngineProblem(files, 20); problem != "" {
			return result{out: problem + "\n", status: 1}
		}

		return result{out: fmt.Sprintf("\n> %s@1.0.0 %s\n> %s\n\nAll checks passed.\n", pack.Name, script, command)}
	}

	return result{out: fmt.Sprintf("Unknown command: \"%s\"\n", c.args[0]), status: 1}
}

func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	return keys
}
