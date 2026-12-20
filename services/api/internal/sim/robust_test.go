package sim

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/terminal"
)

// soup builds one random, often nonsensical, line of input from real command names, real paths and shell punctuation.
func soup(random *rand.Rand, paths []string, names []string) string {
	flags := []string{"-l", "-a", "-r", "-f", "-R", "-9", "-15", "-s", "-i", "-n", "-t", "-c", "-x", "-z", "-p", "-v", "-u", "-e", "-d", "--now", "-aG", "-m", "-I", "+L1", "-bn1", "-tulpn", "-ef", "aux"}
	punctuation := []string{"|", ";", "&&", "||", ">", ">>", "$(", ")", "$HOME", "'", "\"", "*", "?", "~", "\\", "{{x}}", "`", "&", "<", "\t", "\x00", "\x7f", "é", "日本", "\r", "!!", "${HOME}", "$?", "for x in 1 2; do echo $x; done", "if true; then echo a; fi", "~root", "su", "-", "--help", "-A1", "-o"}
	words := []string{"nginx", "root", "learner", "80", "22", "0", "-1", "99999", "localhost", "/", ".", "..", "x", "sudo", "ufw", "allow", "start", "stop", "status", "enable", "reload",
		"docker", "run", "ps", "logs", "compose", "up", "down", "exec", "build", "inspect", "rm", "-d", "--name", "-p", "8080:80", "80:80", "-e", "A=b", "-v", "/srv:/data", "vol:/data", "--restart", "always", "unless-stopped", "app:1.0", "alpine:3.19", "python:3.11-slim", "-t", "x:y", "-a", "-q", "-f", "--format", "{{.Names}}", "{{.State.ExitCode}}", "--network", "host", "-u", "root", "--privileged", "volume", "network", "images", "pull", "update", "kill", "sleep", "3600",
		"kubectl", "get", "pods", "pod", "deploy", "deployment/x", "svc", "endpoints", "events", "describe", "logs", "-n", "apply", "-f", "rollout", "status", "undo", "history", "restart", "set", "image", "env", "resources", "scale", "--replicas=2", "delete", "namespace", "cm", "patch", "-p", "{\"spec\":{}}", "exec", "--", "-o", "wide", "yaml", "json", "name", "-A", "-l", "app=x", "--show-labels", "--previous", "run", "--image=x:1", "config", "get-contexts", "cluster-info",
		"git", "status", "add", "-A", "commit", "-m", "msg", "log", "--oneline", "branch", "switch", "-c", "push", "origin", "main", "merge", "gh", "run", "list", "view", "--log-failed", "--log", "secret", "set", "--body", "npm", "install", "ci", "test", "mv", "restore", "--staged", "diff"}
	pick := func(list []string) string { return list[random.Intn(len(list))] }

	// A line is one to three commands joined by shell operators. Each command starts with a real name
	// (sometimes behind sudo) followed by random flags, words, paths and punctuation, so real code paths run.
	joiners := []string{" | ", " ; ", " && ", " || ", " > ", " >> "}
	line := ""
	for command := 1 + random.Intn(3); command > 0; command-- {
		parts := []string{}
		if random.Intn(3) == 0 {
			parts = append(parts, "sudo")
		}
		parts = append(parts, pick(names))
		for count := random.Intn(5); count > 0; count-- {
			switch random.Intn(7) {
			case 0, 1:
				parts = append(parts, pick(flags))
			case 2:
				parts = append(parts, pick(punctuation))
			case 3:
				parts = append(parts, pick(words))
			default:
				if len(paths) > 0 {
					parts = append(parts, pick(paths))
				}
			}
		}
		if line != "" {
			line += pick(joiners)
		}
		line += strings.Join(parts, " ")
	}

	return line
}

// keys are editor keystrokes, mixed in so the editor is exercised by random input too.
var editorKeys = []string{"a", "Z", " ", "\r", "\x7f", "\x1b[A", "\x1b[B", "\x1b[C", "\x1b[D", "\x1b[H", "\x1b[F", "\x1b[3~", "\x1b[5~", "\x1b[6~", "\x0b", "\x15", "\x0f", "\x18", "\x17", "\x1f", "\x03", "y", "n", "\x1b", "\x1b[", "\x1bO", "é", "\xc3", "\xe2\x82"}

// Random input must never crash the server, hang, or produce unbounded output.
func TestRandomInputNeverCrashesOrHangs(t *testing.T) {
	if _, err := os.Stat(challengeDir); err != nil {
		t.Skip("challenges-private is not checked out")
	}
	files := []string{}
	for _, dir := range TrackDirs(challengeDir) {
		found, _ := filepath.Glob(filepath.Join(dir, "*.yaml"))
		files = append(files, found...)
	}
	names := []string{}
	for name := range builtins {
		names = append(names, name)
	}
	sort.Strings(names)

	rounds := 300
	if os.Getenv("SIM_FUZZ") != "" {
		rounds = 5000
	}
	total := 0
	for _, file := range files {
		id := strings.TrimSuffix(filepath.Base(file), ".yaml")
		for seed := int64(1); seed <= 4; seed++ {
			sim := newSim(t)
			session, err := sim.Start(context.Background(), terminal.StartRequest{TeamID: "fuzz", ChallengeID: id, Seed: seed, PackVersion: 1})
			if err != nil {
				t.Fatal(err)
			}
			live, _ := sim.find(session.ID)
			base, _ := strconv.ParseInt(os.Getenv("SIM_FUZZ_SEED"), 10, 64)
			random := rand.New(rand.NewSource(base*1_000_003 + seed*1000 + int64(len(id))))

			for round := 0; round < rounds; round++ {
				paths := []string{}
				for path := range live.machine.FS.nodes {
					paths = append(paths, path)
					if len(paths) > 60 {
						break
					}
				}
				var input string
				switch {
				case sim.InEditor(session.ID):
					input = strings.Join([]string{editorKeys[random.Intn(len(editorKeys))], editorKeys[random.Intn(len(editorKeys))], editorKeys[random.Intn(len(editorKeys))]}, "")
				case random.Intn(10) == 0:
					garbage := make([]byte, random.Intn(40))
					random.Read(garbage)
					input = string(garbage) + "\n"
				case random.Intn(8) == 0:
					input = "sudo nano " + paths[random.Intn(len(paths))] + "\n"
				default:
					input = soup(random, paths, names) + "\n"
				}

				started := time.Now()
				out, err := sim.Input(context.Background(), session.ID, []byte(input))
				if err != nil {
					t.Fatal(err)
				}
				if elapsed := time.Since(started); elapsed > 3*time.Second {
					t.Fatalf("%s seed %d: input %q took %v", id, seed, input, elapsed)
				}
				if len(out) > 70*1024 {
					t.Fatalf("%s seed %d: input %q produced %d bytes", id, seed, input, len(out))
				}
				if live.internalErrors > 0 {
					t.Fatalf("%s seed %d: input %q caused an internal error: %s\n%s", id, seed, input, out, live.lastPanic)
				}
				total++
			}
			// Leave any open editor and make sure Verify still works on whatever state is left.
			for attempt := 0; attempt < 3 && sim.InEditor(session.ID); attempt++ {
				_, _ = sim.Input(context.Background(), session.ID, []byte("\x03\x18n"))
			}
			steps, _, _ := sim.Steps(session.ID)
			for _, step := range steps {
				if _, err := sim.Verify(context.Background(), session.ID, step.N, nil); err != nil {
					t.Fatalf("%s seed %d: Verify step %d failed on a messy machine: %v", id, seed, step.N, err)
				}
			}
			if live.internalErrors > 0 {
				t.Fatalf("%s seed %d: Verify caused an internal error", id, seed)
			}
		}
	}
	t.Logf("%d random inputs across %d challenges, no crash, no hang, no oversized output", total, len(files))
}

func TestHugeAndHostileInputIsRefusedOrHandled(t *testing.T) {
	sim := newSim(t)
	session := start(t, sim, "hostile", 3)

	if out := send(t, sim, session, strings.Repeat("a", 20000)+"\n"); !strings.Contains(out, "input too long") {
		t.Fatalf("a 20 KB paste should be refused, got %d bytes", len(out))
	}
	// Deep command substitution and a long pipeline must finish.
	deep := strings.Repeat("$(", 30) + "echo hi" + strings.Repeat(")", 30)
	send(t, sim, session, "echo "+deep+"\n")
	send(t, sim, session, "echo a"+strings.Repeat(" | cat", 200)+"\n")
	send(t, sim, session, "sleep 99999999\n")
	if _, err := sim.Start(context.Background(), terminal.StartRequest{TeamID: "x", ChallengeID: "../../etc/passwd", Seed: 1}); err == nil {
		t.Fatal("a challenge id that is a path must be rejected")
	}
	live, _ := sim.find(session.ID)
	if live.internalErrors != 0 {
		t.Fatal("hostile input caused an internal error")
	}
}

// snapshot renders everything observable about a machine, so two machines can be compared.
func snapshot(machine *Machine) string {
	lines := []string{"now=" + machine.Now.Format(time.RFC3339), "host=" + machine.Hostname}
	for name, node := range machine.FS.nodes {
		extra := ""
		for _, member := range node.Archive {
			extra += member.Name + ":" + hash(member.Content) + ","
		}
		lines = append(lines, fmt.Sprintf("fs %s dir=%v mode=%o owner=%s group=%s link=%s extra=%d content=%s %s", name, node.Dir, node.Mode, node.Owner, node.Group, node.Link, node.ExtraKB, hash(node.Content), extra))
	}
	for _, proc := range machine.Procs {
		lines = append(lines, fmt.Sprintf("proc %d ppid=%d %s %s cpu=%d state=%s unit=%s listens=%v open=%v held=%v", proc.PID, proc.PPID, proc.Name, proc.User, proc.CPU, proc.State, proc.Unit, proc.Listens, proc.HoldsOpen, proc.HoldsDeleted))
	}
	for _, name := range machine.serviceNames() {
		service := machine.Services[name]
		lines = append(lines, fmt.Sprintf("svc %s %s enabled=%v exec=%s restart=%s", name, service.Active, service.Enabled, service.Exec, service.Restart))
	}
	for _, user := range machine.Users {
		lines = append(lines, fmt.Sprintf("user %s %d %s %v home=%v", user.Name, user.UID, user.Shell, user.Groups, user.Home))
	}
	if docker := machine.Docker; docker != nil {
		for _, container := range docker.Containers {
			lines = append(lines, fmt.Sprintf("container %s id=%s image=%s state=%s exit=%d restarts=%d env=%v ports=%v mounts=%v policy=%s network=%s logs=%s", container.Name, container.ID[:12], container.Image, container.State, container.ExitCode, container.Restarts, container.Env, container.Ports, container.Mounts, container.Restart, container.Network, hash(strings.Join(container.Logs, "\n"))))
		}
		for ref, image := range docker.Images {
			lines = append(lines, fmt.Sprintf("image %s id=%s local=%v size=%d files=%d", ref, image.ID[:12], image.Local, image.SizeMB, len(image.Files)))
		}
		for name, volume := range docker.Volumes {
			lines = append(lines, fmt.Sprintf("volume %s files=%d", name, len(volume.Files)))
		}
	}
	if k := machine.K8s; k != nil {
		for _, deployment := range k.Deployments {
			lines = append(lines, fmt.Sprintf("deployment %s/%s replicas=%d rev=%d revisions=%d gen=%d hash=%s", deployment.NS, deployment.Name, deployment.Replicas, deployment.Current, len(deployment.Revisions), deployment.Generation, deployment.SpecHash))
		}
		for _, pod := range k.Pods {
			view := k.podView(pod)
			lines = append(lines, fmt.Sprintf("pod %s/%s status=%s ready=%v restarts=%d image=%s", pod.NS, pod.Name, view.Status, view.Ready, view.Restarts, pod.T.Image))
		}
		for _, service := range k.Services {
			lines = append(lines, fmt.Sprintf("service %s/%s selector=%v ports=%v", service.NS, service.Name, service.Selector, service.Ports))
		}
		for _, config := range k.ConfigMaps {
			lines = append(lines, fmt.Sprintf("configmap %s/%s data=%v", config.NS, config.Name, config.Data))
		}
	}
	if repo := machine.Repo; repo != nil {
		lines = append(lines, fmt.Sprintf("repo branch=%s branches=%v remote=%v commits=%d index=%d", repo.Branch, repo.Branches, repo.Remote, len(repo.Commits), len(repo.Index)))
		for _, run := range repo.Runs {
			lines = append(lines, fmt.Sprintf("run %d %s %s %s invalid=%q", run.ID, run.Workflow, run.Branch, run.Conclusion, run.Invalid))
		}
		for name := range repo.Secrets {
			lines = append(lines, "secret "+name)
		}
	}
	lines = append(lines, fmt.Sprintf("firewall %+v", machine.Firewall))
	for unit, journal := range machine.Journal {
		lines = append(lines, fmt.Sprintf("journal %s %d", unit, len(journal)))
	}
	sort.Strings(lines)

	return strings.Join(lines, "\n")
}

// performCommands runs only the commands of a solution (no Verify), the way a restart would see them in the log.
func (p *player) performCommands(actions []Action) {
	for _, action := range actions {
		switch {
		case action.Run != "":
			p.run(action.Run)
		case action.Set != nil:
			p.vars[action.Set.Name] = p.extract(p.run(action.Set.Run), action.Set.Extract)
		case action.Answer != nil && action.Answer.Run != "":
			p.run(action.Answer.Run)
		}
	}
}

// After a server restart, replaying seed plus command log must rebuild every team's machine exactly.
func TestReplayRebuildsEveryChallengeExactly(t *testing.T) {
	if _, err := os.Stat(solutionsDir); err != nil {
		t.Skip("challenges-private/solutions is not checked out")
	}
	files, _ := filepath.Glob(filepath.Join(solutionsDir, "*.yaml"))
	checked := 0
	for _, file := range files {
		data, _ := os.ReadFile(file)
		var solution SolutionFile
		if err := yaml.Unmarshal(data, &solution); err != nil {
			t.Fatal(err)
		}
		for seed := int64(1); seed <= 6; seed++ {
			original := newSim(t)
			team := newPlayer(t, original, "replay", solution.ID, seed)
			team.performCommands(solution.Solution)
			// Some shortcut scripts too, so unusual paths are replayed.
			live, _ := original.find(team.session.ID)
			want := snapshot(live.machine)
			log := append([]terminal.LoggedInput(nil), live.log...)

			restarted := newSim(t)
			rebuilt, err := restarted.Replay(context.Background(), terminal.StartRequest{TeamID: "replay", ChallengeID: solution.ID, Seed: seed, PackVersion: 1}, log)
			if err != nil {
				t.Fatal(err)
			}
			again, _ := restarted.find(rebuilt.ID)
			if got := snapshot(again.machine); got != want {
				wantLines, gotLines := strings.Split(want, "\n"), strings.Split(got, "\n")
				for index := range wantLines {
					if index >= len(gotLines) || wantLines[index] != gotLines[index] {
						t.Fatalf("%s seed %d: replay differs at line %d\nwant %q\ngot  %q", solution.ID, seed, index, wantLines[index], safeLine(gotLines, index))
					}
				}
				t.Fatalf("%s seed %d: replay differs in length", solution.ID, seed)
			}
			checked++
		}
	}
	t.Logf("%d machines rebuilt from seed plus command log, all identical", checked)
}

func safeLine(lines []string, index int) string {
	if index < len(lines) {
		return lines[index]
	}

	return "(missing)"
}
