package sim

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

const baseNginxConf = `user www-data;
worker_processes auto;
events { worker_connections 768; }
http {
    sendfile on;
    default_type application/octet-stream;
    include /etc/nginx/conf.d/*.conf;
    include /etc/nginx/sites-available/default;
}
`

func mustMode(text string, fallback int) int {
	if text == "" {
		return fallback
	}
	number, err := strconv.ParseInt(text, 8, 32)
	if err != nil {
		return fallback
	}

	return int(number)
}

func asInt(value any, values Values) int {
	if value == nil {
		return 0
	}

	return atoi(values.Text(fmt.Sprint(value)))
}

// NewMachine builds the starting machine: the base image, then the challenge's machine block, then boots services.
func NewMachine(challenge *Challenge, values Values, seed int64) (*Machine, error) {
	machine := newMachine()
	machine.Now = time.Date(2026, 12, 18, 21, 0, 10, 0, time.FixedZone("IST", 5*3600+1800))
	machine.Hostname = values.Text(challenge.Machine.Hostname)
	if machine.Hostname == "" {
		machine.Hostname = "web-01"
	}
	machine.IP = fmt.Sprintf("172.18.%d.%d", 1+seed%200, 2+(seed/7)%250)
	machine.ChallengeID = challenge.ID
	machine.Values = values
	machine.Seed = seed

	// Process numbers start somewhere else for every team, so one team cannot read them out to another.
	machine.nextPID += int(uint64(seed) % 1500)
	machine.baseImage()

	spec := challenge.Machine
	for _, group := range spec.Groups {
		machine.addGroup(values.Text(group))
	}
	for _, user := range spec.Users {
		copies := 1
		if user.Repeat != nil {
			copies = atoi(values.Text(fmt.Sprint(user.Repeat)))
		}
		for copyNumber := 1; copyNumber <= copies; copyNumber++ {
			name := values.Text(strings.ReplaceAll(user.Name, "{{i}}", strconv.Itoa(copyNumber)))
			groups := []string{}
			for _, group := range user.Groups {
				groups = append(groups, values.Text(group))
			}
			machine.addUser(name, values.Text(user.Shell), groups, user.Home == nil || *user.Home)
		}
	}

	for _, mount := range spec.Mounts {
		path := values.Text(mount.Path)
		machine.FS.MkdirAll(path, "root", "root", 0o755, machine.Now)
		machine.FS.mounts = append(machine.FS.mounts, &Mount{Path: path, CapKB: mount.SizeMB * 1024, InodeCap: mount.Inodes})
	}

	// Files: shorter paths first so folders exist before what is inside them.
	paths := make([]string, 0, len(spec.Files))
	for path := range spec.Files {
		paths = append(paths, path)
	}
	sort.Slice(paths, func(left int, right int) bool { return len(paths[left]) < len(paths[right]) })
	for _, raw := range paths {
		file := spec.Files[raw]
		path := values.Text(raw)
		owner, group := values.Text(file.Owner), values.Text(file.Group)
		if owner == "" {
			owner = "root"
		}
		if group == "" {
			group = owner
			if owner == "root" {
				group = "root"
			}
		}
		machine.FS.MkdirAll(pathDir(path), "root", "root", 0o755, machine.Now)
		node := &Node{Owner: owner, Group: group, MTime: machine.Now}
		if file.Dir {
			node.Dir, node.Mode = true, mustMode(file.Mode, 0o755)
		} else {
			node.Mode = mustMode(file.Mode, 0o644)
			node.Content = values.Text(file.Content)
			node.ExtraKB = asInt(file.SizeMB, values) * 1024
			if strings.HasPrefix(node.Content, "(generated") {
				node.Content = machine.generateLog(path)
			}
		}
		machine.FS.nodes[path] = node
	}

	for _, archive := range spec.Archives {
		members := []ArchiveMember{}
		names := make([]string, 0, len(archive.Members))
		for name := range archive.Members {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			members = append(members, ArchiveMember{Name: name, Content: values.Text(archive.Members[name])})
		}
		path := values.Text(archive.Path)
		machine.FS.MkdirAll(pathDir(path), "root", "root", 0o755, machine.Now)
		machine.FS.nodes[path] = &Node{Archive: members, Owner: "root", Group: "root", Mode: 0o644, ExtraKB: 1, MTime: machine.Now.Add(-time.Duration(archive.MTimeDaysAgo) * 24 * time.Hour)}
	}

	for _, fill := range spec.Fill {
		path := values.Text(fill.Path)
		if fill.SizeMB > 0 {
			machine.FS.nodes[path+"/filler.bin"] = &Node{ExtraKB: fill.SizeMB * 1024, Owner: "root", Group: "root", Mode: 0o644, MTime: machine.Now}
		}
		// Create the empty files directly, stopping where the mount runs out of inodes.
		room := fill.Files
		if mount := machine.FS.mountFor(path + "/x"); mount != nil && mount.InodeCap > 0 {
			_, used := machine.FS.usage(mount)
			room = min(room, mount.InodeCap-used)
		}
		for number := 1; number <= room; number++ {
			name := strings.ReplaceAll(fill.NamePattern, "{{i}}", strconv.Itoa(number))
			machine.FS.nodes[path+"/"+name] = &Node{Owner: "root", Group: "root", Mode: 0o644, MTime: machine.Now}
		}
	}

	machine.buildDocker(spec, values)
	machine.buildKubernetes(spec, values)
	machine.buildRepo(spec, values)
	machine.buildWorld(spec, values)
	machine.buildNetwork(spec, values)
	machine.buildServices(spec, values)
	machine.buildProcesses(spec, values)
	machine.buildSSH(spec, values)

	// Remember file hashes so file_unchanged can tell if anything was touched.
	for name, node := range machine.FS.nodes {
		if !node.Dir {
			machine.Baseline[name] = hash(node.Content)
		}
	}

	machine.boot()

	return machine, nil
}

// baseImage creates the Ubuntu-like starting system shared by every challenge.
func (machine *Machine) baseImage() {
	fs := machine.FS
	for _, dir := range []string{"/", "/etc", "/etc/nginx", "/etc/nginx/conf.d", "/etc/nginx/sites-available", "/etc/cron.d", "/etc/ssh", "/etc/sudoers.d", "/etc/systemd/system", "/lib/systemd/system", "/home", "/var", "/var/log", "/var/log/nginx", "/var/www", "/var/www/html", "/srv", "/opt", "/usr", "/usr/local", "/usr/local/bin", "/usr/bin", "/bin", "/backup"} {
		fs.nodes[dir] = &Node{Dir: true, Owner: "root", Group: "root", Mode: 0o755, MTime: machine.Now}
	}
	fs.nodes["/backup"] = nil
	delete(fs.nodes, "/backup")
	fs.nodes["/root"] = &Node{Dir: true, Owner: "root", Group: "root", Mode: 0o700, MTime: machine.Now}
	fs.nodes["/tmp"] = &Node{Dir: true, Owner: "root", Group: "root", Mode: 0o777, MTime: machine.Now}

	machine.Users = []*User{
		{Name: "root", UID: 0, Shell: "/bin/bash"},
		{Name: "daemon", UID: 1, Shell: "/usr/sbin/nologin"},
		{Name: "www-data", UID: 33, Shell: "/usr/sbin/nologin"},
	}
	machine.addUser("learner", "/bin/bash", []string{"sudo", "adm"}, true)
	machine.FindUser("learner").UID = 1000
	machine.nextUID = 1001

	files := map[string]struct {
		content string
		owner   string
		group   string
		mode    int
	}{
		"/home/learner/.bashrc":              {skelBashrc, "learner", "learner", 0o644},
		"/home/learner/.profile":             {skelProfile, "learner", "learner", 0o644},
		"/home/learner/.bash_logout":         {"# ~/.bash_logout: executed by bash(1) when login shell exits.\n", "learner", "learner", 0o644},
		"/root/.bashrc":                      {skelBashrc, "root", "root", 0o644},
		"/root/.profile":                     {skelProfile, "root", "root", 0o644},
		"/etc/nginx/nginx.conf":              {baseNginxConf, "root", "root", 0o644},
		"/etc/nginx/sites-available/default": {"server { listen 80 default_server; root /var/www/html; index index.html; }\n", "root", "root", 0o644},
		"/var/www/html/index.html":           {"<h1>Welcome to nginx!</h1>\n", "root", "root", 0o644},
		"/etc/sudoers":                       {"root ALL=(ALL:ALL) ALL\n%sudo ALL=(ALL:ALL) NOPASSWD: ALL\n#includedir /etc/sudoers.d\n", "root", "root", 0o440},
		"/etc/passwd":                        {"", "root", "root", 0o644},
		"/etc/group":                         {"", "root", "root", 0o644},
		"/etc/hostname":                      {"", "root", "root", 0o644},
		"/etc/shadow":                        {"root:*:19700:0:99999:7:::\n", "root", "shadow", 0o640},
		"/etc/hosts":                         {"127.0.0.1 localhost\n", "root", "root", 0o644},
		"/etc/resolv.conf":                   {"nameserver 127.0.0.53\n", "root", "root", 0o644},
		"/etc/ssh/sshd_config":               {"Port 22\nPermitRootLogin prohibit-password\nPasswordAuthentication yes\nUsePAM yes\n", "root", "root", 0o644},
		"/etc/os-release":                    {"PRETTY_NAME=\"Ubuntu 22.04.3 LTS\"\nNAME=\"Ubuntu\"\nVERSION_ID=\"22.04\"\nVERSION=\"22.04.3 LTS (Jammy Jellyfish)\"\nVERSION_CODENAME=jammy\nID=ubuntu\nUBUNTU_CODENAME=jammy\n", "root", "root", 0o644},
		"/var/log/auth.log":                  {"", "root", "adm", 0o640},
		"/var/log/syslog":                    {"", "root", "adm", 0o640},
		"/var/log/nginx/access.log":          {"", "www-data", "adm", 0o640},
		"/var/log/nginx/error.log":           {"", "www-data", "adm", 0o640},
	}
	for name, file := range files {
		fs.nodes[name] = &Node{Content: file.content, Owner: file.owner, Group: file.group, Mode: file.mode, MTime: machine.Now}
	}
	machine.addGroup("www-data")
}

func (machine *Machine) buildNetwork(spec MachineSpec, values Values) {
	if spec.Resolver != nil {
		text := ""
		for _, server := range spec.Resolver.Nameservers {
			text += "nameserver " + values.Text(server) + "\noptions timeout:1 attempts:1\n"
		}
		if text != "" {
			machine.FS.nodes["/etc/resolv.conf"].Content = text
		}
		if local := spec.Resolver.LocalDNS; local != nil {
			machine.LocalDNSAt = values.Text(local.Listen)
			for name, address := range local.Records {
				machine.LocalDNS[strings.ToLower(values.Text(name))] = values.Text(address)
			}
		}
	}
	if spec.Firewall != nil {
		machine.Firewall = Firewall{Active: spec.Firewall.Active, DefaultIncoming: spec.Firewall.DefaultIncoming}
		for _, port := range spec.Firewall.Allow {
			machine.Firewall.Rules = append(machine.Firewall.Rules, FWRule{Port: asInt(port, values), Proto: "tcp", Allow: true})
		}
	}
}

func (machine *Machine) buildServices(spec MachineSpec, values Values) {
	base := func(name string, description string, active bool, enabled bool, exec string) {
		service := &Service{Name: name, Description: description, Exec: exec, User: "root", Active: "inactive", Enabled: enabled, Builtin: true, Since: machine.Now}
		if active {
			service.Active = "active"
		}
		machine.Services[name] = service
	}
	base("nginx", "A high performance web server and a reverse proxy server", false, false, "/usr/sbin/nginx -g 'daemon on; master_process on;'")
	base("cron", "Regular background program processing daemon", true, true, "/usr/sbin/cron -f -P")
	base("ssh", "OpenBSD Secure Shell server", false, false, "/usr/sbin/sshd -D")

	for rawName, definition := range spec.Services {
		name := values.Text(rawName)
		service := machine.Services[name]
		if service == nil {
			service = &Service{Name: name, User: "root", Since: machine.Now, Restart: "no"}
			machine.Services[name] = service
		}
		if definition.State != "" {
			service.Active = definition.State
		}
		if definition.Enabled != nil {
			service.Enabled = *definition.Enabled
		}
		if definition.Exec != "" {
			service.Exec = values.Text(definition.Exec)
		}
		if definition.User != "" {
			service.User = values.Text(definition.User)
		}
		if definition.Restart != "" {
			service.Restart = definition.Restart
		}
		if definition.Description != "" {
			service.Description = values.Text(definition.Description)
		}
		if service.Description == "" {
			service.Description = name + " service"
		}
		if len(definition.Routes) > 0 || definition.Banner != "" {
			service.Routes, service.Banner = routesOf(definition.Routes, values), values.Text(definition.Banner)
		}
		if definition.Listens != nil {
			text := values.Text(fmt.Sprint(definition.Listens))
			listen := Listen{Addr: "0.0.0.0", Port: atoi(text)}
			if addr, port, found := strings.Cut(text, ":"); found {
				listen = Listen{Addr: addr, Port: atoi(port)}
			}
			service.Listens = []Listen{listen}
		}
		if !service.Builtin {
			machine.FS.nodes[service.unitFile()] = &Node{Content: service.unitText(), Owner: "root", Group: "root", Mode: 0o644, MTime: machine.Now}
		}
	}
}

func (machine *Machine) buildProcesses(spec MachineSpec, values Values) {
	for _, definition := range spec.Processes {
		if definition.Unit != "" && machine.Services[values.Text(definition.Unit)] != nil {
			continue // the service already runs this process
		}
		proc := &Proc{Name: values.Text(definition.Name), User: values.Text(definition.User), CPU: definition.CPU, Ignores: definition.Ignores, RespawnedBy: values.Text(definition.RespawnedBy)}
		if proc.User == "" {
			proc.User = "root"
		}
		if proc.CPU > 50 {
			proc.State = "R"
		}
		for _, held := range definition.HoldsOpen {
			proc.HoldsOpen = append(proc.HoldsOpen, values.Text(held))
		}
		if definition.HoldsDeleted != nil {
			proc.HoldsDeleted = &HeldDeleted{Path: values.Text(definition.HoldsDeleted.Path), SizeKB: asInt(definition.HoldsDeleted.SizeMB, values) * 1024}
		}
		if definition.Listens != nil {
			proc.Listens = []Listen{{Addr: "0.0.0.0", Port: asInt(definition.Listens, values)}}
		}
		if len(definition.Routes) > 0 || definition.Banner != "" {
			proc.Routes, proc.Banner = routesOf(definition.Routes, values), values.Text(definition.Banner)
		}
		machine.spawn(proc)
		for zombie := 0; zombie < definition.Zombies; zombie++ {
			machine.spawn(&Proc{Name: proc.Name + "-child", User: proc.User, PPID: proc.PID, State: "Z"})
		}
	}
}

func (machine *Machine) buildSSH(spec MachineSpec, values Values) {
	if spec.SSHKey == nil {
		return
	}
	user := values.Text(spec.SSHKey.User)
	privatePath := values.Text(spec.SSHKey.PrivateKey)
	public := fmt.Sprintf("ssh-ed25519 AAAA%s %s@%s", hash(fmt.Sprint(machine.Seed, user)), user, machine.Hostname)
	machine.PublicKeys[user] = public
	machine.KeyOwners[privatePath] = user
	machine.FS.nodes[privatePath] = &Node{Content: "-----BEGIN OPENSSH PRIVATE KEY-----\n" + hash(public) + "\n-----END OPENSSH PRIVATE KEY-----\n", Owner: user, Group: user, Mode: 0o600, MTime: machine.Now}
	machine.FS.nodes[privatePath+".pub"] = &Node{Content: public + "\n", Owner: user, Group: user, Mode: 0o644, MTime: machine.Now}

	authorized := "/home/" + user + "/.ssh/authorized_keys"
	node := machine.FS.nodes[authorized]
	if node == nil {
		machine.FS.nodes["/home/"+user+"/.ssh"] = &Node{Dir: true, Owner: user, Group: user, Mode: 0o700, MTime: machine.Now}
		node = &Node{Owner: user, Group: user, Mode: 0o600, MTime: machine.Now}
		machine.FS.nodes[authorized] = node
	}
	lines := strings.Split(node.Content, "\n")
	replaced := false
	for index, line := range lines {
		if strings.HasPrefix(line, "(") {
			lines[index], replaced = public, true
		}
	}
	if !replaced {
		lines = append([]string{public}, lines...)
	}
	node.Content = strings.Join(lines, "\n")
	if !strings.HasSuffix(node.Content, "\n") {
		node.Content += "\n"
	}
}

// boot starts services that should be running, ordinary services first and nginx last.
func (machine *Machine) boot() {
	machine.spawn(&Proc{Name: "systemd", Cmdline: "/sbin/init", User: "root", PPID: 0})
	names := machine.serviceNames()
	sort.SliceStable(names, func(left int, right int) bool { return names[left] != "nginx" && names[right] == "nginx" })
	for _, name := range names {
		service := machine.Services[name]
		wanted := service.Active
		if wanted != "active" && wanted != "failed" {
			continue
		}
		service.Active = "inactive"
		failure := machine.startService(service)
		if wanted == "failed" && failure == "" {
			machine.stopService(service)
			service.Active = "failed"
		}
	}
	for _, service := range machine.Services {
		service.Since = machine.Now
	}

	// A first request for each nginx port, so the error log already holds what a real server's would.
	if machine.Nginx != nil {
		for _, server := range machine.Nginx.Servers {
			for _, listen := range server.Listens {
				machine.httpGet("localhost", listen.Port, false)
			}
		}
	}
}

// generateLog fills log files that the challenge asks to be generated, from its seeded values.
func (machine *Machine) generateLog(path string) string {
	values := machine.Values
	lines := []string{}
	stamp := func(minutes int) string {
		return machine.Now.Add(time.Duration(minutes) * time.Minute).Format("Jan _2 15:04:05")
	}
	sudoLine := func(minutes int, user string, command string) string {
		return fmt.Sprintf("%s %s sudo:  %s : TTY=pts/0 ; PWD=/home/%s ; USER=root ; COMMAND=%s", stamp(minutes), machine.Hostname, user, user, command)
	}
	switch machine.ChallengeID {
	case "logs-tell-and-the-ghost-space":
		ops, deploy, intern := values["ops_user"], values["deploy_user"], values["intern_user"]
		hour := 9 + int(machine.Seed%9)
		stop := fmt.Sprintf("Dec 18 %02d:%02d:11 %s sudo:  %s : TTY=pts/1 ; PWD=/home/%s ; USER=root ; COMMAND=/usr/bin/systemctl stop nginx", hour, 7+int(machine.Seed%40), machine.Hostname, intern, intern)
		lines = []string{
			sudoLine(-600, ops, "/usr/bin/systemctl status nginx"), sudoLine(-590, ops, "/usr/bin/journalctl -u nginx"),
			sudoLine(-580, deploy, "/usr/bin/systemctl reload nginx"), sudoLine(-570, deploy, "/usr/bin/systemctl stop cron"),
			sudoLine(-560, intern, "/usr/bin/systemctl status nginx"), sudoLine(-555, ops, "/usr/bin/apt update"),
			sudoLine(-550, deploy, "/usr/bin/systemctl start cron"), sudoLine(-540, intern, "/usr/bin/systemctl status ssh"),
			stop,
			sudoLine(-500, ops, "/usr/bin/systemctl status nginx"), sudoLine(-490, deploy, "/usr/bin/systemctl restart ssh"),
		}
	case "capstone-intruder-aftermath":
		rogue, ip := values["rogue_user"], values["attacker_ip"]
		a, b := values["legit_a"], values["legit_b"]
		lines = []string{
			fmt.Sprintf("Dec 17 08:41:02 %s sshd[811]: Accepted publickey for %s from 10.0.0.5 port 50122 ssh2", machine.Hostname, a),
			fmt.Sprintf("Dec 17 09:02:10 %s sshd[820]: Accepted publickey for %s from 10.0.0.6 port 50210 ssh2", machine.Hostname, b),
			fmt.Sprintf("Dec 18 03:14:07 %s sshd[901]: Failed password for invalid user admin from %s port 41234 ssh2", machine.Hostname, ip),
			fmt.Sprintf("Dec 18 03:14:55 %s sshd[905]: Accepted password for %s from %s port 51522 ssh2", machine.Hostname, rogue, ip),
			fmt.Sprintf("Dec 18 03:16:20 %s sudo:  %s : TTY=pts/2 ; PWD=/home/%s ; USER=root ; COMMAND=/usr/bin/cat /etc/shadow", machine.Hostname, rogue, rogue),
			fmt.Sprintf("Dec 18 08:30:02 %s sshd[1002]: Accepted publickey for %s from 10.0.0.5 port 50300 ssh2", machine.Hostname, a),
		}
	}

	return strings.Join(lines, "\n") + "\n"
}

const skelBashrc = "# ~/.bashrc: executed by bash(1) for non-login shells.\n\n# If not running interactively, don't do anything\ncase $- in\n    *i*) ;;\n      *) return;;\nesac\n\nHISTCONTROL=ignoreboth\nHISTSIZE=1000\nHISTFILESIZE=2000\n\nalias ll='ls -alF'\nalias la='ls -A'\nalias l='ls -CF'\n"

const skelProfile = "# ~/.profile: executed by the command interpreter for login shells.\n\nif [ -n \"$BASH_VERSION\" ]; then\n    if [ -f \"$HOME/.bashrc\" ]; then\n\t. \"$HOME/.bashrc\"\n    fi\nfi\n"

// buildDocker creates the Docker engine of a challenge: its images, then its containers (started in the order given).
func (machine *Machine) buildDocker(spec MachineSpec, values Values) {
	if spec.Docker == nil {
		return
	}
	docker := newDockerState(machine)
	machine.Docker = docker
	machine.addGroup("docker")
	if learner := machine.FindUser("learner"); learner != nil {
		learner.Groups = append(learner.Groups, "docker")
	}
	for _, definition := range spec.Docker.Images {
		image := &DockerImage{Ref: normalizeRef(values.Text(definition.Ref)), SizeMB: definition.SizeMB, Local: definition.Local == nil || *definition.Local, User: values.Text(definition.User), WorkDir: values.Text(definition.WorkDir), Env: map[string]string{}, Files: map[string]string{}, Created: machine.Now.Add(-time.Duration(max(definition.AgeDays, 1)) * 24 * time.Hour)}
		for key, value := range definition.Env {
			image.Env[key] = values.Text(value)
		}
		for _, word := range definition.Cmd {
			image.Cmd = append(image.Cmd, values.Text(word))
		}
		for _, word := range definition.Entrypoint {
			image.Entry = append(image.Entry, values.Text(word))
		}
		for file, content := range definition.Files {
			image.Files[values.Text(file)] = values.Text(content)
		}
		for _, port := range definition.Expose {
			image.Expose = append(image.Expose, atoi(values.Text(port)))
		}
		image.ID = docker.fakeID(image.Ref)
		docker.Images[image.Ref] = image
	}
	for _, name := range spec.Docker.Volumes {
		docker.volumeFor(values.Text(name))
	}
	for _, name := range spec.Docker.Networks {
		docker.Networks[values.Text(name)] = &DockerNetwork{Name: values.Text(name), Subnet: fmt.Sprintf("172.%d.0.0/16", 18+len(docker.Networks))}
	}
	for _, definition := range spec.Docker.Containers {
		container := &DockerContainer{ID: docker.fakeID(definition.Name), Name: values.Text(definition.Name), Image: normalizeRef(values.Text(definition.Image)), Env: map[string]string{}, Restart: firstNonEmpty(definition.Restart, "no"), Network: firstNonEmpty(values.Text(definition.Network), "bridge"), User: values.Text(definition.User), MemoryMB: parseMemory(definition.Memory), State: "created"}
		for key, value := range definition.Env {
			container.Env[key] = values.Text(value)
		}
		if image := docker.Images[container.Image]; image != nil {
			for key, value := range image.Env {
				if _, set := container.Env[key]; !set {
					container.Env[key] = value
				}
			}
			if container.User == "" {
				container.User = image.User
			}
		}
		for _, word := range definition.Cmd {
			container.Cmd = append(container.Cmd, values.Text(word))
		}
		for _, text := range definition.Ports {
			if port, problem := parsePort(values.Text(text)); problem == "" {
				container.Ports = append(container.Ports, port)
			}
		}
		for _, text := range definition.Mounts {
			if mount, problem := docker.parseMount(values.Text(text), "/"); problem == "" {
				container.Mounts = append(container.Mounts, mount)
			}
		}
		for _, alias := range definition.Aliases {
			container.Aliases = append(container.Aliases, values.Text(alias))
		}
		container.Project, container.Service = values.Text(definition.Project), values.Text(definition.Service)
		if definition.Health {
			container.HealthCmd = "CMD-SHELL"
		}
		if container.Project != "" && spec.Docker.ComposeDir != "" {
			if file, _, _, problem, _ := docker.loadCompose(values.Text(spec.Docker.ComposeDir), "", nil); problem == "" {
				container.ConfigHash = serviceHash(file.Services[container.Service])
			}
		}
		age := time.Duration(max(definition.UpMinutes, 1)) * time.Minute
		container.Created = machine.Now.Add(-age - 5*time.Second)
		docker.Containers = append(docker.Containers, container)
		if definition.State == "created" {
			continue
		}
		if definition.Running != nil && !*definition.Running {
			container.State, container.ExitCode = "exited", definition.ExitCode
			container.Started, container.Finished = machine.Now.Add(-age), machine.Now.Add(-age+20*time.Second)
			for _, line := range definition.Logs {
				container.log(values.Text(line))
			}
			continue
		}
		docker.run(container)
		container.Started, container.Finished = machine.Now.Add(-age), machine.Now.Add(-age)
		container.ReadyAt = container.Started.Add(time.Duration(container.ReadyAfter) * time.Second)
	}
}

// buildKubernetes creates the cluster of a challenge and replays what happened to it, oldest step first, so pods have the right age.
func (machine *Machine) buildKubernetes(spec MachineSpec, values Values) {
	if spec.Kubernetes == nil {
		return
	}
	k := newK8sState(machine)
	machine.K8s = k
	if spec.Kubernetes.MemoryMB > 0 {
		k.NodeMemMB = spec.Kubernetes.MemoryMB
	}
	for _, definition := range spec.Kubernetes.Images {
		image := &DockerImage{Ref: normalizeRef(values.Text(definition.Ref)), SizeMB: definition.SizeMB, Local: true, User: values.Text(definition.User), WorkDir: values.Text(definition.WorkDir), Env: map[string]string{}, Files: map[string]string{}, Created: machine.Now.Add(-48 * time.Hour)}
		for key, value := range definition.Env {
			image.Env[key] = values.Text(value)
		}
		for _, word := range definition.Cmd {
			image.Cmd = append(image.Cmd, values.Text(word))
		}
		for file, content := range definition.Files {
			image.Files[values.Text(file)] = values.Text(content)
		}
		for _, port := range definition.Expose {
			image.Expose = append(image.Expose, atoi(values.Text(port)))
		}
		image.ID = hash(image.Ref + strconv.FormatInt(machine.Seed, 10))
		k.Images[image.Ref] = image
	}
	for _, name := range spec.Kubernetes.Namespaces {
		k.Namespaces[values.Text(name)] = machine.Now.Add(-2 * 24 * time.Hour)
	}

	current := machine.Now
	k.clock = func() time.Time { return current }
	for index, step := range spec.Kubernetes.Steps {
		current = machine.Now.Add(-time.Duration(step.MinutesAgo) * time.Minute)
		switch {
		case step.Apply != "":
			text, _ := machine.ReadFile(values.Text(step.Apply))
			k.apply(text, firstNonEmpty(values.Text(step.Namespace), "default"))
		case step.SetImage != nil:
			if deployment := k.deployment(values.Text(step.SetImage.Namespace), values.Text(step.SetImage.Deployment)); deployment != nil {
				image := values.Text(step.SetImage.Image)
				k.changeTemplate(deployment, func(template *K8sTemplate) { template.Image = image })
			}
		case step.SetConfig != nil:
			if config := k.configMap(values.Text(step.SetConfig.Namespace), values.Text(step.SetConfig.Name)); config != nil {
				config.Data[values.Text(step.SetConfig.Key)] = values.Text(step.SetConfig.Value)
				config.Hash = hash(config.Hash + "changed" + step.SetConfig.Value)
			}
		}
		// Let the cluster settle until the next step, or until now.
		next := machine.Now
		if index+1 < len(spec.Kubernetes.Steps) {
			next = machine.Now.Add(-time.Duration(spec.Kubernetes.Steps[index+1].MinutesAgo) * time.Minute)
		}
		for current.Before(next) {
			current = current.Add(5 * time.Second)
			k.tick()
		}
	}
	k.clock = nil
	for _, deployment := range k.Deployments {
		k.Baseline["deployment/"+deployment.NS+"/"+deployment.Name] = deployment.SpecHash
	}
	for _, service := range k.Services {
		k.Baseline["service/"+service.NS+"/"+service.Name] = service.Hash
	}
	for _, config := range k.ConfigMaps {
		k.Baseline["configmap/"+config.NS+"/"+config.Name] = config.Hash
	}
}

// buildRepo makes the repository of a challenge: the working folder becomes the first commit, already pushed to origin main.
func (machine *Machine) buildRepo(spec MachineSpec, values Values) {
	if spec.Repo == nil {
		return
	}
	definition := spec.Repo
	repo := newRepoState(machine, values.Text(definition.Root), values.Text(definition.Org), values.Text(definition.Name))
	machine.Repo = repo
	for name, value := range definition.Secrets {
		repo.Secrets[values.Text(name)] = values.Text(value)
	}
	machine.FS.MkdirAll(repo.Root+"/.git", "learner", "learner", 0o755, machine.Now)
	work := repo.worktree()
	for name, content := range work {
		repo.Index[name] = content
		repo.Baseline[name] = hash(content)
	}
	at := machine.Now.Add(-time.Duration(definition.PushMinutesAgo) * time.Minute)
	created := repo.commit(firstNonEmpty(values.Text(definition.Message), "Initial commit"), at)
	repo.Remote["main"] = created.ID
	repo.Tracking["main"] = true
	if definition.PushRuns {
		now := machine.Now
		machine.Now = at
		repo.onPush("main", created)
		machine.Now = now
	}
}

func routesOf(specs map[string]RouteSpec, values Values) map[string]Route {
	routes := map[string]Route{}
	for name, route := range specs {
		routes[values.Text(name)] = Route{Status: route.Status, Body: strings.ReplaceAll(values.Text(route.Body), "\\n", "\n"), Delay: route.Delay}
	}

	return routes
}

// buildWorld creates the other machines of the lab network.
func (machine *Machine) buildWorld(spec MachineSpec, values Values) {
	machine.World = map[string]*RemoteHost{}
	if spec.World == nil {
		return
	}
	for _, definition := range spec.World.Hosts {
		host := &RemoteHost{IP: values.Text(definition.IP), Ports: map[int]*RemotePort{}}
		for _, port := range definition.Ports {
			remote := &RemotePort{State: firstNonEmpty(port.State, "open"), Banner: values.Text(port.Banner), Routes: routesOf(port.Routes, values)}
			if port.TLS != nil {
				names := []string{}
				for _, name := range port.TLS.Names {
					names = append(names, values.Text(name))
				}
				remote.TLS = &RemoteTLS{Names: names, NotAfter: machine.Now.Add(time.Duration(asInt(port.TLS.DaysLeft, values)) * 24 * time.Hour), Issuer: values.Text(port.TLS.Issuer)}
			}
			host.Ports[port.Port] = remote
		}
		machine.World[host.IP] = host
	}
}
