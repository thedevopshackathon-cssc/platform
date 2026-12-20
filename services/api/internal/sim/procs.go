package sim

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Listen is one bound socket.
type Listen struct {
	Addr string // 0.0.0.0 or 127.0.0.1
	Port int
}

// HeldDeleted is a deleted file that a process still has open.
type HeldDeleted struct {
	Path   string
	SizeKB int
}

// Proc is one process.
type Proc struct {
	PID          int
	PPID         int
	Name         string
	Cmdline      string
	User         string
	CPU          int
	State        string // S sleeping, R running, Z zombie
	Ignores      []string
	Listens      []Listen
	HoldsOpen    []string
	HoldsDeleted *HeldDeleted
	RespawnedBy  string // cron file that starts it again
	Unit         string // service that owns it
	ServeDir     string // for a simple web server
	// ContainerName is set on the docker-proxy process of a published port.
	ContainerName string
	// Routes are the answers of a small web application listening on a port, and Banner is its front page.
	Routes map[string]Route
	Banner string
}

func (machine *Machine) spawn(proc *Proc) *Proc {
	machine.nextPID += 3
	proc.PID = machine.nextPID
	if proc.State == "" {
		proc.State = "S"
	}
	if proc.PPID == 0 {
		proc.PPID = 1
	}
	if proc.Cmdline == "" {
		proc.Cmdline = proc.Name
	}
	machine.Procs = append(machine.Procs, proc)

	return proc
}

// ProcByPID finds a process.
func (machine *Machine) ProcByPID(pid int) *Proc {
	for _, proc := range machine.Procs {
		if proc.PID == pid {
			return proc
		}
	}

	return nil
}

// ProcsByName lists live (not zombie) processes with exactly that name.
func (machine *Machine) ProcsByName(name string) []*Proc {
	found := []*Proc{}
	for _, proc := range machine.Procs {
		if proc.Name == name && proc.State != "Z" {
			found = append(found, proc)
		}
	}

	return found
}

// removeProc deletes a process, reaps its zombie children and tells systemd.
func (machine *Machine) removeProc(target *Proc) {
	kept := machine.Procs[:0]
	for _, proc := range machine.Procs {
		if proc == target || (proc.State == "Z" && proc.PPID == target.PID) {
			continue
		}
		kept = append(kept, proc)
	}
	machine.Procs = kept

	if target.Unit != "" {
		machine.unitProcessDied(target)
	}
}

// signalProc delivers a signal. It reports whether the process ended.
func (machine *Machine) signalProc(proc *Proc, signal string) bool {
	if proc.State == "Z" {
		return false // a zombie is already dead; signals do nothing
	}
	if signal != "KILL" {
		for _, ignored := range proc.Ignores {
			if ignored == signal {
				return false
			}
		}
	}
	machine.removeProc(proc)

	return true
}

// Advance moves the virtual clock forward second by second, running cron and systemd restarts on the way.
func (machine *Machine) Advance(duration time.Duration) {
	for elapsed := time.Duration(0); elapsed < duration; elapsed += time.Second {
		machine.Now = machine.Now.Add(time.Second)
		machine.restartDueServices()
		if machine.Docker != nil {
			machine.Docker.tick()
		}
		if machine.K8s != nil {
			machine.K8s.tick()
		}
		if machine.Now.Second() == 0 {
			machine.runCron()
		}
	}
}

var cronFieldCount = 5

// cronJobs reads the valid lines of /etc/cron.d, logging the reasons for ignoring a file or line.
func (machine *Machine) cronJobs(log bool) []cronJob {
	jobs := []cronJob{}
	for _, file := range machine.FS.Glob("/etc/cron.d", "*") {
		name := file[strings.LastIndex(file, "/")+1:]
		node := machine.FS.Get(file)
		if node.Owner != "root" || node.Mode&0o022 != 0 {
			if log {
				machine.syslog("cron", fmt.Sprintf("(*system*%s) INSECURE MODE (group/other writable) (%s)", name, file))
			}
			continue
		}
		fileEnv := map[string]string{}
		for _, line := range strings.Split(node.Content, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if key, value, isAssignment := strings.Cut(line, "="); isAssignment && !strings.ContainsAny(key, " *\t") {
				fileEnv[strings.TrimSpace(key)] = strings.TrimSpace(value)
				continue
			}
			fields := strings.Fields(line)
			if len(fields) <= cronFieldCount+1 {
				if log {
					machine.syslog("cron", fmt.Sprintf("(*system*%s) ERROR (Missing user or command)", name))
				}
				continue
			}
			if machine.FindUser(fields[cronFieldCount]) == nil {
				if log {
					machine.syslog("cron", fmt.Sprintf("(*system*%s) ERROR (Bad username)", name))
				}
				continue
			}
			jobs = append(jobs, cronJob{File: file, Schedule: fields[:cronFieldCount], User: fields[cronFieldCount], Command: strings.Join(fields[cronFieldCount+1:], " "), Env: fileEnv})
		}
	}

	return jobs
}

type cronJob struct {
	File     string
	Schedule []string
	User     string
	Command  string
	Env      map[string]string
}

var (
	pgrepPattern = regexp.MustCompile(`pgrep -x (\S+)`)
	execPattern  = regexp.MustCompile(`exec -a (\S+) yes`)
)

// runCron fires every job whose five schedule fields are "* * * * *" or match the minute, if cron is running.
func (machine *Machine) runCron() {
	cron := machine.Services["cron"]
	if cron == nil || cron.Active != "active" {
		return
	}
	for _, job := range machine.cronJobs(true) {
		if !scheduleMatches(job.Schedule, machine.Now) {
			continue
		}
		machine.syslog("CRON", fmt.Sprintf("(%s) CMD (%s)", job.User, job.Command))

		// Respawn pattern used by the hog challenges: start "yes" under a fake name if it is not running.
		if match := execPattern.FindStringSubmatch(job.Command); match != nil {
			if pgrep := pgrepPattern.FindStringSubmatch(job.Command); pgrep != nil && len(machine.ProcsByName(pgrep[1])) > 0 {
				continue
			}
			machine.spawn(&Proc{Name: match[1], Cmdline: match[1], User: job.User, CPU: 90, State: "R", RespawnedBy: job.File})
			continue
		}

		environment := map[string]string{"PATH": "/usr/bin:/bin"}
		for key, value := range job.Env {
			environment[key] = value
		}
		shell := &Shell{machine: machine, user: job.User, cwd: "/root", env: environment, inCron: true}
		shell.Exec(job.Command)
	}
}

func scheduleMatches(fields []string, now time.Time) bool {
	values := []int{now.Minute(), now.Hour(), now.Day(), int(now.Month()), int(now.Weekday())}
	for index, field := range fields {
		if field == "*" {
			continue
		}
		if step, ok := strings.CutPrefix(field, "*/"); ok {
			divisor, _ := strconv.Atoi(step)
			if divisor == 0 || values[index]%divisor != 0 {
				return false
			}
			continue
		}
		if number, err := strconv.Atoi(field); err != nil || number != values[index] {
			return false
		}
	}

	return true
}

// syslog appends a line to /var/log/syslog in the usual format.
func (machine *Machine) syslog(tag string, message string) {
	machine.appendLog("/var/log/syslog", fmt.Sprintf("%s %s %s[%d]: %s", machine.Now.Format("Jan _2 15:04:05"), machine.Hostname, tag, machine.nextPID+1, message))
}

// appendLog adds a line to a log file, ignoring a full disk (as a real logger would).
func (machine *Machine) appendLog(file string, line string) {
	node := machine.FS.Get(file)
	content := ""
	if node != nil {
		content = node.Content
	}
	_ = machine.WriteFileKeep(file, content+line+"\n")
}

// WriteFileKeep writes a file, creating it root:adm 640 when new.
func (machine *Machine) WriteFileKeep(name string, content string) error {
	node := machine.FS.Get(name)
	if node == nil {
		node = &Node{Owner: "root", Group: "adm", Mode: 0o640}
	}
	updated := *node
	updated.Content = content
	updated.MTime = machine.Now

	return machine.FS.Put(name, &updated)
}

// topProcs returns live processes ordered by CPU use.
func (machine *Machine) topProcs() []*Proc {
	list := append([]*Proc(nil), machine.Procs...)
	sort.SliceStable(list, func(left int, right int) bool { return list[left].CPU > list[right].CPU })

	return list
}
