package sim

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// dockerLeaf evaluates the Docker checks used by do steps. handled is false for any other check name.
func (live *liveSession) dockerLeaf(name string, argument any) (bool, bool) {
	docker := live.machine.Docker
	if !strings.HasPrefix(name, "container_") && !strings.HasPrefix(name, "image_") && !strings.HasPrefix(name, "volume_") {
		return false, false
	}
	if docker == nil {
		return true, false
	}
	arguments := live.args(argument)
	target := func() *DockerContainer {
		if arguments == nil {
			return docker.container(live.text(argument))
		}

		return docker.container(live.text(arguments["name"]))
	}

	switch name {
	case "container_running":
		container := target()

		return true, container != nil && container.State == "running"
	case "container_stays_running":
		container := target()
		if container == nil || container.State != "running" {
			return true, false
		}

		return true, live.machine.Now.Sub(container.Started) >= time.Duration(asInt(arguments["seconds"], live.values))*time.Second
	case "container_healthy":
		container := target()

		return true, container != nil && container.State == "running" && (container.Health == "" || container.Health == "healthy")
	case "container_exists":
		return true, target() != nil
	case "container_absent":
		return true, target() == nil
	case "container_env":
		container := target()
		if container == nil {
			return true, false
		}
		value, set := container.Env[live.text(arguments["var"])]
		if wanted, given := arguments["value"]; given {
			return true, set && value == live.text(wanted)
		}

		return true, set && value != ""
	case "container_port_published":
		container := target()
		if container == nil || container.State != "running" {
			return true, false
		}
		for _, port := range container.Ports {
			if port.Host == asInt(arguments["host"], live.values) && (arguments["container"] == nil || port.Container == asInt(arguments["container"], live.values)) {
				return true, true
			}
		}

		return true, false
	case "container_image_tag":
		container := target()

		return true, container != nil && strings.HasSuffix(container.Image, ":"+live.text(arguments["tag"]))
	case "container_restart_policy":
		container := target()

		return true, container != nil && container.Restart == live.text(arguments["policy"])
	case "container_mount":
		container := target()
		if container == nil {
			return true, false
		}
		for _, mount := range container.Mounts {
			if mount.Target != live.text(arguments["target"]) {
				continue
			}
			if volume, set := arguments["volume"]; set && mount.Volume != (volume == true) {
				continue
			}
			if source, set := arguments["source"]; set && mount.Source != live.text(source) {
				continue
			}

			return true, true
		}

		return true, false
	case "container_logs_contain":
		container := target()
		if container == nil {
			return true, false
		}

		return true, regexp.MustCompile("(?m)" + live.text(arguments["pattern"])).MatchString(strings.Join(container.Logs, "\n"))
	case "container_on_current_image":
		container := target()
		if container == nil {
			return true, false
		}
		image := docker.Images[container.Image]

		return true, image != nil && container.ImageID == image.ID
	case "container_host_folder_writable":
		return true, docker.hostWritable(live.text(arguments["path"]), asInt(arguments["uid"], live.values))
	case "container_state_is":
		container := target()

		return true, container != nil && container.State == live.text(arguments["state"])
	case "container_has_port":
		container := target()
		if container == nil {
			return true, false
		}
		for _, port := range container.Ports {
			if port.Host == asInt(arguments["host"], live.values) && (arguments["container"] == nil || port.Container == asInt(arguments["container"], live.values)) {
				return true, true
			}
		}

		return true, false
	case "container_can_write":
		container := target()
		if container == nil {
			return true, false
		}
		mount := container.mountFor(live.text(arguments["path"]))
		if mount == nil {
			return true, false
		}

		return true, mount.Volume || docker.hostWritable(mount.Source, uidOfContainerUser(container.User))
	case "container_not_privileged":
		return true, true
	case "container_user_not_root":
		container := target()

		return true, container != nil && uidOfContainerUser(container.User) != 0
	case "container_memory_limit_at_least":
		container := target()

		return true, container != nil && container.MemoryMB >= asInt(arguments["mb"], live.values)
	case "image_builds_past_line":
		context := live.text(arguments["context"])
		content, found := live.machine.ReadFile(context + "/Dockerfile")
		if !found {
			return true, false
		}
		outcome := docker.buildFrom(context, content, nil, true, false)

		past := asInt(arguments["line"], live.values)
		if wanted, given := arguments["copy"]; given {
			// The COPY line is found by what it copies, so added or removed lines do not matter.
			past = copyLine(fmt.Sprint(content), live.text(wanted))
			if past == 0 {
				return true, outcome.status == 0
			}
		}

		return true, outcome.status == 0 || outcome.failLine > past
	case "image_exists":
		image := docker.image(live.text(argument))

		return true, image != nil && image.Local
	case "image_has_file":
		image := docker.image(live.text(arguments["ref"]))
		if image == nil {
			return true, false
		}
		_, found := image.Files[live.text(arguments["path"])]

		return true, found
	case "image_lacks_file":
		image := docker.image(live.text(arguments["ref"]))
		if image == nil {
			return true, false
		}
		for file := range image.Files {
			if strings.HasPrefix(file, live.text(arguments["prefix"])) {
				return true, false
			}
		}

		return true, true
	case "image_size_below":
		image := docker.image(live.text(arguments["ref"]))

		return true, image != nil && image.SizeMB < asInt(arguments["mb"], live.values)
	case "image_cmd_contains":
		image := docker.image(live.text(arguments["ref"]))

		return true, image != nil && strings.Contains(strings.Join(append(append([]string{}, image.Entry...), image.Cmd...), " "), live.text(arguments["text"]))
	case "volume_exists":
		return true, docker.Volumes[live.text(argument)] != nil
	case "volume_has_data":
		volume := docker.Volumes[live.text(arguments["name"])]
		if volume == nil {
			return true, false
		}
		if file, set := arguments["file"]; set {
			_, found := volume.Files[live.text(file)]

			return true, found
		}

		return true, len(volume.Files) > 0
	}

	return false, false
}

// dockerAnswer computes the answers of Docker questions from the live machine. handled is false for any other template.
func (live *liveSession) dockerAnswer(name string, argument string, step Step) (string, bool) {
	docker := live.machine.Docker
	if !strings.HasPrefix(name, "docker_") && !strings.HasPrefix(name, "container_") && !strings.HasPrefix(name, "image_") && name != "port_container" {
		return "", false
	}
	if docker == nil {
		return "none", true
	}
	switch name {
	case "docker_running_count":
		count := 0
		for _, container := range docker.Containers {
			if container.State == "running" {
				count++
			}
		}

		return strconv.Itoa(count), true
	case "docker_container_count":
		return strconv.Itoa(len(docker.Containers)), true
	case "docker_image_count":
		return strconv.Itoa(docker.localImages()), true
	case "port_container":
		for _, container := range docker.Containers {
			for _, port := range container.Ports {
				if strconv.Itoa(port.Host) == argument && container.State == "running" {
					return container.Name, true
				}
			}
		}

		return "none", true
	case "image_exposed_port":
		if image := docker.image(argument); image != nil && len(image.Expose) > 0 {
			return strconv.Itoa(image.Expose[0]), true
		}

		return "none", true
	case "image_user":
		if image := docker.image(argument); image != nil && image.User != "" {
			return image.User, true
		}

		return "root", true
	}

	// The rest name one container, and may carry a second argument after a bar.
	containerName, extra, _ := strings.Cut(argument, "|")
	container := docker.container(containerName)
	if container == nil {
		return "none", true
	}
	switch name {
	case "container_exit_code":
		return strconv.Itoa(container.ExitCode), true
	case "container_state":
		return yesNo(step.Options, container.State == "running", "running", container.State), true
	case "container_image":
		return strings.TrimSuffix(container.Image, ":latest"), true
	case "container_image_tag":
		return container.Image[strings.LastIndex(container.Image, ":")+1:], true
	case "container_published_port":
		for _, port := range container.Ports {
			return strconv.Itoa(port.Host), true
		}

		return "none", true
	case "container_target_port":
		for _, port := range container.Ports {
			return strconv.Itoa(port.Container), true
		}

		return "none", true
	case "container_log_match":
		expression, err := regexp.Compile(extra)
		if err != nil {
			return "none", true
		}
		for index := len(container.Logs) - 1; index >= 0; index-- {
			if match := expression.FindStringSubmatch(container.Logs[index]); match != nil {
				return match[len(match)-1], true
			}
		}

		return "none", true
	case "container_env":
		if value, set := container.Env[extra]; set {
			return value, true
		}

		return "none", true
	case "container_user":
		return firstNonEmpty(container.User, "root"), true
	case "container_restart_count":
		return strconv.Itoa(container.Restarts), true
	case "container_status_word":
		word := strings.Fields(docker.status(container))[0]

		return word, true
	case "container_oom":
		return yesNo(step.Options, container.OOM, "yes", "no"), true
	}

	return "none", true
}

// copyLine returns the number of the last COPY or ADD line that names wanted, or 0.
func copyLine(dockerfile string, wanted string) int {
	found := 0
	for index, line := range strings.Split(dockerfile, "\n") {
		fields := strings.Fields(line)
		if len(fields) > 1 && (strings.EqualFold(fields[0], "COPY") || strings.EqualFold(fields[0], "ADD")) && strings.Contains(line, wanted) {
			found = index + 1
		}
	}

	return found
}
