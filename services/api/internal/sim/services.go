package sim

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Service is a systemd style unit.
type Service struct {
	Name        string
	Description string
	Exec        string // ExecStart as loaded by the last daemon-reload
	User        string
	Restart     string
	Active      string // active, inactive, failed, activating
	Enabled     bool
	Listens     []Listen
	Routes      map[string]Route
	Banner      string
	Builtin     bool
	stopping    bool
	Masked      bool
	RestartAt   time.Time
	Since       time.Time
}

func (service *Service) unitFile() string {
	if service.Builtin {
		return "/lib/systemd/system/" + service.Name + ".service"
	}

	return "/etc/systemd/system/" + service.Name + ".service"
}

// unitText renders a unit file from the service fields.
func (service *Service) unitText() string {
	user := ""
	if service.User != "" && service.User != "root" {
		user = "User=" + service.User + "\n"
	}
	restart := service.Restart
	if restart == "" || restart == "no" {
		restart = "no"
	}

	return fmt.Sprintf("[Unit]\nDescription=%s\n\n[Service]\nExecStart=%s\nRestart=%s\n%s\n[Install]\nWantedBy=multi-user.target\n", service.Description, service.Exec, restart, user)
}

var (
	execPortPattern = regexp.MustCompile(`http\.server (\d+)`)
	execDirPattern  = regexp.MustCompile(`--directory (\S+)`)
	execKeyPattern  = regexp.MustCompile(`(?m)^(ExecStart|Restart|User|Description)=(.*)$`)
)

// reloadUnit re-reads the unit file, as systemctl daemon-reload does.
func (machine *Machine) reloadUnit(service *Service) {
	content, found := machine.ReadFile(service.unitFile())
	if !found || service.Builtin {
		return
	}
	for _, match := range execKeyPattern.FindAllStringSubmatch(content, -1) {
		switch match[1] {
		case "ExecStart":
			service.Exec = strings.TrimSpace(match[2])
		case "Restart":
			service.Restart = strings.TrimSpace(match[2])
		case "User":
			service.User = strings.TrimSpace(match[2])
		case "Description":
			service.Description = strings.TrimSpace(match[2])
		}
	}
}

// sysd records a systemd line under a unit's journal.
func (machine *Machine) sysd(unit string, message string) {
	machine.Journal[unit] = append(machine.Journal[unit], fmt.Sprintf("%s %s systemd[1]: %s", machine.Now.Format("Jan _2 15:04:05"), machine.Hostname, message))
}

// journal appends a line to a unit's journal and returns nothing.
func (machine *Machine) journal(unit string, message string) {
	machine.Journal[unit] = append(machine.Journal[unit], fmt.Sprintf("%s %s %s[%d]: %s", machine.Now.Format("Jan _2 15:04:05"), machine.Hostname, unit, machine.nextPID+1, message))
}

func (machine *Machine) serviceProcs(name string) []*Proc {
	found := []*Proc{}
	for _, proc := range machine.Procs {
		if proc.Unit == name {
			found = append(found, proc)
		}
	}

	return found
}

// startService starts a unit and returns an error message (empty on success).
func (machine *Machine) startService(service *Service) string {
	if service.Masked {
		return "Unit " + service.Name + ".service is masked."
	}
	if len(machine.serviceProcs(service.Name)) > 0 {
		service.Active = "active"
		return ""
	}
	machine.sysd(service.Name, "Starting "+service.Description+"...")
	failure := ""

	switch service.Name {
	case "nginx":
		failure = machine.nginxStart()
	case "cron":
		machine.spawn(&Proc{Name: "cron", Cmdline: "/usr/sbin/cron -f", User: "root", Unit: "cron"})
	case "ssh":
		failure = machine.startSSH()
	default:
		failure = machine.startExec(service)
	}

	if failure != "" {
		service.Active = "failed"
		machine.journal(service.Name, failure)
		machine.sysd(service.Name, fmt.Sprintf("%s.service: Main process exited, code=exited, status=1/FAILURE", service.Name))
		machine.sysd(service.Name, fmt.Sprintf("%s.service: Failed with result 'exit-code'.", service.Name))
		machine.sysd(service.Name, "Failed to start "+service.Description+".")

		return failure
	}
	service.Active = "active"
	service.Since = machine.Now
	service.stopping = false
	machine.sysd(service.Name, "Started "+service.Description+".")

	return ""
}

// startExec starts a generic unit from its ExecStart line.
func (machine *Machine) startExec(service *Service) string {
	listens := service.Listens
	if match := execPortPattern.FindStringSubmatch(service.Exec); match != nil {
		port, _ := strconv.Atoi(match[1])
		listens = []Listen{{Addr: "0.0.0.0", Port: port}}
	}
	for _, listen := range listens {
		if holder := machine.portHolder(listen, ""); holder != nil {
			return "OSError: [Errno 98] Address already in use"
		}
	}
	fields := strings.Fields(service.Exec)
	name := "service"
	if len(fields) > 0 {
		name = path.Base(fields[0])
	}
	proc := &Proc{Name: name, Cmdline: service.Exec, User: service.User, Unit: service.Name, Listens: listens, Routes: service.Routes, Banner: service.Banner}
	if match := execDirPattern.FindStringSubmatch(service.Exec); match != nil {
		proc.ServeDir = match[1]
	}
	machine.spawn(proc)

	return ""
}

// stopService stops a unit on request (no automatic restart).
func (machine *Machine) stopService(service *Service) {
	service.stopping = true
	for _, proc := range machine.serviceProcs(service.Name) {
		machine.removeProc(proc)
	}
	service.stopping = false
	service.Active = "inactive"
	service.RestartAt = time.Time{}
	if service.Name == "nginx" {
		machine.Nginx = nil
	}
	machine.sysd(service.Name, "Stopped "+service.Description+".")
}

// unitProcessDied is called when a process of a unit is removed by a signal.
func (machine *Machine) unitProcessDied(proc *Proc) {
	service := machine.Services[proc.Unit]
	if service == nil || service.stopping || len(machine.serviceProcs(proc.Unit)) > 0 {
		return
	}
	if service.Name == "nginx" {
		machine.Nginx = nil
	}
	if service.Restart == "always" || service.Restart == "on-failure" {
		service.Active = "activating"
		service.RestartAt = machine.Now.Add(2 * time.Second)
		machine.sysd(service.Name, fmt.Sprintf("%s.service: Scheduled restart job.", service.Name))

		return
	}
	service.Active = "failed"
	machine.sysd(service.Name, fmt.Sprintf("%s.service: Main process exited, code=killed, status=9/KILL", service.Name))
}

// restartDueServices runs scheduled systemd restarts whose time has come.
func (machine *Machine) restartDueServices() {
	for _, name := range machine.serviceNames() {
		service := machine.Services[name]
		if service.Active == "activating" && !service.RestartAt.IsZero() && !machine.Now.Before(service.RestartAt) {
			service.RestartAt = time.Time{}
			machine.startService(service)
		}
	}
}

func (machine *Machine) serviceNames() []string {
	names := make([]string, 0, len(machine.Services))
	for name := range machine.Services {
		names = append(names, name)
	}
	sort.Strings(names)

	return names
}

// resolveUnit finds a service by name, accepting a trailing .service.
func (machine *Machine) resolveUnit(name string) *Service {
	name = strings.TrimSuffix(name, ".service")
	if name == "sshd" {
		name = "ssh"
	}

	return machine.Services[name]
}

// statusText renders systemctl status output.
func (machine *Machine) statusText(service *Service) string {
	enabled := "disabled"
	if service.Enabled {
		enabled = "enabled"
	}
	active := service.Active
	switch service.Active {
	case "active":
		active = "active (running)"
	case "inactive":
		active = "inactive (dead)"
	case "failed":
		active = "failed (Result: exit-code)"
	case "activating":
		active = "activating (auto-restart)"
	}
	mark := "○"
	if service.Active == "active" {
		mark = "●"
	} else if service.Active == "failed" {
		mark = "×"
	}

	out := fmt.Sprintf("%s %s.service - %s\n     Loaded: loaded (%s; %s; vendor preset: enabled)\n     Active: %s since %s\n", mark, service.Name, service.Description, service.unitFile(), enabled, active, service.Since.Format("Mon 2006-01-02 15:04:05 MST"))
	if procs := machine.serviceProcs(service.Name); len(procs) > 0 {
		out += fmt.Sprintf("   Main PID: %d (%s)\n", procs[0].PID, procs[0].Name)
	}
	lines := machine.Journal[service.Name]
	if len(lines) > 5 {
		lines = lines[len(lines)-5:]
	}
	if len(lines) > 0 {
		out += "\n" + strings.Join(lines, "\n") + "\n"
	}

	return out
}
