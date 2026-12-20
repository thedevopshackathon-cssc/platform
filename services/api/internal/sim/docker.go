package sim

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The Docker engine of the simulator. It models what a beginner sees: images, containers that start and stop for reasons,
// published ports, mounts and their permissions, volumes, networks and restart policies. Nothing here runs real programs.
// Each image carries small "program" files. A line near the top of such a file, "# sim: key=value; key=value", says what the
// program does when it starts (needs these variables, listens on this port, writes to this folder, connects to a database).
// That keeps every container's fate a plain consequence of how it was started.

// DockerImage is one image, local or still in the registry.
type DockerImage struct {
	Ref     string
	ID      string
	SizeMB  int
	Local   bool
	User    string
	WorkDir string
	Env     map[string]string
	Cmd     []string
	Entry   []string
	Expose  []int
	Files   map[string]string
	Created time.Time
}

// PortMap is one published port.
type PortMap struct {
	Host      int
	Container int
	Addr      string
}

// DockerMount is one folder or volume attached to a container.
type DockerMount struct {
	Source string
	Target string
	Volume bool
}

// DockerContainer is one container.
type DockerContainer struct {
	ID         string
	Name       string
	Image      string
	Cmd        []string
	Env        map[string]string
	Ports      []PortMap
	Mounts     []DockerMount
	Restart    string
	User       string
	Network    string
	Aliases    []string
	State      string // created, running, exited, restarting
	ExitCode   int
	OOM        bool
	Error      string
	Created    time.Time
	Started    time.Time
	Finished   time.Time
	Restarts   int
	Logs       []string
	MemoryMB   int
	Project    string
	Service    string
	Health     string // empty when there is no health check
	HealthCmd  string
	ReadyAt    time.Time
	Listens    int
	Banner     string
	ReadyAfter int
	Auth       [2]string
	proxy      *Proc
	// StoppedByUser is set when someone ran docker stop or kill: a restart policy does not undo that.
	StoppedByUser bool
	// ImageID is the image the container was started from, so a rebuild under the same tag can be told apart.
	ImageID string
	// ConfigHash is what compose uses to tell whether a service changed since its container was made.
	ConfigHash string
}

// DockerNetwork is a user defined or default network.
type DockerNetwork struct {
	Name   string
	Subnet string
}

// DockerVolume is a named volume.
type DockerVolume struct {
	Name  string
	Files map[string]string
}

// DockerState is the engine.
type DockerState struct {
	Images     map[string]*DockerImage
	Containers []*DockerContainer
	Networks   map[string]*DockerNetwork
	Volumes    map[string]*DockerVolume
	counter    int
	machine    *Machine
}

// simLine matches the "# sim: ..." line of a program file.
var simLine = regexp.MustCompile(`(?m)^(?:#|//)\s*sim:\s*(.*)$`)

// programOf reads the behaviour keys of a program file.
func programOf(content string) map[string]string {
	keys := map[string]string{}
	match := simLine.FindStringSubmatch(content)
	if match == nil {
		return keys
	}
	for _, pair := range strings.Split(match[1], ";") {
		name, value, found := strings.Cut(strings.TrimSpace(pair), "=")
		if found {
			keys[strings.TrimSpace(name)] = strings.TrimSpace(value)
		}
	}

	return keys
}

func newDockerState(machine *Machine) *DockerState {
	return &DockerState{
		Images:   map[string]*DockerImage{},
		Networks: map[string]*DockerNetwork{"bridge": {Name: "bridge", Subnet: "172.17.0.0/16"}, "host": {Name: "host"}, "none": {Name: "none"}},
		Volumes:  map[string]*DockerVolume{},
		machine:  machine,
	}
}

// fakeID makes a stable 64 character id from a seed word.
func (docker *DockerState) fakeID(word string) string {
	docker.counter++
	sum := hash(fmt.Sprintf("%s|%d|%d", word, docker.counter, docker.machine.Seed))
	for len(sum) < 64 {
		sum += hash(sum)
	}

	return sum[:64]
}

func shortID(id string) string { return id[:12] }

// normalizeRef adds :latest when a reference has no tag.
func normalizeRef(ref string) string {
	last := ref[strings.LastIndex(ref, "/")+1:]
	if !strings.Contains(last, ":") {
		return ref + ":latest"
	}

	return ref
}

func (docker *DockerState) image(ref string) *DockerImage {
	return docker.Images[normalizeRef(ref)]
}

func (docker *DockerState) container(name string) *DockerContainer {
	name = strings.TrimPrefix(name, "/")
	for _, container := range docker.Containers {
		if container.Name == name {
			return container
		}
	}
	if len(name) >= 3 {
		for _, container := range docker.Containers {
			if strings.HasPrefix(container.ID, name) {
				return container
			}
		}
	}

	return nil
}

func (docker *DockerState) removeContainer(target *DockerContainer) {
	docker.releasePorts(target)
	kept := docker.Containers[:0]
	for _, container := range docker.Containers {
		if container != target {
			kept = append(kept, container)
		}
	}
	docker.Containers = kept
}

// releasePorts frees the host ports a container was publishing.
func (docker *DockerState) releasePorts(container *DockerContainer) {
	if container.proxy != nil {
		docker.machine.removeProc(container.proxy)
		container.proxy = nil
	}
}

// bindPorts takes the host ports for a running container, or says why it cannot.
func (docker *DockerState) bindPorts(container *DockerContainer) error {
	listens := []Listen{}
	for _, port := range container.Ports {
		addr := port.Addr
		if addr == "" {
			addr = "0.0.0.0"
		}
		if holder := docker.machine.portHolder(Listen{Addr: addr, Port: port.Host}, ""); holder != nil {
			if holder.Name == "docker-proxy" {
				return fmt.Errorf("driver failed programming external connectivity on endpoint %s (%s): Bind for %s:%d failed: port is already allocated", container.Name, shortID(docker.fakeID(container.Name)), addr, port.Host)
			}

			return fmt.Errorf("driver failed programming external connectivity on endpoint %s (%s): listen tcp4 %s:%d: bind: address already in use", container.Name, shortID(docker.fakeID(container.Name)), addr, port.Host)
		}
		listens = append(listens, Listen{Addr: addr, Port: port.Host})
	}
	if len(listens) > 0 {
		container.proxy = docker.machine.spawn(&Proc{Name: "docker-proxy", Cmdline: fmt.Sprintf("/usr/bin/docker-proxy -proto tcp -host-port %d -container-port %d", container.Ports[0].Host, container.Ports[0].Container), User: "root", Listens: listens, Unit: "docker", ContainerName: container.Name})
	}

	return nil
}

// unitless names helper for the process list: docker-proxy belongs to the docker service.
func (container *DockerContainer) log(line string) {
	container.Logs = append(container.Logs, line)
}

// uidOf is the user id a container user name stands for. Names other than root run as 1000.
func uidOfContainerUser(user string) int {
	user = strings.TrimSpace(user)
	if user == "" || user == "root" || user == "0" {
		return 0
	}
	if number, err := strconv.Atoi(user); err == nil {
		return number
	}

	return 1000
}

// hostWritable says whether a container user may write to a host folder that is mounted into it.
func (docker *DockerState) hostWritable(path string, uid int) bool {
	if uid == 0 {
		return true
	}
	node := docker.machine.FS.Get(path)
	if node == nil {
		return false
	}
	ownerUID := -1
	if owner := docker.machine.FindUser(node.Owner); owner != nil {
		ownerUID = owner.UID
	} else if number, err := strconv.Atoi(node.Owner); err == nil {
		ownerUID = number
	}
	if ownerUID == uid && node.Mode&0o200 != 0 {
		return true
	}

	return node.Mode&0o002 != 0
}

// mountFor finds the mount that covers a path inside a container.
func (container *DockerContainer) mountFor(path string) *DockerMount {
	var best *DockerMount
	for index := range container.Mounts {
		mount := &container.Mounts[index]
		if path == mount.Target || strings.HasPrefix(path, strings.TrimSuffix(mount.Target, "/")+"/") {
			if best == nil || len(mount.Target) > len(best.Target) {
				best = mount
			}
		}
	}

	return best
}

// findProgram locates the program file a command would run, and the arguments after it.
func (docker *DockerState) findProgram(image *DockerImage, cmd []string, workdir string) (string, string, bool) {
	if len(cmd) == 0 {
		return "", "", false
	}
	candidates := []string{}
	name := cmd[0]
	interpreters := map[string]bool{"python": true, "python3": true, "node": true, "sh": true, "bash": true, "ruby": true, "java": true}
	if interpreters[name] && len(cmd) > 1 {
		script := cmd[1]
		for index := 1; index < len(cmd); index++ {
			if !strings.HasPrefix(cmd[index], "-") {
				script = cmd[index]
				break
			}
		}
		if strings.HasPrefix(script, "/") {
			candidates = append(candidates, script)
		} else {
			candidates = append(candidates, strings.TrimSuffix(workdir, "/")+"/"+strings.TrimPrefix(script, "./"))
		}
	} else if strings.HasPrefix(name, "/") {
		candidates = append(candidates, name)
	} else {
		candidates = append(candidates, "/usr/local/bin/"+name, "/usr/bin/"+name, "/bin/"+name, strings.TrimSuffix(workdir, "/")+"/"+strings.TrimPrefix(name, "./"))
	}
	for _, path := range candidates {
		if content, found := image.Files[path]; found {
			return path, content, true
		}
	}

	return candidates[0], "", false
}

// defaultPrograms are the tools every image has, such as sleep and nginx, which need no program file.
func builtinProgram(cmd []string) (map[string]string, bool) {
	switch cmd[0] {
	case "sleep", "tail", "cat":
		return map[string]string{"forever": "1"}, true
	case "true", "echo", "ls", "date", "env", "printenv", "hostname", "whoami", "false":
		return map[string]string{"oneshot": "1"}, true
	}

	return nil, false
}

// run starts (or restarts) a container: it works out what the main program does and records the result.
func (docker *DockerState) run(container *DockerContainer) {
	machine := docker.machine
	image := docker.Images[container.Image]
	container.Error = ""
	container.OOM = false
	container.StoppedByUser = false
	container.ImageID = image0ID(docker, container)
	container.Started = machine.Now
	container.State = "running"
	container.ExitCode = 0
	container.Listens, container.Banner, container.ReadyAfter, container.Health = 0, "", 0, ""
	container.Auth = [2]string{}
	if image == nil {
		container.State, container.ExitCode = "exited", 1
		return
	}
	command := container.Cmd
	if len(command) == 0 {
		command = append(append([]string{}, image.Entry...), image.Cmd...)
	}
	workdir := image.WorkDir
	if workdir == "" {
		workdir = "/"
	}
	fail := func(code int, line string) {
		container.log(line)
		container.State, container.ExitCode = "exited", code
		container.Finished = machine.Now
		docker.releasePorts(container)
	}
	if len(command) == 0 {
		fail(0, "")
		container.Logs = nil
		return
	}

	// The main program: a built in tool, nginx, or a program file in the image.
	keys, builtin := builtinProgram(command)
	if command[0] == "nginx" {
		if !strings.Contains(strings.Join(command, " "), "daemon off") {
			// nginx forks into the background and the container's main process ends at once.
			container.State, container.ExitCode, container.Finished = "exited", 0, machine.Now
			return
		}
		keys, builtin = map[string]string{"listens": "80", "banner_file": "/usr/share/nginx/html/index.html"}, true
	}
	if !builtin {
		path, content, found := docker.findProgram(image, command, workdir)
		if !found {
			if command[0] == "python" || command[0] == "python3" {
				fail(2, fmt.Sprintf("python: can't open file '%s': [Errno 2] No such file or directory", path))
				return
			}
			if command[0] == "node" {
				fail(1, fmt.Sprintf("Error: Cannot find module '%s'", path))
				return
			}
			if command[0] == "sh" || command[0] == "bash" {
				fail(127, fmt.Sprintf("%s: 0: cannot open %s: No such file", command[0], path))
				return
			}
			container.State, container.ExitCode, container.Finished = "created", 127, machine.Now
			container.Error = fmt.Sprintf("failed to create task for container: failed to create shim task: OCI runtime create failed: runc create failed: unable to start container process: exec: \"%s\": executable file not found in $PATH: unknown", command[0])
			return
		}
		keys = programOf(content)
	}

	if keys["oneshot"] != "" {
		switch command[0] {
		case "echo":
			container.log(strings.Join(command[1:], " "))
		case "false":
			container.ExitCode = 1
		case "date":
			container.log(machine.Now.Format("Mon Jan _2 15:04:05 MST 2006"))
		case "hostname":
			container.log(shortID(container.ID))
		case "whoami":
			container.log(map[bool]string{true: "root", false: "app"}[uidOfContainerUser(container.User) == 0])
		}
		container.State, container.Finished = "exited", machine.Now
		return
	}
	if keys["forever"] != "" {
		return
	}

	// Required environment variables.
	if names := keys["needs_env"]; names != "" {
		for _, name := range strings.Split(names, ",") {
			name = strings.TrimSpace(name)
			if container.Env[name] == "" {
				message := keys["needs_msg"]
				if message == "" {
					message = "Error: environment variable %s is not set"
				}
				fail(1, fmt.Sprintf(strings.ReplaceAll(message, "|", "\n"), name))
				return
			}
		}
	}

	// A folder the program writes to, and whether this container's user is allowed to.
	if folder := keys["writes"]; folder != "" {
		if mount := container.mountFor(folder); mount != nil && !mount.Volume {
			if need := atoi(keys["needs_free_mb"]); need > 0 && docker.hostFreeMB(mount.Source) < need {
				fail(1, fmt.Sprintf("OSError: [Errno 28] No space left on device: '%s/%s'", strings.TrimSuffix(folder, "/"), firstNonEmpty(keys["writes_file"], "data.db")))
				return
			}
			if !docker.hostWritable(mount.Source, uidOfContainerUser(container.User)) {
				fail(1, fmt.Sprintf("PermissionError: [Errno 13] Permission denied: '%s/%s'", strings.TrimSuffix(folder, "/"), firstNonEmpty(keys["writes_file"], "data.db")))
				return
			}
		}
		if mount := container.mountFor(folder); mount != nil && mount.Volume {
			volume := docker.volumeFor(mount.Source)
			file := firstNonEmpty(keys["writes_file"], "data.db")
			if keys["init_logs"] != "" {
				if _, existed := volume.Files[file]; existed {
					container.log("PostgreSQL Database directory appears to contain a database; Skipping initialization")
				} else {
					container.log("The files belonging to this database system will be owned by user \"postgres\". Initializing a new database")
				}
			}
			volume.Files[file] = "saved by " + container.Name
		}
	}

	// Another service this program connects to.
	if spec := keys["connects"]; spec != "" {
		if err := docker.connect(container, spec); err != "" {
			fail(1, err)
			return
		}
	}

	container.Listens = atoi(keys["listens"])
	container.ReadyAfter = atoi(keys["ready_after"])
	container.ReadyAt = machine.Now.Add(time.Duration(container.ReadyAfter) * time.Second)
	container.Banner = strings.ReplaceAll(keys["banner"], "\\n", "\n")
	if file := keys["banner_file"]; file != "" {
		container.Banner = image.Files[file]
	}
	if pair := keys["auth"]; pair != "" {
		user, secret, _ := strings.Cut(pair, ":")
		container.Auth = [2]string{container.Env[user], container.Env[secret]}
	}
	if memory := atoi(keys["mem_mb"]); memory > 0 && container.MemoryMB > 0 && container.MemoryMB < memory {
		container.OOM = true
		fail(137, "")
		container.Logs = nil
		return
	}
	for _, line := range strings.Split(strings.ReplaceAll(keys["log"], "\\n", "\n"), "\n") {
		if line != "" {
			container.log(line)
		}
	}
	if container.HealthCmd != "" {
		container.Health = "starting"
	}

	// Published ports are taken at start.
	if err := docker.bindPorts(container); err != nil {
		container.State, container.ExitCode, container.Error = "created", 0, err.Error()
		container.Logs = nil
		return
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}

	return ""
}

// connect checks the connection a program makes. The spec is HOSTVAR:PORT:USERVAR:PASSVAR.
func (docker *DockerState) connect(container *DockerContainer, spec string) string {
	parts := strings.Split(spec, ":")
	if len(parts) < 2 {
		return ""
	}
	host := container.Env[parts[0]]
	port := atoi(parts[1])
	user, secret := "", ""
	if len(parts) >= 4 {
		user, secret = container.Env[parts[2]], container.Env[parts[3]]
	}
	if host == "" {
		return fmt.Sprintf("Error: environment variable %s is not set", parts[0])
	}
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return fmt.Sprintf("Error: could not connect to database at %s:%d: connection refused (is the database running in this container?)", host, port)
	}
	target := docker.resolveFrom(container, host)
	if target == nil {
		return fmt.Sprintf("Error: could not translate host name \"%s\" to address: Name or service not known", host)
	}
	if target.State != "running" || target.Listens != port || docker.machine.Now.Before(target.ReadyAt) {
		return fmt.Sprintf("Error: could not connect to database at %s:%d: connection refused", host, port)
	}
	if target.Auth[0] != "" && (user != target.Auth[0] || secret != target.Auth[1]) {
		return fmt.Sprintf("Error: password authentication failed for user \"%s\"", user)
	}
	container.log(fmt.Sprintf("Connected to the database at %s:%d", host, port))

	return ""
}

// resolveFrom finds a container by name or alias on a network the caller is on.
func (docker *DockerState) resolveFrom(caller *DockerContainer, name string) *DockerContainer {
	for _, other := range docker.Containers {
		if other == caller || other.Network != caller.Network || caller.Network == "bridge" && other.Network == "bridge" && name != other.Name && !contains(other.Aliases, name) {
			continue
		}
		if caller.Network == "bridge" {
			// The default bridge has no name lookup at all.
			continue
		}
		if other.Name == name || contains(other.Aliases, name) {
			return other
		}
	}

	return nil
}

func contains(list []string, word string) bool {
	for _, item := range list {
		if item == word {
			return true
		}
	}

	return false
}

func (docker *DockerState) volumeFor(name string) *DockerVolume {
	volume := docker.Volumes[name]
	if volume == nil {
		volume = &DockerVolume{Name: name, Files: map[string]string{}}
		docker.Volumes[name] = volume
	}

	return volume
}

// tick advances restarts and health checks. It is called once per virtual second.
func (docker *DockerState) tick() {
	machine := docker.machine
	for _, container := range docker.Containers {
		switch container.State {
		case "exited":
			// A program that fails is started again when the policy says so. Stopping by hand is final.
			policy := container.Restart == "always" || container.Restart == "unless-stopped" || container.Restart == "on-failure"
			if policy && container.ExitCode != 0 && !container.StoppedByUser {
				container.State = "restarting"
			}
		case "restarting":
			if !machine.Now.Before(container.Finished.Add(3 * time.Second)) {
				container.Restarts++
				docker.run(container)
			}
		case "running":
			if container.HealthCmd != "" && !machine.Now.Before(container.ReadyAt) && container.Health == "starting" {
				container.Health = "healthy"
			}
		}
	}
}

// sortedContainers returns containers newest first, as docker ps lists them.
func (docker *DockerState) sortedContainers() []*DockerContainer {
	list := append([]*DockerContainer{}, docker.Containers...)
	sort.SliceStable(list, func(left int, right int) bool { return list[left].Created.After(list[right].Created) })

	return list
}

// humanSince is docker's wording for an age, such as "3 minutes ago".
func humanSince(then time.Time, now time.Time) string {
	seconds := int(now.Sub(then).Seconds())
	switch {
	case seconds < 2:
		return "Less than a second"
	case seconds < 60:
		return fmt.Sprintf("%d seconds", seconds)
	case seconds < 120:
		return "About a minute"
	case seconds < 3600:
		return fmt.Sprintf("%d minutes", seconds/60)
	case seconds < 7200:
		return "About an hour"
	case seconds < 172800:
		return fmt.Sprintf("%d hours", seconds/3600)
	}

	return fmt.Sprintf("%d days", seconds/86400)
}

// status is the STATUS column of docker ps.
func (docker *DockerState) status(container *DockerContainer) string {
	now := docker.machine.Now
	switch container.State {
	case "running":
		text := "Up " + strings.ToLower(humanSince(container.Started, now))
		if container.Health != "" {
			text += " (" + map[string]string{"starting": "health: starting", "healthy": "healthy", "unhealthy": "unhealthy"}[container.Health] + ")"
		}

		return strings.Replace(text, "up less than a second", "Up Less than a second", 1)
	case "restarting":
		return fmt.Sprintf("Restarting (%d) %s ago", container.ExitCode, strings.ToLower(humanSince(container.Finished, now)))
	case "exited":
		return fmt.Sprintf("Exited (%d) %s ago", container.ExitCode, strings.ToLower(humanSince(container.Finished, now)))
	}

	return "Created"
}

// portsColumn is the PORTS column.
func portsColumn(container *DockerContainer) string {
	if container.State != "running" {
		return ""
	}
	parts := []string{}
	for _, port := range container.Ports {
		addr := firstNonEmpty(port.Addr, "0.0.0.0")
		parts = append(parts, fmt.Sprintf("%s:%d->%d/tcp", addr, port.Host, port.Container))
		if addr == "0.0.0.0" {
			parts = append(parts, fmt.Sprintf(":::%d->%d/tcp", port.Host, port.Container))
		}
	}

	return strings.Join(parts, ", ")
}

// serve answers a request to a port a container publishes. ok is false when nothing listens there.
func (docker *DockerState) serve(hostPort int) (httpResult, bool) {
	for _, container := range docker.Containers {
		for _, port := range container.Ports {
			if port.Host != hostPort || container.State != "running" {
				continue
			}
			if container.Listens != port.Container || docker.machine.Now.Before(container.ReadyAt) {
				return httpResult{ConnErr: "Connection reset by peer"}, true
			}
			if container.Banner == "" {
				return httpResult{Code: 200, Body: ""}, true
			}

			return httpResult{Code: 200, Body: container.Banner + "\n"}, true
		}
	}

	return httpResult{}, false
}

// isNumber says whether a word is only digits, such as a user id given to chown.
func isNumber(word string) bool {
	if word == "" {
		return false
	}
	for _, character := range word {
		if character < '0' || character > '9' {
			return false
		}
	}

	return true
}

// image0ID is the id of the image a container is about to run, empty when the image is gone.
func image0ID(docker *DockerState, container *DockerContainer) string {
	if image := docker.Images[container.Image]; image != nil {
		return image.ID
	}

	return ""
}

// hostFreeMB is the free space, in megabytes, of the filesystem that holds a folder of the machine.
func (docker *DockerState) hostFreeMB(folder string) int {
	machine := docker.machine
	mount := machine.FS.mountFor(folder + "/x")
	if mount == nil {
		return 1 << 20
	}
	usedKB, _ := machine.FS.usage(mount)

	return (mount.CapKB - usedKB - machine.heldKB(mount)) / 1024
}
