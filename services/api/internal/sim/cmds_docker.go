package sim

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// registerDocker is called from the main init so the command map exists.
func registerDocker() {
	builtins["docker"] = cmdDocker
	delete(notInstalled, "docker")
}

var adjectives = []string{"quirky", "silent", "brave", "eager", "gentle", "jolly", "keen", "lucid", "nimble", "quiet"}
var scientists = []string{"turing", "hopper", "lovelace", "ritchie", "thompson", "knuth", "liskov", "torvalds", "dijkstra", "cerf"}

const daemonDenied = "permission denied while trying to connect to the Docker daemon socket at unix:///var/run/docker.sock: Get \"http://%2Fvar%2Frun%2Fdocker.sock/v1.43/containers/json\": dial unix /var/run/docker.sock: connect: permission denied\n"

// table lays out rows in aligned columns, three spaces apart, as the docker command does.
func table(rows [][]string) string {
	widths := []int{}
	for _, row := range rows {
		for index, cell := range row {
			if index >= len(widths) {
				widths = append(widths, 0)
			}
			widths[index] = max(widths[index], len(cell))
		}
	}
	builder := strings.Builder{}
	for _, row := range rows {
		for index, cell := range row {
			if index == len(row)-1 {
				builder.WriteString(cell)
			} else {
				builder.WriteString(cell + strings.Repeat(" ", widths[index]-len(cell)+3))
			}
		}
		builder.WriteString("\n")
	}

	return builder.String()
}

// flagSet is a tiny argument parser for docker's flags: names that take a value, names that do not.
type flagSet struct {
	values map[string][]string
	bools  map[string]bool
	rest   []string
}

func parseFlags(args []string, withValue map[string]string, boolean map[string]string) (*flagSet, string) {
	set := &flagSet{values: map[string][]string{}, bools: map[string]bool{}}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			set.rest = append(set.rest, args[index:]...)
			return set, ""
		}
		name, inline, hasInline := strings.Cut(arg, "=")
		if canonical, found := withValue[name]; found {
			if hasInline {
				set.values[canonical] = append(set.values[canonical], inline)
			} else if index+1 < len(args) {
				index++
				set.values[canonical] = append(set.values[canonical], args[index])
			} else {
				return set, fmt.Sprintf("flag needs an argument: '%s' in %s", strings.TrimLeft(name, "-"), name)
			}
			continue
		}
		if canonical, found := boolean[name]; found {
			set.bools[canonical] = true
			continue
		}
		// Short flags may be combined, such as -it or -dit.
		if !strings.HasPrefix(arg, "--") && len(arg) > 2 {
			allKnown := true
			for _, letter := range arg[1:] {
				if _, found := boolean["-"+string(letter)]; !found {
					allKnown = false
				}
			}
			if allKnown {
				for _, letter := range arg[1:] {
					set.bools[boolean["-"+string(letter)]] = true
				}
				continue
			}
		}

		return set, fmt.Sprintf("unknown flag: %s", name)
	}

	return set, ""
}

func (set *flagSet) value(name string) string {
	if list := set.values[name]; len(list) > 0 {
		return list[len(list)-1]
	}

	return ""
}

func cmdDocker(c *cmd) result {
	machine := c.machine()
	if len(c.args) == 0 || c.args[0] == "--help" || c.args[0] == "help" {
		return result{out: "Usage:  docker [OPTIONS] COMMAND\n\nA self-sufficient runtime for containers\n\nCommon Commands:\n  run         Create and run a new container from an image\n  exec        Execute a command in a running container\n  ps          List containers\n  build       Build an image from a Dockerfile\n  pull        Download an image from a registry\n  images      List images\n  logs        Fetch the logs of a container\n  inspect     Return low-level information on Docker objects\n  stop        Stop one or more running containers\n  start       Start one or more stopped containers\n  rm          Remove one or more containers\n  compose     Docker Compose\n\nRun 'docker COMMAND --help' for more information on a command.\n"}
	}
	if machine.Docker == nil {
		return result{out: "Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?\n", status: 1}
	}
	if c.eff != "root" {
		user := machine.FindUser(c.eff)
		if user == nil || !contains(user.Groups, "docker") {
			return result{out: daemonDenied, status: 1}
		}
	}
	docker := machine.Docker
	sub, args := c.args[0], c.args[1:]
	switch sub {
	case "version":
		return result{out: "Client: Docker Engine - Community\n Version:           24.0.7\n API version:       1.43\n\nServer: Docker Engine - Community\n Engine:\n  Version:          24.0.7\n"}
	case "info":
		running := 0
		for _, container := range docker.Containers {
			if container.State == "running" {
				running++
			}
		}

		return result{out: fmt.Sprintf("Client:\n Version:    24.0.7\n\nServer:\n Containers: %d\n  Running: %d\n  Stopped: %d\n Images: %d\n Server Version: 24.0.7\n Storage Driver: overlay2\n Cgroup Driver: systemd\n", len(docker.Containers), running, len(docker.Containers)-running, docker.localImages())}
	case "ps":
		return docker.cmdPS(args)
	case "run":
		return docker.cmdRun(c, args)
	case "create":
		return docker.cmdRun(c, append([]string{"--sim-create"}, args...))
	case "start":
		return docker.cmdStart(args)
	case "stop", "kill":
		return docker.cmdStop(sub, args)
	case "restart":
		return docker.cmdRestart(args)
	case "update":
		set, _ := parseFlags(args, map[string]string{"--restart": "restart", "-m": "memory", "--memory": "memory"}, map[string]string{})
		out := strings.Builder{}
		for _, name := range set.rest {
			container := docker.container(name)
			if container == nil {
				return result{out: fmt.Sprintf("Error response from daemon: No such container: %s\n", name), status: 1}
			}
			if policy := set.value("restart"); policy != "" {
				container.Restart = policy
			}
			if memory := set.value("memory"); memory != "" {
				container.MemoryMB = parseMemory(memory)
			}
			out.WriteString(name + "\n")
		}

		return result{out: out.String()}
	case "rm":
		return docker.cmdRm(args)
	case "logs":
		return docker.cmdLogs(args)
	case "inspect":
		return docker.cmdInspect(args)
	case "exec":
		return docker.cmdExec(args)
	case "images":
		return docker.cmdImages(args)
	case "image":
		if len(args) > 0 {
			switch args[0] {
			case "ls":
				return docker.cmdImages(args[1:])
			case "rm":
				return docker.cmdRmi(args[1:])
			case "inspect":
				return docker.cmdInspect(args[1:])
			case "prune":
				return docker.cmdPrune(args[1:], true)
			}
		}
	case "rmi":
		return docker.cmdRmi(args)
	case "pull":
		return docker.cmdPull(args)
	case "build":
		return docker.cmdBuild(c, args)
	case "tag":
		return docker.cmdTag(args)
	case "port":
		return docker.cmdPort(args)
	case "volume":
		return docker.cmdVolume(args)
	case "network":
		return docker.cmdNetwork(args)
	case "rename":
		if len(args) == 2 {
			if container := docker.container(args[0]); container != nil {
				container.Name = args[1]
				return result{}
			}
		}
	case "system":
		if len(args) > 0 && args[0] == "prune" {
			return docker.cmdPrune(args[1:], false)
		}
		if len(args) > 0 && args[0] == "df" {
			return docker.cmdDF()
		}
	case "container":
		if len(args) > 0 {
			switch args[0] {
			case "ls":
				return docker.cmdPS(args[1:])
			case "rm":
				return docker.cmdRm(args[1:])
			case "stop":
				return docker.cmdStop("stop", args[1:])
			case "prune":
				return docker.cmdPrune(args[1:], false)
			}
		}
	case "compose":
		return docker.cmdCompose(c, args)
	}

	return result{out: fmt.Sprintf("docker: '%s' is not a docker command.\nSee 'docker --help'\n", sub), status: 1}
}

func (docker *DockerState) localImages() int {
	count := 0
	for _, image := range docker.Images {
		if image.Local {
			count++
		}
	}

	return count
}

// formatTemplate fills a Go template such as {{.Names}} or {{.State.ExitCode}} from a map.
var templateField = regexp.MustCompile(`\{\{\s*(?:json\s+)?\.([A-Za-z0-9_.]*)\s*\}\}`)

func formatTemplate(format string, data map[string]any) string {
	format = strings.ReplaceAll(strings.ReplaceAll(format, "\\t", "\t"), "\\n", "\n")

	return templateField.ReplaceAllStringFunc(format, func(match string) string {
		path := strings.Split(templateField.FindStringSubmatch(match)[1], ".")
		var current any = data
		for _, key := range path {
			if key == "" {
				break
			}
			node, ok := current.(map[string]any)
			if !ok {
				return "<no value>"
			}
			current = node[key]
		}
		if text, ok := current.(string); ok {
			return text
		}
		encoded, _ := json.Marshal(current)

		return strings.Trim(string(encoded), "\"")
	})
}

func (docker *DockerState) containerRow(container *DockerContainer) map[string]any {
	command := strings.Join(container.Cmd, " ")
	if image := docker.Images[container.Image]; image != nil && len(container.Cmd) == 0 {
		command = strings.Join(append(append([]string{}, image.Entry...), image.Cmd...), " ")
	}

	return map[string]any{
		"ID": shortID(container.ID), "Names": container.Name, "Image": strings.TrimSuffix(container.Image, ":latest"), "Command": "\"" + command + "\"",
		"Status": docker.status(container), "State": container.State, "Ports": portsColumn(container),
		"CreatedAt": container.Created.Format("2006-01-02 15:04:05 -0700 MST"), "RunningFor": strings.ToLower(humanSince(container.Created, docker.machine.Now)) + " ago",
	}
}

func (docker *DockerState) cmdPS(args []string) result {
	set, bad := parseFlags(args, map[string]string{"--format": "format", "-f": "filter", "--filter": "filter", "-n": "last", "--last": "last"}, map[string]string{"-a": "all", "--all": "all", "-q": "quiet", "--quiet": "quiet", "--no-trunc": "notrunc", "-s": "size", "-l": "latest", "--latest": "latest"})
	if bad != "" {
		return result{out: bad + "\n", status: 125}
	}
	list := []*DockerContainer{}
	for _, container := range docker.sortedContainers() {
		if !set.bools["all"] && container.State != "running" && container.State != "restarting" {
			continue
		}
		skip := false
		for _, filter := range set.values["filter"] {
			key, value, _ := strings.Cut(filter, "=")
			switch key {
			case "name":
				skip = skip || !strings.Contains(container.Name, value)
			case "status":
				skip = skip || container.State != value
			case "ancestor":
				skip = skip || !strings.HasPrefix(container.Image, normalizeRef(value)[:len(normalizeRef(value))-len(":latest")*btoi(strings.HasSuffix(normalizeRef(value), ":latest") && !strings.Contains(value, ":"))])
			case "id":
				skip = skip || !strings.HasPrefix(container.ID, value)
			case "exited":
				skip = skip || container.State != "exited" || strconv.Itoa(container.ExitCode) != value
			}
		}
		if !skip {
			list = append(list, container)
		}
	}
	if limit := atoi(set.value("last")); limit > 0 && len(list) > limit {
		list = list[:limit]
	}
	if set.bools["latest"] && len(list) > 1 {
		list = list[:1]
	}
	if set.bools["quiet"] {
		out := strings.Builder{}
		for _, container := range list {
			out.WriteString(shortID(container.ID) + "\n")
		}

		return result{out: out.String()}
	}
	if format := set.value("format"); format != "" {
		headed := strings.HasPrefix(format, "table ")
		format = strings.TrimPrefix(format, "table ")
		out := strings.Builder{}
		rows := [][]string{}
		if headed {
			head := templateField.ReplaceAllStringFunc(format, func(match string) string {
				return strings.ToUpper(regexp.MustCompile(`[A-Za-z]+`).FindString(strings.TrimPrefix(strings.TrimSpace(strings.Trim(match, "{}")), ".")))
			})
			rows = append(rows, strings.Split(strings.ReplaceAll(head, "\\t", "\t"), "\t"))
		}
		for _, container := range list {
			line := formatTemplate(format, docker.containerRow(container))
			if headed {
				rows = append(rows, strings.Split(line, "\t"))
			} else {
				out.WriteString(line + "\n")
			}
		}
		if headed {
			return result{out: table(rows)}
		}

		return result{out: out.String()}
	}
	rows := [][]string{{"CONTAINER ID", "IMAGE", "COMMAND", "CREATED", "STATUS", "PORTS", "NAMES"}}
	for _, container := range list {
		row := docker.containerRow(container)
		command := row["Command"].(string)
		if !set.bools["notrunc"] && len(command) > 22 {
			command = command[:20] + "…\""
		}
		rows = append(rows, []string{row["ID"].(string), row["Image"].(string), command, row["RunningFor"].(string), row["Status"].(string), row["Ports"].(string), container.nameOf()})
	}

	return result{out: table(rows)}
}

func btoi(value bool) int {
	if value {
		return 1
	}

	return 0
}

func (container *DockerContainer) nameOf() string { return container.Name }

// randomName picks a name like the real engine when --name is not given.
func (docker *DockerState) randomName() string {
	docker.counter++
	seed := int(docker.machine.Seed) + docker.counter*7
	if seed < 0 {
		seed = -seed
	}

	return adjectives[seed%len(adjectives)] + "_" + scientists[(seed/len(adjectives))%len(scientists)]
}

// pullDefault makes an image local, or reports why it cannot be found.
func (docker *DockerState) pullDefault(ref string) (*DockerImage, string) {
	full := normalizeRef(ref)
	if image := docker.Images[full]; image != nil {
		if !image.Local {
			image.Local = true
		}

		return image, ""
	}
	repo := full[:strings.LastIndex(full, ":")]
	for known := range docker.Images {
		if strings.HasPrefix(known, repo+":") {
			return nil, fmt.Sprintf("Error response from daemon: manifest for %s not found: manifest unknown: manifest unknown", full)
		}
	}

	return nil, fmt.Sprintf("Error response from daemon: pull access denied for %s, repository does not exist or may require 'docker login': denied: requested access to the resource is denied", repo)
}

func (docker *DockerState) cmdRun(c *cmd, args []string) result {
	machine := docker.machine
	set, bad := parseFlags(args,
		map[string]string{"--name": "name", "-p": "publish", "--publish": "publish", "-e": "env", "--env": "env", "-v": "volume", "--volume": "volume", "--restart": "restart", "-u": "user", "--user": "user", "--network": "network", "--net": "network", "-m": "memory", "--memory": "memory", "-w": "workdir", "--workdir": "workdir", "--entrypoint": "entrypoint", "--hostname": "hostname", "-h": "hostname", "--health-cmd": "healthcmd", "--cpus": "cpus", "--env-file": "envfile", "--network-alias": "alias", "--mount": "mount", "-l": "label", "--label": "label", "--pull": "pull"},
		map[string]string{"-d": "detach", "--detach": "detach", "-i": "interactive", "-t": "tty", "--rm": "rm", "--privileged": "privileged", "--sim-create": "create", "--init": "init", "-P": "publishall"})
	if bad != "" {
		return result{out: fmt.Sprintf("unknown flag: %s\nSee 'docker run --help'.\n", strings.TrimPrefix(bad, "unknown flag: ")), status: 125}
	}
	if len(set.rest) == 0 {
		return result{out: "\"docker run\" requires at least 1 argument.\nSee 'docker run --help'.\n\nUsage:  docker run [OPTIONS] IMAGE [COMMAND] [ARG...]\n", status: 125}
	}
	out := strings.Builder{}
	refText := set.rest[0]
	image := docker.image(refText)
	if image == nil || !image.Local {
		out.WriteString(fmt.Sprintf("Unable to find image '%s' locally\n", normalizeRef(refText)))
		pulled, problem := docker.pullDefault(refText)
		if problem != "" {
			out.WriteString("docker: " + problem + ".\nSee 'docker run --help'.\n")

			return result{out: out.String(), status: 125}
		}
		image = pulled
		out.WriteString(pullLines(image))
	}

	name := set.value("name")
	if name == "" {
		name = docker.randomName()
	}
	if existing := docker.container(name); existing != nil {
		return result{out: out.String() + fmt.Sprintf("docker: Error response from daemon: Conflict. The container name \"/%s\" is already in use by container \"%s\". You have to remove (or rename) that container to be able to reuse that name.\nSee 'docker run --help'.\n", name, existing.ID), status: 125}
	}

	container := &DockerContainer{ID: docker.fakeID(name), Name: name, Image: normalizeRef(refText), Env: map[string]string{}, Restart: firstNonEmpty(set.value("restart"), "no"), Network: firstNonEmpty(set.value("network"), "bridge"), State: "created", Created: machine.Now, MemoryMB: parseMemory(set.value("memory")), User: set.value("user")}
	if container.User == "" {
		container.User = image.User
	}
	for key, value := range image.Env {
		container.Env[key] = value
	}
	for _, item := range set.values["env"] {
		key, value, found := strings.Cut(item, "=")
		if !found {
			value = c.shell.env[key]
		}
		container.Env[key] = value
	}
	for _, spec := range set.values["publish"] {
		port, problem := parsePort(spec)
		if problem != "" {
			return result{out: out.String() + "docker: " + problem + ".\nSee 'docker run --help'.\n", status: 125}
		}
		container.Ports = append(container.Ports, port)
	}
	if set.bools["publishall"] {
		for index, port := range image.Expose {
			container.Ports = append(container.Ports, PortMap{Host: 32768 + index, Container: port})
		}
	}
	for _, spec := range set.values["volume"] {
		mount, problem := docker.parseMount(spec, c.shell.cwd)
		if problem != "" {
			return result{out: out.String() + "docker: " + problem + ".\n", status: 125}
		}
		container.Mounts = append(container.Mounts, mount)
	}
	if set.value("hostname") != "" {
		container.Aliases = append(container.Aliases, set.value("hostname"))
	}
	if alias := set.value("alias"); alias != "" {
		container.Aliases = append(container.Aliases, alias)
	}
	container.HealthCmd = set.value("healthcmd")
	if entry := set.value("entrypoint"); entry != "" {
		container.Cmd = append([]string{entry}, set.rest[1:]...)
	} else if len(set.rest) > 1 {
		container.Cmd = set.rest[1:]
	}
	if network := container.Network; network != "bridge" && docker.Networks[network] == nil && network != "host" && network != "none" {
		return result{out: out.String() + fmt.Sprintf("docker: Error response from daemon: network %s not found.\n", network), status: 125}
	}
	for _, mount := range container.Mounts {
		if !mount.Volume && !machine.FS.Exists(mount.Source) {
			// A bind mount of a folder that is missing is created for you, owned by root.
			machine.FS.MkdirAll(mount.Source, "root", "root", 0o755, machine.Now)
		}
	}
	docker.Containers = append(docker.Containers, container)
	if set.bools["create"] {
		return result{out: out.String() + container.ID + "\n"}
	}

	docker.run(container)
	if container.Error != "" {
		if container.State == "created" && strings.Contains(container.Error, "failed programming") {
			return result{out: out.String() + "docker: Error response from daemon: " + container.Error + ".\n", status: 125}
		}

		return result{out: out.String() + "docker: Error response from daemon: " + container.Error + ".\n", status: 127}
	}
	if set.bools["rm"] && container.State == "exited" {
		out.WriteString(strings.Join(container.Logs, "\n"))
		if len(container.Logs) > 0 {
			out.WriteString("\n")
		}
		docker.removeContainer(container)

		return result{out: out.String(), status: container.ExitCode}
	}
	if set.bools["detach"] {
		return result{out: out.String() + container.ID + "\n"}
	}
	// Without -d the real command stays attached. Here the logs are shown and the container carries on in the background.
	if len(container.Logs) > 0 {
		out.WriteString(strings.Join(container.Logs, "\n") + "\n")
	}
	if container.State == "exited" {
		return result{out: out.String(), status: container.ExitCode}
	}

	return result{out: out.String()}
}

var memoryPattern = regexp.MustCompile(`^(\d+)([kKmMgG]?)[bB]?$`)

func parseMemory(text string) int {
	match := memoryPattern.FindStringSubmatch(text)
	if match == nil {
		return 0
	}
	value := atoi(match[1])
	switch strings.ToLower(match[2]) {
	case "g":
		return value * 1024
	case "m", "":
		return value
	}

	return 0
}

// parsePort reads -p HOST:CONTAINER, IP:HOST:CONTAINER or CONTAINER.
func parsePort(spec string) (PortMap, string) {
	spec = strings.TrimSuffix(strings.TrimSuffix(spec, "/tcp"), "/udp")
	parts := strings.Split(spec, ":")
	switch len(parts) {
	case 1:
		return PortMap{Host: 32768, Container: atoi(parts[0])}, ""
	case 2:
		if atoi(parts[0]) == 0 || atoi(parts[1]) == 0 {
			return PortMap{}, fmt.Sprintf("invalid containerPort: %s", parts[len(parts)-1])
		}

		return PortMap{Host: atoi(parts[0]), Container: atoi(parts[1])}, ""
	case 3:
		return PortMap{Addr: parts[0], Host: atoi(parts[1]), Container: atoi(parts[2])}, ""
	}

	return PortMap{}, "invalid port specification: \"" + spec + "\""
}

// parseMount reads -v SOURCE:TARGET[:ro]. A source with a slash (or a dot) is a folder, anything else is a volume name.
func (docker *DockerState) parseMount(spec string, cwd string) (DockerMount, string) {
	parts := strings.Split(spec, ":")
	if len(parts) < 2 {
		return DockerMount{Target: parts[0], Volume: true, Source: "anon-" + shortID(docker.fakeID(spec))}, ""
	}
	source, target := parts[0], parts[1]
	if !strings.HasPrefix(target, "/") {
		return DockerMount{}, fmt.Sprintf("Error response from daemon: invalid mount config for type \"volume\": invalid mount path: '%s' mount path must be absolute", target)
	}
	if strings.HasPrefix(source, "/") || strings.HasPrefix(source, ".") || strings.HasPrefix(source, "~") {
		return DockerMount{Source: Clean(cwd, source), Target: target}, ""
	}
	docker.volumeFor(source)

	return DockerMount{Source: source, Target: target, Volume: true}, ""
}

func pullLines(image *DockerImage) string {
	return fmt.Sprintf("%s: Pulling from library/%s\n%s: Pull complete\nDigest: sha256:%s\nStatus: Downloaded newer image for %s\n", image.Ref[strings.LastIndex(image.Ref, ":")+1:], strings.Split(image.Ref, ":")[0], shortID(image.ID), image.ID[:64-len(shortID(image.ID))+12][:64], image.Ref)
}

func (docker *DockerState) cmdPull(args []string) result {
	if len(args) == 0 {
		return result{out: "\"docker pull\" requires exactly 1 argument.\n", status: 1}
	}
	ref := args[len(args)-1]
	if docker.image(ref) != nil && docker.image(ref).Local {
		return result{out: fmt.Sprintf("%s: Pulling from library/%s\nDigest: sha256:%s\nStatus: Image is up to date for %s\n", ref[strings.LastIndex(ref, ":")+1:], strings.Split(ref, ":")[0], docker.image(ref).ID, normalizeRef(ref))}
	}
	image, problem := docker.pullDefault(ref)
	if problem != "" {
		return result{out: problem + "\n", status: 1}
	}

	return result{out: pullLines(image)}
}

func (docker *DockerState) cmdStart(args []string) result {
	out := strings.Builder{}
	status := 0
	for _, name := range args {
		if strings.HasPrefix(name, "-") {
			continue
		}
		container := docker.container(name)
		if container == nil {
			out.WriteString(fmt.Sprintf("Error response from daemon: No such container: %s\nError: failed to start containers: %s\n", name, name))
			status = 1
			continue
		}
		if container.State != "running" {
			container.Logs = nil
			docker.run(container)
		}
		if container.Error != "" {
			out.WriteString("Error response from daemon: " + container.Error + "\nError: failed to start containers: " + container.Name + "\n")
			status = 1
			continue
		}
		out.WriteString(name + "\n")
	}

	return result{out: out.String(), status: status}
}

func (docker *DockerState) cmdStop(sub string, args []string) result {
	out := strings.Builder{}
	status := 0
	for index := 0; index < len(args); index++ {
		name := args[index]
		if name == "-t" || name == "--time" || name == "-s" {
			index++
			continue
		}
		if strings.HasPrefix(name, "-") {
			continue
		}
		container := docker.container(name)
		if container == nil {
			out.WriteString(fmt.Sprintf("Error response from daemon: No such container: %s\n", name))
			status = 1
			continue
		}
		if container.State == "running" || container.State == "restarting" {
			container.StoppedByUser = true
			container.State, container.Finished = "exited", docker.machine.Now
			container.ExitCode = map[string]int{"stop": 0, "kill": 137}[sub]
			// A manual stop is final for restart policies other than always, and a restart policy of
			// always does not bring back a container that was stopped by hand.
			container.Restart = stoppedPolicy(container.Restart)
			docker.releasePorts(container)
			docker.machine.Advance(time.Second)
		}
		out.WriteString(name + "\n")
	}

	return result{out: out.String(), status: status}
}

// stoppedPolicy keeps a note that a container was stopped by hand: tick treats ExitCode 0 as final for these policies.
func stoppedPolicy(policy string) string { return policy }

func (docker *DockerState) cmdRestart(args []string) result {
	out := strings.Builder{}
	for _, name := range args {
		if strings.HasPrefix(name, "-") {
			continue
		}
		container := docker.container(name)
		if container == nil {
			out.WriteString(fmt.Sprintf("Error response from daemon: No such container: %s\n", name))
			continue
		}
		docker.releasePorts(container)
		docker.run(container)
		out.WriteString(name + "\n")
	}

	return result{out: out.String()}
}

func (docker *DockerState) cmdRm(args []string) result {
	out := strings.Builder{}
	status := 0
	force := false
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			force = force || strings.Contains(arg, "f")
			continue
		}
		container := docker.container(arg)
		if container == nil {
			out.WriteString(fmt.Sprintf("Error response from daemon: No such container: %s\n", arg))
			status = 1
			continue
		}
		if container.State == "running" && !force {
			out.WriteString(fmt.Sprintf("Error response from daemon: cannot remove container \"/%s\": container is running: stop the container before removing or force remove\n", container.Name))
			status = 1
			continue
		}
		docker.removeContainer(container)
		out.WriteString(arg + "\n")
	}

	return result{out: out.String(), status: status}
}

func (docker *DockerState) cmdLogs(args []string) result {
	set, bad := parseFlags(args, map[string]string{"--tail": "tail", "-n": "tail", "--since": "since", "--until": "until"}, map[string]string{"-f": "follow", "--follow": "follow", "-t": "time", "--timestamps": "time", "--details": "details"})
	if bad != "" || len(set.rest) == 0 {
		return result{out: "\"docker logs\" requires exactly 1 argument.\nSee 'docker logs --help'.\n", status: 1}
	}
	container := docker.container(set.rest[0])
	if container == nil {
		return result{out: fmt.Sprintf("Error response from daemon: No such container: %s\n", set.rest[0]), status: 1}
	}
	lines := container.Logs
	if tail := set.value("tail"); tail != "" && tail != "all" {
		if count := atoi(tail); count < len(lines) {
			lines = lines[len(lines)-count:]
		}
	}
	if len(lines) == 0 {
		return result{}
	}

	return result{out: strings.Join(lines, "\n") + "\n"}
}

func (docker *DockerState) containerJSON(container *DockerContainer) map[string]any {
	bindings := map[string]any{}
	exposed := map[string]any{}
	for _, port := range container.Ports {
		key := fmt.Sprintf("%d/tcp", port.Container)
		bindings[key] = []any{map[string]any{"HostIp": port.Addr, "HostPort": strconv.Itoa(port.Host)}}
		exposed[key] = map[string]any{}
	}
	binds := []any{}
	mounts := []any{}
	for _, mount := range container.Mounts {
		binds = append(binds, mount.Source+":"+mount.Target)
		kind := "bind"
		if mount.Volume {
			kind = "volume"
		}
		mounts = append(mounts, map[string]any{"Type": kind, "Source": mount.Source, "Destination": mount.Target, "RW": true})
	}
	env := []any{}
	keys := make([]string, 0, len(container.Env))
	for key := range container.Env {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		env = append(env, key+"="+container.Env[key])
	}
	image := docker.Images[container.Image]
	command := []any{}
	for _, word := range container.Cmd {
		command = append(command, word)
	}
	if len(command) == 0 && image != nil {
		for _, word := range append(append([]string{}, image.Entry...), image.Cmd...) {
			command = append(command, word)
		}
	}
	health := map[string]any{}
	if container.Health != "" {
		health = map[string]any{"Status": container.Health}
	}
	state := map[string]any{"Status": container.State, "Running": container.State == "running", "Paused": false, "Restarting": container.State == "restarting", "OOMKilled": container.OOM, "Dead": false, "ExitCode": container.ExitCode, "Error": container.Error, "StartedAt": container.Started.UTC().Format(time.RFC3339Nano), "FinishedAt": container.Finished.UTC().Format(time.RFC3339Nano)}
	if len(health) > 0 {
		state["Health"] = health
	}
	ipAddress := ""
	if container.State == "running" {
		ipAddress = fmt.Sprintf("172.17.0.%d", 2+docker.index(container))
	}

	return map[string]any{
		"Id": container.ID, "Created": container.Created.UTC().Format(time.RFC3339Nano), "Path": firstWord(command), "Args": restWords(command), "State": state,
		"Image": "sha256:" + func() string {
			if image != nil {
				return image.ID
			}

			return ""
		}(), "Name": "/" + container.Name, "RestartCount": container.Restarts,
		"HostConfig": map[string]any{"Binds": binds, "PortBindings": bindings, "RestartPolicy": map[string]any{"Name": container.Restart}, "NetworkMode": container.Network, "Memory": container.MemoryMB * 1024 * 1024, "Privileged": false},
		"Mounts":     mounts,
		"Config": map[string]any{"Hostname": shortID(container.ID), "User": container.User, "Env": env, "Cmd": command, "Image": strings.TrimSuffix(container.Image, ":latest"), "ExposedPorts": exposed, "WorkingDir": func() string {
			if image != nil {
				return image.WorkDir
			}

			return ""
		}()},
		"NetworkSettings": map[string]any{"IPAddress": ipAddress, "Ports": bindings, "Networks": map[string]any{container.Network: map[string]any{"IPAddress": ipAddress}}},
	}
}

func firstWord(words []any) string {
	if len(words) == 0 {
		return ""
	}

	return fmt.Sprint(words[0])
}

func restWords(words []any) []any {
	if len(words) <= 1 {
		return []any{}
	}

	return words[1:]
}

func (docker *DockerState) index(container *DockerContainer) int {
	for index, other := range docker.Containers {
		if other == container {
			return index
		}
	}

	return 0
}

func (docker *DockerState) imageJSON(image *DockerImage) map[string]any {
	exposed := map[string]any{}
	for _, port := range image.Expose {
		exposed[fmt.Sprintf("%d/tcp", port)] = map[string]any{}
	}
	env := []any{}
	keys := make([]string, 0, len(image.Env))
	for key := range image.Env {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		env = append(env, key+"="+image.Env[key])
	}
	command := []any{}
	for _, word := range image.Cmd {
		command = append(command, word)
	}

	return map[string]any{"Id": "sha256:" + image.ID, "RepoTags": []any{image.Ref}, "Size": image.SizeMB * 1024 * 1024, "Config": map[string]any{"User": image.User, "Env": env, "Cmd": command, "ExposedPorts": exposed, "WorkingDir": image.WorkDir}}
}

func (docker *DockerState) cmdInspect(args []string) result {
	set, bad := parseFlags(args, map[string]string{"--format": "format", "-f": "format", "--type": "type"}, map[string]string{"-s": "size"})
	if bad != "" || len(set.rest) == 0 {
		return result{out: "\"docker inspect\" requires at least 1 argument.\n", status: 1}
	}
	items := []map[string]any{}
	out := strings.Builder{}
	status := 0
	for _, name := range set.rest {
		if container := docker.container(name); container != nil && set.value("type") != "image" {
			items = append(items, docker.containerJSON(container))
		} else if image := docker.image(name); image != nil && image.Local {
			items = append(items, docker.imageJSON(image))
		} else if volume := docker.Volumes[name]; volume != nil {
			items = append(items, map[string]any{"Name": volume.Name, "Driver": "local", "Mountpoint": "/var/lib/docker/volumes/" + volume.Name + "/_data"})
		} else if network := docker.Networks[name]; network != nil {
			items = append(items, map[string]any{"Name": network.Name, "Driver": "bridge", "IPAM": map[string]any{"Config": []any{map[string]any{"Subnet": network.Subnet}}}})
		} else {
			out.WriteString(fmt.Sprintf("Error: No such object: %s\n", name))
			status = 1
		}
	}
	if format := set.value("format"); format != "" {
		lines := strings.Builder{}
		for _, item := range items {
			lines.WriteString(formatTemplate(format, item) + "\n")
		}

		return result{out: lines.String() + out.String(), status: status}
	}
	if len(items) == 0 {
		return result{out: "[]\n" + out.String(), status: status}
	}
	encoded, _ := json.MarshalIndent(items, "", "    ")

	return result{out: string(encoded) + "\n" + out.String(), status: status}
}

func (docker *DockerState) cmdImages(args []string) result {
	set, _ := parseFlags(args, map[string]string{"--format": "format", "-f": "filter", "--filter": "filter"}, map[string]string{"-a": "all", "-q": "quiet", "--quiet": "quiet", "--no-trunc": "notrunc"})
	refs := []string{}
	for ref, image := range docker.Images {
		if image.Local {
			refs = append(refs, ref)
		}
	}
	sort.Strings(refs)
	if set.bools["quiet"] {
		out := strings.Builder{}
		for _, ref := range refs {
			out.WriteString(shortID(docker.Images[ref].ID) + "\n")
		}

		return result{out: out.String()}
	}
	rows := [][]string{{"REPOSITORY", "TAG", "IMAGE ID", "CREATED", "SIZE"}}
	for _, ref := range refs {
		image := docker.Images[ref]
		repository, tag, _ := strings.Cut(ref, ":")
		if cut := strings.LastIndex(ref, ":"); cut > 0 {
			repository, tag = ref[:cut], ref[cut+1:]
		}
		size := fmt.Sprintf("%dMB", image.SizeMB)
		if image.SizeMB >= 1000 {
			size = fmt.Sprintf("%.2fGB", float64(image.SizeMB)/1000)
		}
		rows = append(rows, []string{repository, tag, shortID(image.ID), strings.ToLower(humanSince(image.Created, docker.machine.Now)) + " ago", size})
	}
	if format := set.value("format"); format != "" {
		out := strings.Builder{}
		for _, ref := range refs[0:len(refs)] {
			image := docker.Images[ref]
			repository, tag := ref[:strings.LastIndex(ref, ":")], ref[strings.LastIndex(ref, ":")+1:]
			out.WriteString(formatTemplate(format, map[string]any{"Repository": repository, "Tag": tag, "ID": shortID(image.ID), "Size": fmt.Sprintf("%dMB", image.SizeMB)}) + "\n")
		}

		return result{out: out.String()}
	}

	return result{out: table(rows)}
}

func (docker *DockerState) cmdRmi(args []string) result {
	out := strings.Builder{}
	status := 0
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			continue
		}
		image := docker.image(arg)
		if image == nil || !image.Local {
			out.WriteString(fmt.Sprintf("Error response from daemon: No such image: %s\n", normalizeRef(arg)))
			status = 1
			continue
		}
		used := ""
		for _, container := range docker.Containers {
			if container.Image == image.Ref {
				used = container.ID
				break
			}
		}
		if used != "" {
			out.WriteString(fmt.Sprintf("Error response from daemon: conflict: unable to remove repository reference \"%s\" (must force) - container %s is using its referenced image %s\n", arg, shortID(used), shortID(image.ID)))
			status = 1
			continue
		}
		image.Local = false
		out.WriteString("Untagged: " + image.Ref + "\nDeleted: sha256:" + image.ID + "\n")
		delete(docker.Images, image.Ref)
	}

	return result{out: out.String(), status: status}
}

func (docker *DockerState) cmdTag(args []string) result {
	if len(args) != 2 {
		return result{out: "\"docker tag\" requires exactly 2 arguments.\n", status: 1}
	}
	source := docker.image(args[0])
	if source == nil || !source.Local {
		return result{out: fmt.Sprintf("Error response from daemon: No such image: %s\n", normalizeRef(args[0])), status: 1}
	}
	copied := *source
	copied.Ref = normalizeRef(args[1])
	docker.Images[copied.Ref] = &copied

	return result{}
}

func (docker *DockerState) cmdPort(args []string) result {
	if len(args) == 0 {
		return result{out: "\"docker port\" requires at least 1 argument.\n", status: 1}
	}
	container := docker.container(args[0])
	if container == nil {
		return result{out: fmt.Sprintf("Error response from daemon: No such container: %s\n", args[0]), status: 1}
	}
	out := strings.Builder{}
	for _, port := range container.Ports {
		if container.State == "running" {
			out.WriteString(fmt.Sprintf("%d/tcp -> %s:%d\n", port.Container, firstNonEmpty(port.Addr, "0.0.0.0"), port.Host))
		}
	}

	return result{out: out.String()}
}

func (docker *DockerState) cmdVolume(args []string) result {
	if len(args) == 0 {
		return result{out: "Usage:  docker volume COMMAND\n", status: 1}
	}
	switch args[0] {
	case "ls":
		names := []string{}
		for name := range docker.Volumes {
			names = append(names, name)
		}
		sort.Strings(names)
		rows := [][]string{{"DRIVER", "VOLUME NAME"}}
		for _, name := range names {
			rows = append(rows, []string{"local", name})
		}

		return result{out: table(rows)}
	case "create":
		if len(args) > 1 {
			docker.volumeFor(args[1])

			return result{out: args[1] + "\n"}
		}
	case "rm":
		out := strings.Builder{}
		for _, name := range args[1:] {
			if docker.Volumes[name] == nil {
				out.WriteString(fmt.Sprintf("Error response from daemon: get %s: no such volume\n", name))
				continue
			}
			inUse := ""
			for _, container := range docker.Containers {
				for _, mount := range container.Mounts {
					if mount.Volume && mount.Source == name {
						inUse = container.ID
					}
				}
			}
			if inUse != "" {
				out.WriteString(fmt.Sprintf("Error response from daemon: remove %s: volume is in use - [%s]\n", name, inUse))
				continue
			}
			delete(docker.Volumes, name)
			out.WriteString(name + "\n")
		}

		return result{out: out.String()}
	case "inspect":
		return docker.cmdInspect(args[1:])
	}

	return result{out: "Usage:  docker volume COMMAND\n", status: 1}
}

func (docker *DockerState) cmdNetwork(args []string) result {
	if len(args) == 0 {
		return result{out: "Usage:  docker network COMMAND\n", status: 1}
	}
	switch args[0] {
	case "ls":
		names := []string{}
		for name := range docker.Networks {
			names = append(names, name)
		}
		sort.Strings(names)
		rows := [][]string{{"NETWORK ID", "NAME", "DRIVER", "SCOPE"}}
		for _, name := range names {
			driver := "bridge"
			if name == "host" || name == "none" {
				driver = "null"
				if name == "host" {
					driver = "host"
				}
			}
			rows = append(rows, []string{shortID(hash(name + strconv.FormatInt(docker.machine.Seed, 10))), name, driver, "local"})
		}

		return result{out: table(rows)}
	case "create":
		if len(args) > 1 {
			docker.Networks[args[len(args)-1]] = &DockerNetwork{Name: args[len(args)-1], Subnet: fmt.Sprintf("172.%d.0.0/16", 18+len(docker.Networks))}

			return result{out: hash(args[len(args)-1]) + "\n"}
		}
	case "inspect":
		return docker.cmdInspect(args[1:])
	case "rm":
		for _, name := range args[1:] {
			delete(docker.Networks, name)
		}

		return result{out: strings.Join(args[1:], "\n") + "\n"}
	}

	return result{out: "Usage:  docker network COMMAND\n", status: 1}
}

func (docker *DockerState) cmdPrune(args []string, imagesOnly bool) result {
	out := strings.Builder{}
	removed := 0
	if !imagesOnly {
		out.WriteString("Deleted Containers:\n")
		for _, container := range append([]*DockerContainer{}, docker.Containers...) {
			if container.State == "exited" || container.State == "created" {
				out.WriteString(container.ID + "\n")
				docker.removeContainer(container)
				removed++
			}
		}
	}

	return result{out: out.String() + fmt.Sprintf("\nTotal reclaimed space: %dB\n", removed*1024)}
}

func (docker *DockerState) cmdDF() result {
	rows := [][]string{{"TYPE", "TOTAL", "ACTIVE", "SIZE", "RECLAIMABLE"}}
	rows = append(rows, []string{"Images", strconv.Itoa(docker.localImages()), strconv.Itoa(docker.localImages()), "1.2GB", "0B (0%)"})

	return result{out: table(rows)}
}
