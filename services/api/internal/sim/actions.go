package sim

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// GitRun is one workflow run, as gh run list shows it.
type GitRun struct {
	ID          int
	Workflow    string
	File        string
	Event       string
	Branch      string
	Commit      string
	Title       string
	Created     time.Time
	Conclusion  string
	Jobs        []*RunJob
	Invalid     string
	InvalidLine int
}

// RunJob is one job of a run.
type RunJob struct {
	ID         int
	Name       string
	Conclusion string
	Steps      []*RunStep
}

// RunStep is one step of a job.
type RunStep struct {
	Name       string
	Conclusion string
	Log        []string
}

var workflowFile = regexp.MustCompile(`^\.github/workflows/[^/]+\.ya?ml$`)

// knownActions are the actions the lab "can find", with the versions that exist.
var knownActions = map[string][]string{
	"actions/checkout": {"v2", "v3", "v4"}, "actions/setup-node": {"v3", "v4"}, "actions/upload-artifact": {"v3", "v4"},
	"actions/download-artifact": {"v3", "v4"}, "actions/cache": {"v3", "v4"}, "actions/setup-python": {"v4", "v5"},
	"softprops/action-gh-release": {"v1", "v2"}, "docker/build-push-action": {"v5", "v6"}, "docker/login-action": {"v3"},
	"peaceiris/actions-gh-pages": {"v3", "v4"},
}

// actionsThatWrite are actions that need the token to be allowed to write to the repository.
var actionsThatWrite = map[string]string{"softprops/action-gh-release": "contents", "peaceiris/actions-gh-pages": "contents"}

func errorLine(err error) int {
	match := regexp.MustCompile(`line (\d+)`).FindStringSubmatch(err.Error())
	if match == nil {
		return 1
	}

	return atoi(match[1])
}

// problemLine is the line a person would point at. The YAML parser often names the start of the block that went wrong; this looks
// for the first line whose indentation does not fit the lines above it, as GitHub's editor does.
func problemLine(text string, err error) int {
	reported := errorLine(err)
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	stack := []int{}
	previous := ""
	blockIndent := -1
	for index, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(raw) - len(strings.TrimLeft(raw, " "))
		if blockIndent >= 0 {
			if indent > blockIndent {
				continue
			}
			blockIndent = -1
		}
		for len(stack) > 0 && stack[len(stack)-1] > indent {
			stack = stack[:len(stack)-1]
		}
		opensBlock := strings.HasSuffix(previous, ":") || strings.HasSuffix(previous, "|") || strings.HasSuffix(previous, ">") || strings.HasPrefix(previous, "- ") && strings.HasSuffix(previous, ":")
		switch {
		case len(stack) == 0 && indent == 0:
			stack = append(stack, 0)
		case len(stack) > 0 && stack[len(stack)-1] == indent:
		case len(stack) > 0 && stack[len(stack)-1] < indent && opensBlock || len(stack) > 0 && stack[len(stack)-1] < indent && strings.HasPrefix(trimmed, "- "):
			stack = append(stack, indent)
		default:
			if index+1 >= reported {
				return index + 1
			}
		}
		// The keys inside a list item sit two columns after the dash.
		if strings.HasPrefix(trimmed, "- ") && len(trimmed) > 2 {
			stack = append(stack, indent+2)
		}
		if strings.HasSuffix(trimmed, "|") || strings.HasSuffix(trimmed, ">") {
			blockIndent = indent
		}
		previous = trimmed
	}

	return reported
}

// globMatch matches a branch name against a pattern with * and **.
func globMatch(pattern string, name string) bool {
	expression := regexp.QuoteMeta(pattern)
	expression = strings.ReplaceAll(expression, `\*\*`, `.*`)
	expression = strings.ReplaceAll(expression, `\*`, `[^/]*`)
	matched, _ := regexp.MatchString("^"+expression+"$", name)

	return matched
}

func stringList(value any) []string {
	switch typed := value.(type) {
	case string:
		return []string{typed}
	case []any:
		out := []string{}
		for _, item := range typed {
			out = append(out, asString(item))
		}

		return out
	}

	return nil
}

// triggers says whether the "on" section of a workflow starts a run for this event and branch.
func triggers(on any, event string, branch string) bool {
	switch typed := on.(type) {
	case string:
		return typed == event
	case []any:
		return contains(stringList(typed), event)
	case map[string]any:
		config, found := typed[event]
		if !found {
			return false
		}
		settings, ok := config.(map[string]any)
		if !ok || event != "push" && event != "pull_request" {
			return true
		}
		if only := stringList(settings["branches"]); len(only) > 0 {
			matched := false
			for _, pattern := range only {
				matched = matched || globMatch(pattern, branch)
			}
			if !matched {
				return false
			}
		}
		for _, pattern := range stringList(settings["branches-ignore"]) {
			if globMatch(pattern, branch) {
				return false
			}
		}
		if _, tagsOnly := settings["tags"]; tagsOnly && settings["branches"] == nil && settings["branches-ignore"] == nil {
			return false
		}

		return true
	}

	return false
}

// onPush starts the workflows that the pushed commit says should run.
func (repo *RepoState) onPush(branch string, commit *Commit) {
	files := []string{}
	for name := range commit.Files {
		if workflowFile.MatchString(name) {
			files = append(files, name)
		}
	}
	sort.Strings(files)
	for _, file := range files {
		repo.trigger(file, commit, "push", branch)
	}
}

// trigger evaluates one workflow file for one event and records the run, if there is one.
func (repo *RepoState) trigger(file string, commit *Commit, event string, branch string) *GitRun {
	content := commit.Files[file]
	title := strings.SplitN(commit.Message, "\n", 2)[0]
	var document map[string]any
	if err := yaml.Unmarshal([]byte(content), &document); err != nil {
		line := problemLine(content, err)
		repo.nextRun++
		run := &GitRun{ID: repo.nextRun, Workflow: file, File: file, Event: event, Branch: branch, Commit: commit.ID, Title: title, Created: repo.machine.Now, Conclusion: "failure", Invalid: fmt.Sprintf("Invalid workflow file: %s#L%d You have an error in your yaml syntax on line %d", file, line, line), InvalidLine: line}
		repo.Runs = append(repo.Runs, run)

		return run
	}
	if !triggers(document["on"], event, branch) {
		return nil
	}
	name := firstNonEmpty(asString(document["name"]), file)
	repo.nextRun++
	run := &GitRun{ID: repo.nextRun, Workflow: name, File: file, Event: event, Branch: branch, Commit: commit.ID, Title: title, Created: repo.machine.Now}
	var tree yaml.Node
	_ = yaml.Unmarshal([]byte(content), &tree)
	repo.executeJobs(run, document, &tree, commit, event, branch)
	repo.Runs = append(repo.Runs, run)

	return run
}

// jobOrder lists the job ids in the order the file gives them.
func jobOrder(tree *yaml.Node) []string {
	order := []string{}
	if len(tree.Content) == 0 {
		return order
	}
	root := tree.Content[0]
	for index := 0; index+1 < len(root.Content); index += 2 {
		if root.Content[index].Value == "jobs" {
			jobs := root.Content[index+1]
			for position := 0; position+1 < len(jobs.Content); position += 2 {
				order = append(order, jobs.Content[position].Value)
			}
		}
	}

	return order
}

// evalContext holds what expressions can read.
type evalContext struct {
	repo    *RepoState
	branch  string
	event   string
	commit  string
	env     map[string]string
	success bool
}

func (context *evalContext) lookup(name string) string {
	switch {
	case strings.HasPrefix(name, "secrets."):
		return context.repo.Secrets[strings.TrimPrefix(name, "secrets.")]
	case strings.HasPrefix(name, "env."):
		return context.env[strings.TrimPrefix(name, "env.")]
	case name == "github.ref":
		return "refs/heads/" + context.branch
	case name == "github.ref_name":
		return context.branch
	case name == "github.event_name":
		return context.event
	case name == "github.sha":
		return context.commit
	case name == "github.repository":
		return context.repo.Org + "/" + context.repo.Name
	}

	return ""
}

var expressionPattern = regexp.MustCompile(`\$\{\{\s*(.*?)\s*\}\}`)

// expand replaces every ${{ expression }} in a text.
func (context *evalContext) expand(text string) string {
	return expressionPattern.ReplaceAllStringFunc(text, func(match string) string {
		return context.evaluate(expressionPattern.FindStringSubmatch(match)[1])
	})
}

// evaluate computes one expression to text. Conditions use the strings "true" and "false".
func (context *evalContext) evaluate(expression string) string {
	expression = strings.TrimSpace(expression)
	for _, operator := range []string{"||", "&&"} {
		if parts := splitTop(expression, operator); len(parts) > 1 {
			result := operator == "&&"
			for _, part := range parts {
				value := context.evaluate(part) == "true"
				if operator == "||" {
					result = result || value
				} else {
					result = result && value
				}
			}

			return strconv.FormatBool(result)
		}
	}
	for _, operator := range []string{"==", "!="} {
		if parts := splitTop(expression, operator); len(parts) == 2 {
			same := context.evaluate(parts[0]) == context.evaluate(parts[1])

			return strconv.FormatBool(same == (operator == "=="))
		}
	}
	if strings.HasPrefix(expression, "!") {
		return strconv.FormatBool(context.evaluate(expression[1:]) != "true")
	}
	if strings.HasPrefix(expression, "(") && strings.HasSuffix(expression, ")") {
		return context.evaluate(expression[1 : len(expression)-1])
	}
	if strings.HasPrefix(expression, "'") && strings.HasSuffix(expression, "'") && len(expression) >= 2 {
		return expression[1 : len(expression)-1]
	}
	switch expression {
	case "true", "false":
		return expression
	case "success()":
		return strconv.FormatBool(context.success)
	case "failure()":
		return strconv.FormatBool(!context.success)
	case "always()":
		return "true"
	case "cancelled()":
		return "false"
	}
	if match := regexp.MustCompile(`^(startsWith|contains|endsWith)\((.*),(.*)\)$`).FindStringSubmatch(expression); match != nil {
		left, right := context.evaluate(match[2]), context.evaluate(match[3])
		switch match[1] {
		case "startsWith":
			return strconv.FormatBool(strings.HasPrefix(left, right))
		case "endsWith":
			return strconv.FormatBool(strings.HasSuffix(left, right))
		}

		return strconv.FormatBool(strings.Contains(left, right))
	}

	return context.lookup(expression)
}

// splitTop splits at an operator that is not inside quotes or brackets.
func splitTop(text string, operator string) []string {
	parts := []string{}
	depth, quoted, start := 0, false, 0
	for index := 0; index < len(text); index++ {
		switch text[index] {
		case '\'':
			quoted = !quoted
		case '(':
			if !quoted {
				depth++
			}
		case ')':
			if !quoted {
				depth--
			}
		}
		if !quoted && depth == 0 && strings.HasPrefix(text[index:], operator) {
			parts = append(parts, strings.TrimSpace(text[start:index]))
			start = index + len(operator)
			index += len(operator) - 1
		}
	}

	return append(parts, strings.TrimSpace(text[start:]))
}

func (context *evalContext) condition(raw any, defaultValue bool) bool {
	if raw == nil {
		return defaultValue
	}
	text := strings.TrimSpace(asString(raw))
	if match := expressionPattern.FindStringSubmatch(text); match != nil && strings.HasPrefix(text, "${{") && strings.HasSuffix(text, "}}") {
		text = match[1]
	}

	return context.evaluate(text) == "true"
}

// permissions reads a permissions: value into scope to level, starting from the defaults (contents read).
func permissionsOf(raw any, fallback map[string]string) map[string]string {
	switch typed := raw.(type) {
	case string:
		level := "read"
		if typed == "write-all" {
			level = "write"
		}

		return map[string]string{"contents": level, "pages": level, "packages": level, "pull-requests": level}
	case map[string]any:
		out := map[string]string{}
		for scope, level := range typed {
			out[scope] = asString(level)
		}

		return out
	}

	return fallback
}

func (repo *RepoState) executeJobs(run *GitRun, document map[string]any, tree *yaml.Node, commit *Commit, event string, branch string) {
	jobs, _ := document["jobs"].(map[string]any)
	order := jobOrder(tree)
	workflowEnv := stringMap(document["env"])
	workflowPermissions := permissionsOf(document["permissions"], map[string]string{"contents": "read"})
	done := map[string]string{}
	jobNumber := 0
	for pass := 0; pass < len(order)+1; pass++ {
		for _, id := range order {
			if _, finished := done[id]; finished {
				continue
			}
			job, _ := jobs[id].(map[string]any)
			needs := stringList(job["needs"])
			waiting := false
			for _, need := range needs {
				if _, finished := done[need]; !finished {
					waiting = true
				}
			}
			if waiting {
				continue
			}
			jobNumber++
			result := &RunJob{ID: 70000 + run.ID*10 + jobNumber, Name: firstNonEmpty(asString(job["name"]), id)}
			context := &evalContext{repo: repo, branch: branch, event: event, commit: commit.ID, env: copyMap(workflowEnv), success: true}
			for key, value := range stringMap(job["env"]) {
				context.env[key] = context.expand(value)
			}
			needsFailed := false
			for _, need := range needs {
				if done[need] == "failure" || done[need] == "skipped" {
					needsFailed = true
				}
			}
			switch {
			case needsFailed && !context.condition(job["if"], false):
				result.Conclusion = "skipped"
			case !context.condition(job["if"], true):
				result.Conclusion = "skipped"
			default:
				permissions := permissionsOf(job["permissions"], workflowPermissions)
				repo.executeSteps(result, job, context, commit, permissions)
			}
			done[id] = result.Conclusion
			run.Jobs = append(run.Jobs, result)
		}
	}
	run.Conclusion = "success"
	for _, job := range run.Jobs {
		if job.Conclusion == "failure" {
			run.Conclusion = "failure"
		}
	}
}

func (repo *RepoState) executeSteps(result *RunJob, job map[string]any, context *evalContext, commit *Commit, permissions map[string]string) {
	steps, _ := job["steps"].([]any)
	result.Conclusion = "success"
	result.Steps = append(result.Steps, &RunStep{Name: "Set up job", Conclusion: "success"})
	nodeMajor := 20
	for index, item := range steps {
		step, _ := item.(map[string]any)
		name := firstNonEmpty(asString(step["name"]), stepTitle(step, index))
		record := &RunStep{Name: name}
		stepContext := *context
		stepContext.env = copyMap(context.env)
		for key, value := range stringMap(step["env"]) {
			stepContext.env[key] = context.expand(value)
		}
		stepContext.success = result.Conclusion == "success"
		if !stepContext.condition(step["if"], result.Conclusion == "success") {
			record.Conclusion = "skipped"
			result.Steps = append(result.Steps, record)
			continue
		}
		failed := false
		if uses := asString(step["uses"]); uses != "" {
			failed = repo.runAction(record, uses, step, &stepContext, permissions, &nodeMajor)
		} else if command := asString(step["run"]); command != "" {
			failed = repo.runCommands(record, stepContext.expand(command), &stepContext, commit, permissions, nodeMajor)
		}
		switch {
		case failed && asString(step["continue-on-error"]) == "true":
			record.Conclusion = "success"
			record.Log = append(record.Log, "##[warning]The step failed, but continue-on-error is set")
		case failed:
			record.Conclusion = "failure"
			result.Conclusion = "failure"
		default:
			record.Conclusion = "success"
		}
		result.Steps = append(result.Steps, record)
		if record.Conclusion == "failure" && strings.HasPrefix(record.Name, "Set up job") {
			break
		}
	}
}

func stepTitle(step map[string]any, index int) string {
	if uses := asString(step["uses"]); uses != "" {
		return "Run " + uses
	}
	if command := asString(step["run"]); command != "" {
		return "Run " + strings.SplitN(strings.TrimSpace(command), "\n", 2)[0]
	}

	return fmt.Sprintf("Step %d", index+1)
}

// runAction checks an action reference and applies what the action needs.
func (repo *RepoState) runAction(record *RunStep, uses string, step map[string]any, context *evalContext, permissions map[string]string, nodeMajor *int) bool {
	record.Log = append(record.Log, "##[group]Run "+uses)
	name, version, _ := strings.Cut(uses, "@")
	versions, found := knownActions[name]
	if !found {
		record.Log = append(record.Log, fmt.Sprintf("##[error]Unable to resolve action `%s`, repository not found", uses))

		return true
	}
	if !contains(versions, version) {
		record.Log = append(record.Log, fmt.Sprintf("##[error]Unable to resolve action `%s`, unable to find version `%s`", uses, version))

		return true
	}
	with := stringMap(step["with"])
	if name == "actions/setup-node" {
		if wanted := context.expand(with["node-version"]); wanted != "" {
			*nodeMajor = atoi(strings.TrimPrefix(strings.Split(wanted, ".")[0], "v"))
		}
		record.Log = append(record.Log, fmt.Sprintf("Found in cache @ /opt/hostedtoolcache/node/%d.x/x64", *nodeMajor))
	}
	if scope, writes := actionsThatWrite[name]; writes && permissions[scope] != "write" {
		record.Log = append(record.Log, "⚠️ GitHub Releases requires a GitHub Personal Access Token or the GITHUB_TOKEN with write access to contents.", "##[error]Resource not accessible by integration")

		return true
	}
	if name == "actions/checkout" && version == "v2" {
		record.Log = append(record.Log, "##[warning]Node.js 12 actions are deprecated. Please update the following actions to use Node.js 20: actions/checkout@v2")
	}

	return false
}

var npmScript = regexp.MustCompile(`^npm (?:run )?([a-z:_-]+)(?: .*)?$`)

// runCommands evaluates the lines of a run step in order, and stops at the first one that fails.
func (repo *RepoState) runCommands(record *RunStep, commands string, context *evalContext, commit *Commit, permissions map[string]string, nodeMajor int) bool {
	lines := strings.Split(commands, "\n")
	record.Log = append(record.Log, "##[group]Run "+strings.TrimSpace(lines[0]))
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "set ") {
			continue
		}
		record.Log = append(record.Log, "$ "+line)
		fail := func(code int, messages ...string) bool {
			record.Log = append(record.Log, messages...)
			record.Log = append(record.Log, fmt.Sprintf("##[error]Process completed with exit code %d.", code))

			return true
		}
		switch {
		case strings.HasPrefix(line, "echo "):
			text := strings.Trim(strings.TrimPrefix(line, "echo "), "\"'")
			record.Log = append(record.Log, strings.Replace(text, "::warning::", "##[warning]", 1))
		case line == "false" || line == "exit 1":
			return fail(1)
		case strings.HasPrefix(line, "exit "):
			if code := atoi(strings.TrimPrefix(line, "exit ")); code != 0 {
				return fail(code)
			}
		case line == "npm ci" || strings.HasPrefix(line, "npm ci "):
			if problems := npmEngineProblem(commit.Files, nodeMajor); problems != "" {
				return fail(1, problems)
			}
			if problems := npmLockProblem(commit.Files); problems != "" {
				return fail(1, problems)
			}
			record.Log = append(record.Log, "added 142 packages, and audited 143 packages in 3s")
		case line == "npm install" || strings.HasPrefix(line, "npm install "):
			if problems := npmEngineProblem(commit.Files, nodeMajor); problems != "" {
				return fail(1, problems)
			}
			record.Log = append(record.Log, "added 142 packages, and audited 143 packages in 4s")
		case npmScript.MatchString(line):
			script := npmScript.FindStringSubmatch(line)[1]
			if problem := repo.runNpmScript(record, commit, script, context, permissions, nodeMajor); problem != 0 {
				return fail(problem)
			}
		case strings.HasPrefix(line, "./") || strings.HasPrefix(line, "bash ") || strings.HasPrefix(line, "sh "):
			target := strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(line, "bash "), "sh "), "./")
			target = strings.Fields(target)[0]
			if code := repo.runProgramFile(record, commit, target, context, permissions); code != 0 {
				return fail(code)
			}
		case strings.HasPrefix(line, "test -f "):
			if _, found := commit.Files[strings.TrimSpace(strings.TrimPrefix(line, "test -f "))]; !found {
				return fail(1)
			}
		}
	}

	return false
}

// runProgramFile runs a script of the repository: its "# sim:" line says what it needs.
func (repo *RepoState) runProgramFile(record *RunStep, commit *Commit, target string, context *evalContext, permissions map[string]string) int {
	content, found := commit.Files[target]
	if !found {
		record.Log = append(record.Log, fmt.Sprintf("bash: %s: No such file or directory", target))

		return 127
	}
	keys := programOf(content)
	for _, name := range strings.Split(keys["needs_env"], ",") {
		name = strings.TrimSpace(name)
		if name != "" && context.env[name] == "" {
			message := firstNonEmpty(keys["needs_msg"], "Error: %s is not set")
			record.Log = append(record.Log, fmt.Sprintf(message, name))

			return 1
		}
	}
	if need := keys["needs_permission"]; need != "" {
		scope, level, _ := strings.Cut(need, ":")
		if permissions[scope] != level {
			record.Log = append(record.Log, "remote: Permission to "+repo.Org+"/"+repo.Name+".git denied to github-actions[bot].", "fatal: unable to access 'https://github.com/"+repo.Org+"/"+repo.Name+".git/': The requested URL returned error: 403")

			return 128
		}
	}
	if keys["warning"] != "" {
		record.Log = append(record.Log, "##[warning]"+keys["warning"])
	}

	return 0
}

func (repo *RepoState) runNpmScript(record *RunStep, commit *Commit, script string, context *evalContext, permissions map[string]string, nodeMajor int) int {
	pack := packageJSON(commit.Files)
	command, found := pack.Scripts[script]
	if !found {
		record.Log = append(record.Log, fmt.Sprintf("npm ERR! Missing script: \"%s\"", script))

		return 1
	}
	if problem := npmEngineProblem(commit.Files, nodeMajor); problem != "" {
		record.Log = append(record.Log, problem)

		return 1
	}
	record.Log = append(record.Log, "> "+pack.Name+"@1.0.0 "+script, "> "+command)
	fields := strings.Fields(command)
	if len(fields) >= 2 && (fields[0] == "node" || fields[0] == "sh" || fields[0] == "bash") {
		return repo.runProgramFile(record, commit, fields[1], context, permissions)
	}
	if strings.Contains(command, "exit 1") {
		return 1
	}

	return 0
}

// ---- npm package files -----------------------------------------------------------------------------------------

type npmPackage struct {
	Name            string            `json:"name"`
	Scripts         map[string]string `json:"scripts"`
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
	Engines         map[string]string `json:"engines"`
}

func packageJSON(files map[string]string) npmPackage {
	var pack npmPackage
	_ = json.Unmarshal([]byte(files["package.json"]), &pack)

	return pack
}

type npmLock struct {
	Packages map[string]any `json:"packages"`
}

// npmLockProblem is npm ci's complaint when package.json and the lock file disagree.
func npmLockProblem(files map[string]string) string {
	lockText, found := files["package-lock.json"]
	if !found {
		return "npm ERR! The `npm ci` command can only install with an existing package-lock.json or\nnpm ERR! npm-shrinkwrap.json with lockfileVersion >= 1. Run an install with npm@5 or\nnpm ERR! later to generate a package-lock.json file, then try again."
	}
	var lock npmLock
	_ = json.Unmarshal([]byte(lockText), &lock)
	pack := packageJSON(files)
	missing := []string{}
	for _, group := range []map[string]string{pack.Dependencies, pack.DevDependencies} {
		for name, version := range group {
			if _, found := lock.Packages["node_modules/"+name]; !found {
				missing = append(missing, fmt.Sprintf("npm ERR! Missing: %s@%s from lock file", name, version))
			}
		}
	}
	if len(missing) == 0 {
		return ""
	}
	sort.Strings(missing)

	return "npm ERR! `npm ci` can only install packages when your package.json and package-lock.json or npm-shrinkwrap.json are in sync. Please update your lock file with `npm install` before continuing.\nnpm ERR!\n" + strings.Join(missing, "\n")
}

// npmEngineProblem is npm's complaint when the Node version is older than package.json asks for.
func npmEngineProblem(files map[string]string, nodeMajor int) string {
	required := packageJSON(files).Engines["node"]
	match := regexp.MustCompile(`>=\s*(\d+)`).FindStringSubmatch(required)
	if match == nil || nodeMajor >= atoi(match[1]) {
		return ""
	}

	return fmt.Sprintf("npm ERR! code EBADENGINE\nnpm ERR! engine Unsupported engine\nnpm ERR! engine Not compatible with your version of node/npm\nnpm ERR! notsup Required: {\"node\":\"%s\"}\nnpm ERR! notsup Actual:   {\"node\":\"v%d.19.0\"}", required, nodeMajor)
}

// writeLock builds the lock file text npm install would write for a package.json.
func writeLock(files map[string]string) string {
	pack := packageJSON(files)
	packages := map[string]any{"": map[string]any{"name": pack.Name, "version": "1.0.0"}}
	names := []string{}
	for name := range pack.Dependencies {
		names = append(names, name)
	}
	for name := range pack.DevDependencies {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		packages["node_modules/"+name] = map[string]any{"version": strings.TrimLeft(firstNonEmpty(pack.Dependencies[name], pack.DevDependencies[name]), "^~")}
	}
	encoded, _ := json.MarshalIndent(map[string]any{"name": pack.Name, "version": "1.0.0", "lockfileVersion": 3, "packages": packages}, "", "  ")

	return string(encoded) + "\n"
}

// base name helper used by the commands.
func baseName(name string) string { return path.Base(name) }
