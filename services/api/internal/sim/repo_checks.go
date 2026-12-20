package sim

import (
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

func yamlUnmarshal(text string, out any) error { return yaml.Unmarshal([]byte(text), out) }

// renderPackage writes package.json after npm install added a dependency.
func renderPackage(pack npmPackage, original string) string {
	document := map[string]any{"name": pack.Name, "version": "1.0.0"}
	if len(pack.Scripts) > 0 {
		document["scripts"] = pack.Scripts
	}
	if len(pack.Dependencies) > 0 {
		document["dependencies"] = pack.Dependencies
	}
	if len(pack.DevDependencies) > 0 {
		document["devDependencies"] = pack.DevDependencies
	}
	if len(pack.Engines) > 0 {
		document["engines"] = pack.Engines
	}

	return jsonText(document)
}

func (repo *RepoState) latestRun(branch string, file string) *GitRun {
	for index := len(repo.Runs) - 1; index >= 0; index-- {
		run := repo.Runs[index]
		if run.Branch == branch && (file == "" || run.File == file) {
			return run
		}
	}

	return nil
}

func (repo *RepoState) remoteFile(branch string, name string) (string, bool) {
	commit := repo.Commits[repo.Remote[branch]]
	if commit == nil {
		return "", false
	}
	content, found := commit.Files[name]

	return content, found
}

// repoLeaf evaluates the git and CI checks. handled is false for any other check name.
func (live *liveSession) repoLeaf(name string, argument any) (bool, bool) {
	if !strings.HasPrefix(name, "git_") && !strings.HasPrefix(name, "ci_") && !strings.HasPrefix(name, "repo_") {
		return false, false
	}
	repo := live.machine.Repo
	if repo == nil {
		return true, false
	}
	arguments := live.args(argument)
	branch := live.text(arguments["branch"])

	switch name {
	case "git_remote_has_file":
		_, found := repo.remoteFile(branch, live.text(arguments["path"]))

		return true, found
	case "git_remote_lacks_file":
		_, found := repo.remoteFile(branch, live.text(arguments["path"]))

		return true, !found && repo.Remote[branch] != ""
	case "git_branch_pushed":
		return true, repo.Remote[branch] != "" && repo.Remote[branch] == repo.Branches[branch]
	case "ci_remote_file_matches":
		content, found := repo.remoteFile(branch, live.text(arguments["path"]))
		if !found {
			return true, false
		}

		return true, regexp.MustCompile("(?m)" + live.text(arguments["pattern"])).MatchString(content)
	case "ci_remote_file_valid_yaml":
		content, found := repo.remoteFile(branch, live.text(arguments["path"]))
		var document map[string]any

		return true, found && yaml.Unmarshal([]byte(content), &document) == nil
	case "ci_workflow_triggers":
		content, found := repo.remoteFile(branch, live.text(arguments["file"]))
		var document map[string]any
		if !found || yaml.Unmarshal([]byte(content), &document) != nil {
			return true, false
		}

		return true, triggers(document["on"], live.text(arguments["event"]), live.text(arguments["on_branch"]))
	case "ci_latest_run":
		run := repo.latestRun(branch, live.text(arguments["file"]))
		if run == nil {
			return true, false
		}
		if repo.Remote[branch] != run.Commit && arguments["current"] != nil {
			return true, false
		}

		return true, run.Conclusion == live.text(arguments["conclusion"])
	case "ci_latest_run_valid":
		run := repo.latestRun(branch, live.text(arguments["file"]))

		return true, run != nil && run.Invalid == ""
	case "ci_run_for_pushed_commit":
		run := repo.latestRun(branch, live.text(arguments["file"]))

		return true, run != nil && run.Commit == repo.Remote[branch]
	case "ci_job_conclusion":
		run := repo.latestRun(branch, live.text(arguments["file"]))
		if run == nil {
			return true, false
		}
		for _, job := range run.Jobs {
			if job.Name == live.text(arguments["job"]) {
				return true, job.Conclusion == live.text(arguments["conclusion"])
			}
		}

		return true, false
	case "ci_remote_lock_in_sync":
		commit := repo.Commits[repo.Remote[branch]]

		return true, commit != nil && npmLockProblem(commit.Files) == ""
	case "repo_file_unchanged":
		node := live.machine.FS.Get(repo.Root + "/" + live.text(arguments["path"]))

		return true, node != nil && hash(node.Content) == repo.Baseline[live.text(arguments["path"])]
	case "repo_secret_exists":
		_, found := repo.Secrets[live.text(argument)]

		return true, found
	}

	return true, false
}

// repoAnswer computes the answers of git and CI questions from the live repository.
func (live *liveSession) repoAnswer(name string, argument string) (string, bool) {
	if !strings.HasPrefix(name, "git_") && !strings.HasPrefix(name, "ci_") && !strings.HasPrefix(name, "repo_") {
		return "", false
	}
	repo := live.machine.Repo
	if repo == nil {
		return "none", true
	}
	parts := strings.Split(argument, "|")
	for len(parts) < 3 {
		parts = append(parts, "")
	}
	switch name {
	case "ci_run_count":
		return strconv.Itoa(len(repo.Runs)), true
	case "ci_workflow_error_line":
		var document map[string]any
		if err := yaml.Unmarshal([]byte(repo.worktree()[parts[0]]), &document); err != nil {
			return strconv.Itoa(problemLine(repo.worktree()[parts[0]], err)), true
		}

		return "none", true
	case "ci_latest_conclusion":
		if run := repo.latestRun(parts[0], parts[1]); run != nil {
			return run.Conclusion, true
		}

		return "none", true
	case "ci_job_conclusion":
		if run := repo.latestRun(parts[0], ""); run != nil {
			for _, job := range run.Jobs {
				if job.Name == parts[1] {
					return job.Conclusion, true
				}
			}
		}

		return "none", true
	case "ci_failed_job":
		if run := repo.latestRun(parts[0], ""); run != nil {
			for _, job := range run.Jobs {
				if job.Conclusion == "failure" {
					return job.Name, true
				}
			}
		}

		return "none", true
	case "ci_failed_step":
		if run := repo.latestRun(parts[0], ""); run != nil {
			for _, job := range run.Jobs {
				for _, step := range job.Steps {
					if step.Conclusion == "failure" {
						return step.Name, true
					}
				}
			}
		}

		return "none", true
	case "ci_log_match":
		expression, err := regexp.Compile(parts[1])
		if err != nil {
			return "none", true
		}
		if run := repo.latestRun(parts[0], ""); run != nil {
			for _, job := range run.Jobs {
				for _, step := range job.Steps {
					for _, line := range step.Log {
						if match := expression.FindStringSubmatch(line); match != nil {
							return match[len(match)-1], true
						}
					}
				}
			}
		}

		return "none", true
	case "ci_secret_names":
		names := sortedStringKeys(repo.Secrets)

		return strings.Join(names, ","), true
	case "ci_run_title":
		if run := repo.latestRun(parts[0], ""); run != nil {
			return run.Title, true
		}

		return "none", true
	case "git_branch":
		return repo.Branch, true
	}

	return "none", true
}
