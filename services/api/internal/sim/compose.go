package sim

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// docker compose: reads docker-compose.yml from the current folder and manages the containers of that project.

type composeFile struct {
	Services map[string]composeService `yaml:"services"`
	Volumes  map[string]any            `yaml:"volumes"`
	Networks map[string]any            `yaml:"networks"`
}

type composeService struct {
	Image         string    `yaml:"image"`
	ContainerName string    `yaml:"container_name"`
	Ports         []any     `yaml:"ports"`
	Environment   yaml.Node `yaml:"environment"`
	Volumes       []any     `yaml:"volumes"`
	DependsOn     any       `yaml:"depends_on"`
	Restart       string    `yaml:"restart"`
	User          string    `yaml:"user"`
	Command       any       `yaml:"command"`
	Healthcheck   *struct {
		Test    any    `yaml:"test"`
		Disable bool   `yaml:"disable"`
		Retries int    `yaml:"retries"`
		Start   string `yaml:"start_period"`
	} `yaml:"healthcheck"`
}

var composeNames = []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"}

var variablePattern = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::?-([^}]*))?\}|\$([A-Za-z_][A-Za-z0-9_]*)`)

// loadCompose finds and reads the project file in a folder, filling in ${VARIABLES} from the shell and the .env file.
func (docker *DockerState) loadCompose(folder string, explicit string, env map[string]string) (*composeFile, string, string, string, string) {
	machine := docker.machine
	file := ""
	if explicit != "" {
		file = explicit
	} else {
		for _, name := range composeNames {
			if machine.FS.Exists(folder + "/" + name) {
				file = folder + "/" + name
				break
			}
		}
	}
	if file == "" {
		return nil, "", "", "no configuration file provided: not found", ""
	}
	text, found := machine.ReadFile(file)
	if !found {
		return nil, "", "", fmt.Sprintf("open %s: no such file or directory", file), ""
	}
	known := map[string]string{}
	if dotenv, ok := machine.ReadFile(folder + "/.env"); ok {
		for _, line := range strings.Split(dotenv, "\n") {
			line = strings.TrimSpace(line)
			if key, value, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, "#") {
				known[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), "\"'")
			}
		}
	}
	for key, value := range env {
		known[key] = value
	}
	warnings := strings.Builder{}
	substituted := variablePattern.ReplaceAllStringFunc(text, func(match string) string {
		parts := variablePattern.FindStringSubmatch(match)
		name := firstNonEmpty(parts[1], parts[3])
		if value, ok := known[name]; ok && value != "" {
			return value
		}
		if strings.Contains(match, "-") && parts[2] != "" || strings.Contains(match, ":-") || strings.Contains(match, "${"+name+"-") {
			return parts[2]
		}
		warnings.WriteString(fmt.Sprintf("WARN[0000] The \"%s\" variable is not set. Defaulting to a blank string.\n", name))

		return ""
	})
	var parsed composeFile
	if err := yaml.Unmarshal([]byte(substituted), &parsed); err != nil {
		return nil, "", "", "yaml: " + strings.TrimPrefix(err.Error(), "yaml: "), ""
	}
	if len(parsed.Services) == 0 {
		return nil, "", "", "no service selected", ""
	}

	return &parsed, file, substituted, "", warnings.String()
}

// envMap reads a compose environment section, as a map or as a list of NAME=value. Values keep the text as written,
// so a password such as 58527e57 is not turned into a number.
func envMap(node yaml.Node) map[string]string {
	out := map[string]string{}
	switch node.Kind {
	case yaml.MappingNode:
		for index := 0; index+1 < len(node.Content); index += 2 {
			out[node.Content[index].Value] = node.Content[index+1].Value
		}
	case yaml.SequenceNode:
		for _, item := range node.Content {
			key, text, _ := strings.Cut(item.Value, "=")
			out[key] = text
		}
	}

	return out
}

// dependencies lists the services a service waits for, and the condition for each.
func (service composeService) dependencies() map[string]string {
	out := map[string]string{}
	switch typed := service.DependsOn.(type) {
	case []any:
		for _, item := range typed {
			out[fmt.Sprint(item)] = "service_started"
		}
	case map[string]any:
		for name, detail := range typed {
			condition := "service_started"
			if inner, ok := detail.(map[string]any); ok {
				if text, ok := inner["condition"].(string); ok {
					condition = text
				}
			}
			out[name] = condition
		}
	}

	return out
}

// order puts services in start order: a service comes after the ones it depends on.
func (file *composeFile) order() ([]string, string) {
	names := make([]string, 0, len(file.Services))
	for name := range file.Services {
		names = append(names, name)
	}
	sort.Strings(names)
	done := map[string]bool{}
	list := []string{}
	var visit func(name string, trail []string) string
	visit = func(name string, trail []string) string {
		if done[name] {
			return ""
		}
		if contains(trail, name) {
			return "dependency cycle detected: " + strings.Join(append(trail, name), " -> ")
		}
		service, ok := file.Services[name]
		if !ok {
			return fmt.Sprintf("service \"%s\" depends on undefined service \"%s\": invalid compose project", trail[len(trail)-1], name)
		}
		dependencies := make([]string, 0)
		for dependency := range service.dependencies() {
			dependencies = append(dependencies, dependency)
		}
		sort.Strings(dependencies)
		for _, dependency := range dependencies {
			if problem := visit(dependency, append(trail, name)); problem != "" {
				return problem
			}
		}
		done[name] = true
		list = append(list, name)

		return ""
	}
	for _, name := range names {
		if problem := visit(name, nil); problem != "" {
			return nil, problem
		}
	}

	return list, ""
}

func projectName(folder string, explicit string) string {
	name := firstNonEmpty(explicit, path.Base(folder))

	return strings.ToLower(regexp.MustCompile(`[^a-zA-Z0-9_-]`).ReplaceAllString(name, ""))
}

func (docker *DockerState) cmdCompose(c *cmd, args []string) result {
	set, bad := parseFlags(args, map[string]string{"-f": "file", "--file": "file", "-p": "project", "--project-name": "project", "--project-directory": "dir", "--env-file": "envfile", "--profile": "profile"}, map[string]string{"--ansi": "x", "--verbose": "v"})
	if bad != "" {
		return result{out: bad + "\n", status: 1}
	}
	if len(set.rest) == 0 {
		return result{out: "Usage:  docker compose [OPTIONS] COMMAND\n\nDefine and run multi-container applications with Docker.\n\nCommands:\n  up          Create and start containers\n  down        Stop and remove containers, networks\n  ps          List containers\n  logs        View output from containers\n  exec        Execute a command in a running container\n  restart     Restart service containers\n  stop        Stop services\n  start       Start services\n  config      Parse, resolve and render compose file\n", status: 0}
	}
	folder := c.shell.cwd
	if dir := set.value("dir"); dir != "" {
		folder = Clean(c.shell.cwd, dir)
	}
	explicit := ""
	if file := set.value("file"); file != "" {
		explicit = Clean(c.shell.cwd, file)
		if set.value("dir") == "" {
			folder = path.Dir(explicit)
		}
	}
	file, source, _, problem, warnings := docker.loadCompose(folder, explicit, c.shell.env)
	if problem != "" {
		return result{out: warnings + problem + "\n", status: 1}
	}
	_ = source
	project := projectName(folder, set.value("project"))
	sub, rest := set.rest[0], set.rest[1:]
	switch sub {
	case "config":
		for _, arg := range rest {
			if arg == "-q" || arg == "--quiet" {
				return result{out: warnings}
			}
		}
		text, _ := docker.machine.ReadFile(source)

		return result{out: warnings + text}
	case "up":
		return docker.composeUp(file, project, folder, rest, warnings)
	case "down":
		return docker.composeDown(file, project, rest)
	case "ps":
		return docker.composePS(file, project, rest)
	case "logs":
		return docker.composeLogs(file, project, rest)
	case "stop", "start", "restart":
		return docker.composeLifecycle(sub, file, project, rest)
	case "exec":
		return docker.composeExec(project, rest)
	case "pull", "build":
		return result{out: warnings}
	}

	return result{out: fmt.Sprintf("docker: 'compose %s' is not a docker compose command.\n", sub), status: 1}
}

func (docker *DockerState) projectContainer(project string, service string) *DockerContainer {
	for _, container := range docker.Containers {
		if container.Project == project && container.Service == service {
			return container
		}
	}

	return nil
}

// serviceHash summarises what matters about a service, not how the file is laid out.
func serviceHash(service composeService) string {
	env := envMap(service.Environment)
	keys := make([]string, 0, len(env))
	for key := range env {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := []string{service.Image, service.ContainerName, service.Restart, service.User, fmt.Sprint(service.Ports), fmt.Sprint(service.Volumes), fmt.Sprint(service.Command)}
	for _, key := range keys {
		parts = append(parts, key+"="+env[key])
	}
	dependencies := service.dependencies()
	names := make([]string, 0, len(dependencies))
	for name := range dependencies {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		parts = append(parts, "dep:"+name+":"+dependencies[name])
	}
	if service.Healthcheck != nil {
		parts = append(parts, fmt.Sprint("health:", service.Healthcheck.Test, service.Healthcheck.Disable))
	}

	return hash(strings.Join(parts, "|"))
}

func (docker *DockerState) composeUp(file *composeFile, project string, folder string, args []string, warnings string) result {
	machine := docker.machine
	order, problem := file.order()
	if problem != "" {
		return result{out: warnings + problem + "\n", status: 1}
	}
	wanted := []string{}
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			wanted = append(wanted, arg)
		}
	}
	out := strings.Builder{}
	out.WriteString(warnings)
	lines := []string{}
	network := project + "_default"
	if docker.Networks[network] == nil {
		docker.Networks[network] = &DockerNetwork{Name: network, Subnet: fmt.Sprintf("172.%d.0.0/16", 18+len(docker.Networks))}
		lines = append(lines, fmt.Sprintf(" ✔ Network %s  Created", network))
	}
	for volume := range file.Volumes {
		docker.volumeFor(project + "_" + volume)
	}
	status := 0
	for _, name := range order {
		if len(wanted) > 0 && !contains(wanted, name) && !dependsOnAny(file, name, wanted) {
			continue
		}
		service := file.Services[name]
		hashNow := serviceHash(service)
		existing := docker.projectContainer(project, name)
		containerName := firstNonEmpty(service.ContainerName, fmt.Sprintf("%s-%s-1", project, name))
		label := fmt.Sprintf(" ✔ Container %s", containerName)

		// Wait for what this service depends on.
		for dependency, condition := range service.dependencies() {
			target := docker.projectContainer(project, dependency)
			if target == nil {
				continue
			}
			if condition == "service_healthy" {
				for waited := 0; waited < 120 && !(target.State == "running" && (target.Health == "healthy" || target.HealthCmd == "")); waited++ {
					machine.Advance(time.Second)
				}
				if target.State != "running" || (target.HealthCmd != "" && target.Health != "healthy") {
					return result{out: out.String() + fmt.Sprintf("dependency failed to start: container %s is unhealthy\n", target.Name), status: 1}
				}
			}
		}

		if existing != nil && existing.ConfigHash == hashNow {
			if existing.State != "running" {
				existing.Logs = nil
				docker.run(existing)
				lines = append(lines, label+"  Started")
			} else {
				lines = append(lines, label+"  Running")
			}
			continue
		}
		recreated := false
		if existing != nil {
			docker.removeContainer(existing)
			recreated = true
		}
		container, problem := docker.composeContainer(project, name, service, hashNow, containerName, network)
		if problem != "" {
			return result{out: out.String() + problem + "\n", status: 1}
		}
		docker.Containers = append(docker.Containers, container)
		docker.run(container)
		if container.Error != "" {
			lines = append(lines, label+"  Error")
			out.WriteString("Error response from daemon: " + container.Error + "\n")
			status = 1
			continue
		}
		if recreated {
			lines = append(lines, label+"  Recreated")
		}
		lines = append(lines, label+"  Started")
		machine.Advance(time.Second)
	}
	out.WriteString(fmt.Sprintf("[+] Running %d/%d\n", len(lines), len(lines)))
	for _, line := range lines {
		out.WriteString(line + "\n")
	}

	return result{out: out.String(), status: status}
}

func dependsOnAny(file *composeFile, name string, wanted []string) bool {
	for _, target := range wanted {
		if _, ok := file.Services[target].dependencies()[name]; ok {
			return true
		}
	}

	return false
}

// composeContainer builds the container for one service from its definition.
func (docker *DockerState) composeContainer(project string, name string, service composeService, hashNow string, containerName string, network string) (*DockerContainer, string) {
	machine := docker.machine
	ref := normalizeRef(service.Image)
	image := docker.Images[ref]
	if service.Image == "" {
		return nil, fmt.Sprintf("service \"%s\" has neither an image nor a build context specified: invalid compose project", name)
	}
	if image == nil || !image.Local {
		pulled, problem := docker.pullDefault(service.Image)
		if problem != "" {
			return nil, fmt.Sprintf("%s", problem)
		}
		image = pulled
	}
	container := &DockerContainer{ID: docker.fakeID(containerName), Name: containerName, Image: ref, Env: map[string]string{}, Restart: firstNonEmpty(service.Restart, "no"), Network: network, Aliases: []string{name}, State: "created", Created: machine.Now, User: firstNonEmpty(service.User, image.User), Project: project, Service: name, ConfigHash: hashNow}
	for key, value := range image.Env {
		container.Env[key] = value
	}
	for key, value := range envMap(service.Environment) {
		container.Env[key] = value
	}
	for _, item := range service.Ports {
		port, problem := parsePort(strings.Trim(fmt.Sprint(item), "\""))
		if problem != "" {
			return nil, problem
		}
		container.Ports = append(container.Ports, port)
	}
	for _, item := range service.Volumes {
		mount, problem := docker.parseMount(fmt.Sprint(item), "/")
		if problem != "" {
			return nil, problem
		}
		if mount.Volume {
			mount.Source = project + "_" + mount.Source
			docker.volumeFor(mount.Source)
		}
		container.Mounts = append(container.Mounts, mount)
	}
	switch typed := service.Command.(type) {
	case string:
		container.Cmd = strings.Fields(typed)
	case []any:
		for _, word := range typed {
			container.Cmd = append(container.Cmd, fmt.Sprint(word))
		}
	}
	if service.Healthcheck != nil && !service.Healthcheck.Disable {
		container.HealthCmd = fmt.Sprint(service.Healthcheck.Test)
	}

	return container, ""
}

func (docker *DockerState) composeDown(file *composeFile, project string, args []string) result {
	removeVolumes := false
	for _, arg := range args {
		if arg == "-v" || arg == "--volumes" {
			removeVolumes = true
		}
	}
	lines := []string{}
	for _, container := range append([]*DockerContainer{}, docker.Containers...) {
		if container.Project == project {
			docker.removeContainer(container)
			lines = append(lines, fmt.Sprintf(" ✔ Container %s  Removed", container.Name))
		}
	}
	if removeVolumes {
		for name := range docker.Volumes {
			if strings.HasPrefix(name, project+"_") {
				delete(docker.Volumes, name)
				lines = append(lines, fmt.Sprintf(" ✔ Volume %s  Removed", name))
			}
		}
	}
	if docker.Networks[project+"_default"] != nil {
		delete(docker.Networks, project+"_default")
		lines = append(lines, fmt.Sprintf(" ✔ Network %s_default  Removed", project))
	}
	if len(lines) == 0 {
		return result{}
	}

	return result{out: fmt.Sprintf("[+] Running %d/%d\n%s\n", len(lines), len(lines), strings.Join(lines, "\n"))}
}

func (docker *DockerState) composePS(file *composeFile, project string, args []string) result {
	all, quiet := false, false
	for _, arg := range args {
		if arg == "-a" || arg == "--all" {
			all = true
		}
		if arg == "-q" || arg == "--quiet" {
			quiet = true
		}
	}
	rows := [][]string{{"NAME", "IMAGE", "COMMAND", "SERVICE", "CREATED", "STATUS", "PORTS"}}
	ids := strings.Builder{}
	for _, container := range docker.sortedContainers() {
		if container.Project != project || (!all && container.State != "running" && container.State != "restarting") {
			continue
		}
		ids.WriteString(container.ID + "\n")
		row := docker.containerRow(container)
		rows = append(rows, []string{container.Name, row["Image"].(string), row["Command"].(string), container.Service, row["RunningFor"].(string), row["Status"].(string), row["Ports"].(string)})
	}

	if quiet {
		return result{out: ids.String()}
	}

	return result{out: table(rows)}
}

func (docker *DockerState) composeLogs(file *composeFile, project string, args []string) result {
	wanted := []string{}
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			wanted = append(wanted, arg)
		}
	}
	out := strings.Builder{}
	width := 0
	for _, container := range docker.Containers {
		if container.Project == project {
			width = max(width, len(container.Name))
		}
	}
	names := []*DockerContainer{}
	for _, container := range docker.Containers {
		if container.Project == project && (len(wanted) == 0 || contains(wanted, container.Service)) {
			names = append(names, container)
		}
	}
	sort.Slice(names, func(left int, right int) bool { return names[left].Name < names[right].Name })
	for _, container := range names {
		for _, line := range container.Logs {
			out.WriteString(fmt.Sprintf("%-*s  | %s\n", width, container.Name, line))
		}
	}

	return result{out: out.String()}
}

func (docker *DockerState) composeLifecycle(action string, file *composeFile, project string, args []string) result {
	wanted := []string{}
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			wanted = append(wanted, arg)
		}
	}
	lines := []string{}
	for _, container := range docker.Containers {
		if container.Project != project || (len(wanted) > 0 && !contains(wanted, container.Service)) {
			continue
		}
		switch action {
		case "stop":
			if container.State == "running" {
				container.State, container.Finished, container.StoppedByUser = "exited", docker.machine.Now, true
				docker.releasePorts(container)
			}
			lines = append(lines, fmt.Sprintf(" ✔ Container %s  Stopped", container.Name))
		case "start", "restart":
			docker.releasePorts(container)
			container.Logs = nil
			docker.run(container)
			lines = append(lines, fmt.Sprintf(" ✔ Container %s  Started", container.Name))
		}
	}

	return result{out: fmt.Sprintf("[+] Running %d/%d\n%s\n", len(lines), len(lines), strings.Join(lines, "\n"))}
}

func (docker *DockerState) composeExec(project string, args []string) result {
	set, _ := parseFlags(args, map[string]string{"-u": "user", "-e": "env", "-w": "workdir"}, map[string]string{"-T": "t", "-d": "d"})
	if len(set.rest) < 2 {
		return result{out: "\"docker compose exec\" requires at least 2 arguments.\n", status: 1}
	}
	container := docker.projectContainer(project, set.rest[0])
	if container == nil {
		return result{out: fmt.Sprintf("no such service: %s\n", set.rest[0]), status: 1}
	}
	if container.State != "running" {
		return result{out: fmt.Sprintf("service \"%s\" is not running\n", set.rest[0]), status: 1}
	}

	return docker.inContainer(container, firstNonEmpty(set.value("user"), container.User), strings.Join(set.rest[1:], " "))
}
