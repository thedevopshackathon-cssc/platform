package sim

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

// docker exec: a very small shell inside the container, enough for the questions beginners ask it.
func (docker *DockerState) cmdExec(args []string) result {
	set, bad := parseFlags(args, map[string]string{"-u": "user", "--user": "user", "-e": "env", "--env": "env", "-w": "workdir", "--workdir": "workdir"}, map[string]string{"-i": "i", "-t": "t", "-d": "d", "--detach": "d", "--privileged": "p"})
	if bad != "" || len(set.rest) < 2 {
		return result{out: "\"docker exec\" requires at least 2 arguments.\nSee 'docker exec --help'.\n\nUsage:  docker exec [OPTIONS] CONTAINER COMMAND [ARG...]\n", status: 1}
	}
	container := docker.container(set.rest[0])
	if container == nil {
		return result{out: fmt.Sprintf("Error response from daemon: No such container: %s\n", set.rest[0]), status: 1}
	}
	if container.State != "running" {
		return result{out: fmt.Sprintf("Error response from daemon: container %s is not running\n", container.ID), status: 1}
	}
	user := firstNonEmpty(set.value("user"), container.User)

	return docker.inContainer(container, user, strings.Join(set.rest[1:], " "))
}

// inContainer runs one line the way the container's shell would, for a handful of commands.
func (docker *DockerState) inContainer(container *DockerContainer, user string, line string) result {
	out := strings.Builder{}
	status := 0
	words := strings.Fields(line)
	if len(words) >= 3 && (words[0] == "sh" || words[0] == "bash") && words[1] == "-c" {
		line = strings.Trim(strings.Join(words[2:], " "), "\"'")
	}
	for _, piece := range regexp.MustCompile(`\s*(?:&&|;)\s*`).Split(line, -1) {
		piece = strings.TrimSpace(piece)
		if piece == "" {
			continue
		}
		step := docker.containerCommand(container, user, strings.Fields(piece))
		out.WriteString(step.out)
		status = step.status
		if status != 0 {
			break
		}
	}

	return result{out: out.String(), status: status}
}

func (docker *DockerState) containerCommand(container *DockerContainer, user string, words []string) result {
	image := docker.Images[container.Image]
	uid := uidOfContainerUser(user)
	switch words[0] {
	case "env", "printenv":
		if len(words) > 1 {
			if value, found := container.Env[words[1]]; found {
				return result{out: value + "\n"}
			}

			return result{status: 1}
		}
		out := strings.Builder{}
		out.WriteString("PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin\nHOSTNAME=" + shortID(container.ID) + "\n")
		keys := []string{}
		for key := range container.Env {
			keys = append(keys, key)
		}
		sortStrings(keys)
		for _, key := range keys {
			out.WriteString(key + "=" + container.Env[key] + "\n")
		}

		return result{out: out.String()}
	case "whoami":
		if uid == 0 {
			return result{out: "root\n"}
		}

		return result{out: "app\n"}
	case "id":
		if uid == 0 {
			return result{out: "uid=0(root) gid=0(root) groups=0(root)\n"}
		}

		return result{out: fmt.Sprintf("uid=%d(app) gid=%d(app) groups=%d(app)\n", uid, uid, uid)}
	case "pwd":
		return result{out: firstNonEmpty(image.WorkDir, "/") + "\n"}
	case "hostname":
		return result{out: shortID(container.ID) + "\n"}
	case "ls":
		target := firstNonEmpty(image.WorkDir, "/")
		for _, word := range words[1:] {
			if !strings.HasPrefix(word, "-") {
				target = word
			}
		}
		names := map[string]bool{}
		prefix := strings.TrimSuffix(target, "/") + "/"
		for file := range image.Files {
			if strings.HasPrefix(file, prefix) {
				names[strings.Split(strings.TrimPrefix(file, prefix), "/")[0]] = true
			}
		}
		for _, mount := range container.Mounts {
			if mount.Target == target {
				if mount.Volume {
					for name := range docker.volumeFor(mount.Source).Files {
						names[name] = true
					}
				} else {
					for _, child := range docker.machine.FS.Children(mount.Source) {
						names[path.Base(child)] = true
					}
				}
			} else if strings.HasPrefix(mount.Target, prefix) {
				names[strings.Split(strings.TrimPrefix(mount.Target, prefix), "/")[0]] = true
			}
		}
		if len(names) == 0 {
			if _, ok := image.Files[target]; ok {
				return result{out: target + "\n"}
			}
			return result{out: fmt.Sprintf("ls: cannot access '%s': No such file or directory\n", target), status: 2}
		}
		list := []string{}
		for name := range names {
			list = append(list, name)
		}
		sortStrings(list)

		return result{out: strings.Join(list, "  ") + "\n"}
	case "cat":
		if len(words) < 2 {
			return result{}
		}
		file := words[1]
		if !strings.HasPrefix(file, "/") {
			file = strings.TrimSuffix(firstNonEmpty(image.WorkDir, "/"), "/") + "/" + file
		}
		if content, found := image.Files[file]; found {
			return result{out: strings.TrimSuffix(content, "\n") + "\n"}
		}
		if mount := container.mountFor(file); mount != nil {
			if mount.Volume {
				if content, found := docker.volumeFor(mount.Source).Files[strings.TrimPrefix(file, mount.Target+"/")]; found {
					return result{out: content + "\n"}
				}
			} else if content, found := docker.machine.ReadFile(mount.Source + strings.TrimPrefix(file, mount.Target)); found {
				return result{out: content}
			}
		}

		return result{out: fmt.Sprintf("cat: %s: No such file or directory\n", words[1]), status: 1}
	case "touch", "mkdir":
		if len(words) < 2 {
			return result{status: 1}
		}
		if mount := container.mountFor(words[len(words)-1]); mount != nil && !mount.Volume && !docker.hostWritable(mount.Source, uid) {
			return result{out: fmt.Sprintf("%s: cannot %s '%s': Permission denied\n", words[0], map[string]string{"touch": "touch", "mkdir": "create directory"}[words[0]], words[len(words)-1]), status: 1}
		}

		return result{}
	case "echo":
		return result{out: strings.Join(words[1:], " ") + "\n"}
	case "ps":
		return result{out: "PID   USER     TIME  COMMAND\n    1 " + map[bool]string{true: "root", false: "app"}[uid == 0] + "      0:00 " + strings.Join(append(append([]string{}, image.Entry...), image.Cmd...), " ") + "\n"}
	case "getent", "nslookup", "ping", "host":
		name := words[len(words)-1]
		if target := docker.resolveFrom(container, name); target != nil {
			ip := fmt.Sprintf("172.18.0.%d", 2+docker.index(target))
			if words[0] == "getent" {
				return result{out: fmt.Sprintf("%s      %s\n", ip, name)}
			}
			if words[0] == "ping" {
				return result{out: fmt.Sprintf("PING %s (%s): 56 data bytes\n64 bytes from %s: seq=0 ttl=64 time=0.1 ms\n", name, ip, ip)}
			}

			return result{out: fmt.Sprintf("Name:   %s\nAddress: %s\n", name, ip)}
		}
		if name == "localhost" {
			return result{out: "127.0.0.1       localhost\n"}
		}

		return result{out: fmt.Sprintf("%s: Name or service not known\n", name), status: 1}
	case "curl", "wget":
		target := words[len(words)-1]
		match := urlPattern.FindStringSubmatch(target)
		if match == nil {
			return result{status: 2}
		}
		port := 80
		if match[2] != "" {
			port = atoi(match[2])
		}
		host := match[1]
		if host == "localhost" || host == "127.0.0.1" {
			if container.Listens == port {
				return result{out: container.Banner + "\n"}
			}

			return result{out: fmt.Sprintf("curl: (7) Failed to connect to %s port %d after 0 ms: Connection refused\n", host, port), status: 7}
		}
		if other := docker.resolveFrom(container, host); other != nil && other.State == "running" && other.Listens == port {
			return result{out: other.Banner + "\n"}
		}
		if docker.resolveFrom(container, host) == nil {
			return result{out: fmt.Sprintf("curl: (6) Could not resolve host: %s\n", host), status: 6}
		}

		return result{out: fmt.Sprintf("curl: (7) Failed to connect to %s port %d after 1 ms: Connection refused\n", host, port), status: 7}
	case "nc":
		host, port := "", 0
		for _, word := range words[1:] {
			if strings.HasPrefix(word, "-") {
				continue
			}
			if host == "" {
				host = word
			} else {
				port = atoi(word)
			}
		}
		other := docker.resolveFrom(container, host)
		if other != nil && other.State == "running" && other.Listens == port {
			return result{out: fmt.Sprintf("Connection to %s %d port [tcp/*] succeeded!\n", host, port)}
		}
		if other == nil {
			return result{out: fmt.Sprintf("nc: bad address '%s'\n", host), status: 1}
		}

		return result{out: fmt.Sprintf("nc: connect to %s port %d (tcp) failed: Connection refused\n", host, port), status: 1}
	}

	return result{out: fmt.Sprintf("OCI runtime exec failed: exec failed: unable to start container process: exec: \"%s\": executable file not found in $PATH: unknown\n", words[0]), status: 126}
}

func sortStrings(list []string) {
	for left := 1; left < len(list); left++ {
		for right := left; right > 0 && list[right] < list[right-1]; right-- {
			list[right], list[right-1] = list[right-1], list[right]
		}
	}
}

// ---- docker build ---------------------------------------------------------------------------------------------

type buildInstruction struct {
	Line int
	Op   string
	Text string
	Raw  string
}

// parseDockerfile joins continued lines and drops comments.
func parseDockerfile(content string) []buildInstruction {
	list := []buildInstruction{}
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	for index := 0; index < len(lines); index++ {
		line := strings.TrimSpace(lines[index])
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		start := index + 1
		raw := line
		for strings.HasSuffix(line, "\\") && index+1 < len(lines) {
			index++
			line = strings.TrimSuffix(line, "\\") + " " + strings.TrimSpace(lines[index])
		}
		op, text, _ := strings.Cut(line, " ")
		list = append(list, buildInstruction{Line: start, Op: strings.ToUpper(op), Text: strings.TrimSpace(text), Raw: raw})
	}

	return list
}

// ignored says whether a .dockerignore pattern list hides a path (relative to the context).
func ignored(patterns []string, relative string) bool {
	hidden := false
	for _, pattern := range patterns {
		negate := strings.HasPrefix(pattern, "!")
		pattern = strings.TrimPrefix(pattern, "!")
		pattern = strings.TrimSuffix(strings.TrimPrefix(pattern, "/"), "/")
		if pattern == "" {
			continue
		}
		matched := false
		for _, candidate := range []string{relative, path.Base(relative)} {
			if ok, _ := path.Match(pattern, candidate); ok {
				matched = true
			}
		}
		if strings.HasPrefix(relative, pattern+"/") {
			matched = true
		}
		if strings.HasPrefix(pattern, "**/") {
			if ok, _ := path.Match(strings.TrimPrefix(pattern, "**/"), path.Base(relative)); ok {
				matched = true
			}
		}
		if matched {
			hidden = !negate
		}
	}

	return hidden
}

func jsonWords(text string) []string {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "[") {
		return []string{"/bin/sh", "-c", text}
	}
	words := []string{}
	for _, match := range regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`).FindAllStringSubmatch(text, -1) {
		words = append(words, match[1])
	}

	return words
}

func (docker *DockerState) cmdBuild(c *cmd, args []string) result {
	machine := docker.machine
	set, bad := parseFlags(args, map[string]string{"-t": "tag", "--tag": "tag", "-f": "file", "--file": "file", "--build-arg": "arg", "--target": "target", "--platform": "platform", "--progress": "progress"}, map[string]string{"--no-cache": "nocache", "--pull": "pull", "-q": "quiet", "--quiet": "quiet", "--rm": "rm"})
	if bad != "" {
		return result{out: bad + "\n", status: 125}
	}
	if len(set.rest) != 1 {
		return result{out: "\"docker build\" requires exactly 1 argument.\nSee 'docker build --help'.\n\nUsage:  docker build [OPTIONS] PATH | URL | -\n", status: 1}
	}
	context := Clean(c.shell.cwd, set.rest[0])
	dockerfilePath := context + "/Dockerfile"
	if file := set.value("file"); file != "" {
		dockerfilePath = Clean(c.shell.cwd, file)
	}
	if node := machine.FS.Get(context); node == nil || !node.Dir {
		return result{out: fmt.Sprintf("ERROR: unable to prepare context: path \"%s\" not found\n", set.rest[0]), status: 1}
	}
	content, found := machine.ReadFile(dockerfilePath)
	if !found {
		return result{out: fmt.Sprintf("ERROR: failed to solve: failed to read dockerfile: open %s: no such file or directory\n", path.Base(dockerfilePath)), status: 1}
	}
	outcome := docker.buildFrom(context, content, set.values["tag"], set.bools["quiet"], true)

	return result{out: outcome.out, status: outcome.status}
}

// buildOutcome is what a build produced. failLine is the Dockerfile line that stopped it, 0 when it finished.
type buildOutcome struct {
	out      string
	status   int
	failLine int
	size     int
}

// buildFrom runs a build. With commit false nothing is stored: it only says how far the build would get.
func (docker *DockerState) buildFrom(context string, content string, tags []string, quiet bool, commit bool) buildOutcome {
	machine := docker.machine
	patterns := []string{}
	if text, ok := machine.ReadFile(context + "/.dockerignore"); ok {
		for _, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(line)
			if line != "" && !strings.HasPrefix(line, "#") {
				patterns = append(patterns, line)
			}
		}
	}

	instructions := parseDockerfile(content)
	source := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	steps := 0
	for _, instruction := range instructions {
		if instruction.Op != "ARG" && instruction.Op != "LABEL" {
			steps++
		}
	}
	progress := strings.Builder{}
	progress.WriteString("[+] Building 1.8s (" + fmt.Sprint(steps+3) + "/" + fmt.Sprint(steps+3) + ")\n => [internal] load build definition from Dockerfile                                  0.0s\n => [internal] load .dockerignore                                                   0.0s\n")
	var image *DockerImage
	workdir := "/"
	step := 0
	fail := func(instruction buildInstruction, problem string) buildOutcome {
		block := strings.Builder{}
		block.WriteString(progress.String())
		block.WriteString(fmt.Sprintf(" => ERROR [%d/%d] %s\n------\n > [%d/%d] %s:\n------\n", step, steps, instruction.Raw, step, steps, instruction.Raw))
		block.WriteString(fmt.Sprintf("Dockerfile:%d\n--------------------\n", instruction.Line))
		for number := max(1, instruction.Line-2); number <= min(len(source), instruction.Line+2); number++ {
			marker := "   "
			if number == instruction.Line {
				marker = ">>>"
			}
			block.WriteString(fmt.Sprintf("  %2d | %s %s\n", number, marker, source[number-1]))
		}
		block.WriteString("--------------------\nERROR: failed to solve: " + problem + "\n")

		return buildOutcome{out: block.String(), status: 1, failLine: instruction.Line}
	}

	for _, instruction := range instructions {
		if instruction.Op == "ARG" || instruction.Op == "LABEL" {
			continue
		}
		step++
		label := fmt.Sprintf(" => [%d/%d] %s", step, steps, instruction.Raw)
		if len(label) > 78 {
			label = label[:75] + "..."
		}
		progress.WriteString(label + strings.Repeat(" ", max(1, 82-len(label))) + "0.1s\n")
		if image == nil && instruction.Op != "FROM" {
			return fail(instruction, "no build stage in current context")
		}
		switch instruction.Op {
		case "FROM":
			baseRef := strings.Fields(instruction.Text)[0]
			if baseRef == "scratch" {
				image = &DockerImage{Env: map[string]string{}, Files: map[string]string{}, SizeMB: 0}
				break
			}
			base := docker.image(baseRef)
			if base == nil {
				return fail(instruction, fmt.Sprintf("%s: failed to resolve source metadata for docker.io/library/%s: docker.io/library/%s: not found", normalizeRef(baseRef), normalizeRef(baseRef), normalizeRef(baseRef)))
			}
			if commit {
				base.Local = true
			}
			image = &DockerImage{User: base.User, WorkDir: base.WorkDir, Env: map[string]string{}, Cmd: base.Cmd, Entry: base.Entry, Expose: append([]int{}, base.Expose...), Files: map[string]string{}, SizeMB: base.SizeMB}
			for key, value := range base.Env {
				image.Env[key] = value
			}
			for file, text := range base.Files {
				image.Files[file] = text
			}
			workdir = firstNonEmpty(base.WorkDir, "/")
		case "WORKDIR":
			target := instruction.Text
			if !strings.HasPrefix(target, "/") {
				target = strings.TrimSuffix(workdir, "/") + "/" + target
			}
			workdir = path.Clean(target)
			image.WorkDir = workdir
		case "ENV":
			key, value, _ := strings.Cut(strings.Replace(instruction.Text, " ", "=", 1), "=")
			image.Env[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), "\"")
		case "EXPOSE":
			for _, port := range strings.Fields(instruction.Text) {
				image.Expose = append(image.Expose, atoi(strings.Split(port, "/")[0]))
			}
		case "USER":
			image.User = strings.Fields(instruction.Text)[0]
		case "CMD":
			image.Cmd = jsonWords(instruction.Text)
		case "ENTRYPOINT":
			image.Entry = jsonWords(instruction.Text)
		case "COPY", "ADD":
			problem := docker.buildCopy(image, instruction, context, workdir, patterns)
			if problem != "" {
				return fail(instruction, problem)
			}
		case "RUN":
			if problem := docker.buildRun(image, instruction, workdir); problem != "" {
				return fail(instruction, problem)
			}
		}
	}
	if image == nil {
		return buildOutcome{out: "ERROR: failed to solve: the Dockerfile has no FROM line\n", status: 1}
	}
	if len(tags) == 0 {
		tags = []string{""}
	}
	image.SizeMB = max(image.SizeMB, 1)
	image.Local = true
	image.Created = machine.Now
	image.ID = docker.fakeID("image" + content)
	progress.WriteString(" => exporting to image                                                            0.1s\n => => naming to docker.io/library/" + firstNonEmpty(tags[0], "<none>") + "                          0.0s\n")
	if commit {
		for _, tag := range tags {
			if tag == "" {
				continue
			}
			copied := *image
			copied.Ref = normalizeRef(tag)
			docker.Images[copied.Ref] = &copied
		}
	}
	if quiet {
		return buildOutcome{out: "sha256:" + image.ID + "\n", size: image.SizeMB}
	}

	return buildOutcome{out: progress.String(), size: image.SizeMB}
}

var globChars = regexp.MustCompile(`[*?\[]`)

func (docker *DockerState) buildCopy(image *DockerImage, instruction buildInstruction, context string, workdir string, patterns []string) string {
	machine := docker.machine
	fields := []string{}
	for _, field := range strings.Fields(instruction.Text) {
		if !strings.HasPrefix(field, "--") {
			fields = append(fields, field)
		}
	}
	if len(fields) < 2 {
		return fmt.Sprintf("dockerfile parse error on line %d: COPY requires at least two arguments", instruction.Line)
	}
	sources, destination := fields[:len(fields)-1], fields[len(fields)-1]
	// A destination such as "." or "/app/" names a folder; anything else names the file to create.
	asDirectory := strings.HasSuffix(destination, "/") || destination == "." || strings.HasSuffix(destination, "/.") || len(sources) > 1
	if !strings.HasPrefix(destination, "/") {
		destination = strings.TrimSuffix(workdir, "/") + "/" + destination
	}
	destination = path.Clean(destination)
	for _, source := range sources {
		cleaned := path.Clean(strings.TrimPrefix(source, "/"))
		if strings.HasPrefix(cleaned, "..") {
			return fmt.Sprintf("failed to compute cache key: forbidden path outside the build context: %s ()", source)
		}
		full := context + "/" + cleaned
		matches := []string{full}
		if globChars.MatchString(cleaned) {
			matches = machine.FS.Glob(path.Dir(full), path.Base(full))
		}
		copied := false
		for _, match := range matches {
			node := machine.FS.Get(match)
			relative := strings.TrimPrefix(match, context+"/")
			if node == nil || ignored(patterns, relative) {
				continue
			}
			copied = true
			if node.Dir {
				for _, file := range machine.FS.Under(match) {
					inner := machine.FS.Get(file)
					if inner == nil || inner.Dir || ignored(patterns, strings.TrimPrefix(file, context+"/")) {
						continue
					}
					image.Files[strings.TrimSuffix(destination, "/")+"/"+strings.TrimPrefix(file, match+"/")] = inner.Content
					image.SizeMB += (len(inner.Content) + inner.ExtraKB*1024) / (1024 * 1024)
				}
				continue
			}
			target := destination
			if asDirectory {
				target = strings.TrimSuffix(destination, "/") + "/" + path.Base(match)
			}
			image.Files[target] = node.Content
			image.SizeMB += (len(node.Content) + node.ExtraKB*1024) / (1024 * 1024)
		}
		if !copied {
			return fmt.Sprintf("failed to compute cache key: failed to calculate checksum of ref %s::%s: \"/%s\": not found", shortID(docker.fakeID("ref")), shortID(docker.fakeID("key")), cleaned)
		}
	}

	return ""
}

var pipRequirements = regexp.MustCompile(`pip3? install .*-r\s+(\S+)`)

func (docker *DockerState) buildRun(image *DockerImage, instruction buildInstruction, workdir string) string {
	text := instruction.Text
	resolve := func(name string) string {
		if strings.HasPrefix(name, "/") {
			return name
		}

		return strings.TrimSuffix(workdir, "/") + "/" + name
	}
	exit := func(code int, detail string) string {
		return fmt.Sprintf("process \"/bin/sh -c %s\" did not complete successfully: exit code: %d\n%s", text, code, detail)
	}
	if match := pipRequirements.FindStringSubmatch(text); match != nil {
		if _, found := image.Files[resolve(match[1])]; !found {
			return exit(1, fmt.Sprintf("ERROR: Could not open requirements file: [Errno 2] No such file or directory: '%s'", match[1]))
		}
		image.SizeMB += 25
	}
	if strings.Contains(text, "npm ci") || strings.Contains(text, "npm install") {
		if _, found := image.Files[resolve("package.json")]; !found {
			return exit(254, "npm ERR! code ENOENT\nnpm ERR! syscall open\nnpm ERR! path "+resolve("package.json")+"\nnpm ERR! enoent Could not read package.json")
		}
		image.SizeMB += 60
	}
	if strings.Contains(text, "apt-get install") || strings.Contains(text, "apk add") {
		image.SizeMB += 30
	}
	if strings.Contains(text, "exit 1") || text == "false" {
		return exit(1, "")
	}

	return ""
}
