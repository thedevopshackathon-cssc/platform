package sim

import (
	"context"
	"strings"
	"testing"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/terminal"
)

// everyday lists commands people type all the time, with text the answer must contain.
// Each group runs in one session, in order, so later lines can use earlier ones.
var everyday = []struct {
	name  string
	lines []struct{ line, want string }
}{
	{"clear and history", []struct{ line, want string }{
		{"echo one", "one"},
		{"history", "echo one"},
		{"history 2", "history 2"},
		{"history -c", ""},
		{"echo $?", "0"},
		{"false", ""},
		{"echo $?", "1"},
	}},
	{"aliases and prompt", []struct{ line, want string }{
		{"ll", "total"},
		{"la", ".bashrc"},
		{"alias gs='echo status'", ""},
		{"gs", "status"},
		{"alias", "alias gs='echo status'"},
		{"unalias gs", ""},
		{"gs", "command not found"},
	}},
	{"sudo shells", []struct{ line, want string }{
		{"su", "Authentication failure"},
		{"sudo -i", ""},
		{"whoami", "root"},
		{"pwd", "/root"},
		{"exit", ""},
		{"whoami", "learner"},
		{"sudo su -", ""},
		{"id -un", "root"},
		{"exit", ""},
		{"sudo bash", ""},
		{"whoami", "root"},
		{"exit", ""},
		{"sudo whoami", "root"},
		{"sudo !!", "sudo whoami"},
	}},
	{"variables and loops", []struct{ line, want string }{
		{"NAME=gotham", ""},
		{"echo $NAME", "gotham"},
		{"echo ${NAME}-city", "gotham-city"},
		{"export PORT=8080", ""},
		{"echo $PORT", "8080"},
		{"for n in 1 2 3; do echo item$n; done", "item3"},
		{"for f in /etc/*.conf; do echo $f; done", "/etc/"},
		{"if test -d /etc; then echo yes; else echo no; fi", "yes"},
		{"if [ -f /nope ]; then echo yes; else echo no; fi", "no"},
		{"[ 3 -gt 2 ] && echo bigger", "bigger"},
		{"for i in 1 2; do", "one line"},
	}},
	{"text tools", []struct{ line, want string }{
		{"printf 'b 2\\na 1\\nb 2\\nc 3\\n' > data.txt", ""},
		{"sort data.txt", "a 1"},
		{"sort -r data.txt | head -1", "c 3"},
		{"sort data.txt | uniq", "c 3"},
		{"sort data.txt | uniq -c", "2 b 2"},
		{"sort -u data.txt | wc -l", "3"},
		{"awk '{print $2}' data.txt", "3"},
		{"awk '{print $1, $2}' data.txt", "a 1"},
		{"cut -d' ' -f1 data.txt", "c"},
		{"cut -c1 data.txt", "a"},
		{"wc data.txt", "data.txt"},
		{"wc -w data.txt", "8"},
		{"wc -c data.txt", "data.txt"},
		{"cat data.txt | wc -l", "4"},
		{"grep -n b data.txt", "1:b 2"},
		{"grep -c b data.txt", "2"},
		{"grep -v b data.txt", "a 1"},
		{"grep -w a data.txt", "a 1"},
		{"grep -o '[0-9]' data.txt | head -1", "2"},
		{"grep -l b data.txt", "data.txt"},
		{"grep -rn 'c 3' .", "data.txt:4"},
		{"grep -i B data.txt | head -1", "b 2"},
		{"grep -A1 a data.txt", "b 2"},
		{"grep -e a -e c data.txt", "c 3"},
		{"grep b data.txt /etc/hostname", "data.txt:b 2"},
		{"tac data.txt | head -1", "c 3"},
		{"nl data.txt | head -1", "1"},
		{"rev data.txt | head -1", "2 b"},
		{"seq 3", "3"},
		{"seq 2 4 | tail -1", "4"},
		{"head -n 1 data.txt", "b 2"},
		{"tail -n 1 data.txt", "c 3"},
		{"echo a b c | xargs -n1 echo", "c"},
		{"echo data.txt | xargs cat | head -1", "b 2"},
		{"basename /var/log/syslog", "syslog"},
		{"dirname /var/log/syslog", "/var/log"},
		{"md5sum data.txt", "data.txt"},
		{"echo hi | base64", "aGkK"},
		{"echo aGkK | base64 -d", "hi"},
		{"stat data.txt", "Size:"},
		{"realpath data.txt", "/home/learner/data.txt"},
		{"diff data.txt data.txt", ""},
		{"expr 2 + 3", "5"},
		{"tree /etc | tail -1", "files"},
	}},
	{"system info", []struct{ line, want string }{
		{"uptime", "load average"},
		{"free -h", "Mem:"},
		{"free -m", "Mem:"},
		{"nproc", "2"},
		{"who", "learner"},
		{"w", "USER"},
		{"last", "learner"},
		{"lsblk", "sda"},
		{"mount", "ext4"},
		{"dmesg", "not permitted"},
		{"sudo dmesg", "Linux version"},
		{"timedatectl", "Time zone"},
		{"hostnamectl", "Ubuntu"},
		{"lsb_release -a", "jammy"},
		{"uname -a", "Linux"},
		{"df -h", "Filesystem"},
	}},
	{"packages and missing tools", []struct{ line, want string }{
		{"apt update", "Permission denied"},
		{"sudo apt update", "Reading package lists"},
		{"sudo apt install htop", "Temporary failure"},
		{"sudo apt install nginx", "already the newest"},
		{"git status", "not a git repository"},
		{"python3 --version", ""},
		{"htop", "not found"},
		{"dpkg -l", "nginx"},
		{"ls --help", "Usage: ls"},
		{"which ls", "/usr/bin/ls"},
		{"which sudo", "/usr/bin/sudo"},
		{"type sudo", "sudo is /usr/bin/sudo"},
		{"command -v sudo", "/usr/bin/sudo"},
		{"type cd", ""},
	}},
	{"files", []struct{ line, want string }{
		{"mkdir -p a/b/c", ""},
		{"touch a/b/c/f.txt", ""},
		{"ls -R a", "f.txt"},
		{"cd a && pwd", "/home/learner/a"},
		{"cd - ", ""},
		{"cd ~ && pwd", "/home/learner"},
		{"rmdir a/b/c", "Directory not empty"},
		{"echo hello > hi.txt && cat hi.txt", "hello"},
		{"echo more >> hi.txt && cat hi.txt", "more"},
		{"cp hi.txt hi2.txt && ls hi2.txt", "hi2.txt"},
		{"mv hi2.txt hi3.txt && ls hi3.txt", "hi3.txt"},
		{"ln -s hi.txt link.txt && readlink link.txt", "hi.txt"},
		{"find . -name '*.txt' | wc -l", "4"},
		{"find . -type f -name hi.txt", "./hi.txt"},
		{"chmod 600 hi.txt && ls -l hi.txt", "-rw-------"},
		{"chmod +x hi.txt && ls -l hi.txt", "-rwx"},
		{"ls -la | head -3", "total"},
		{"du -sh .", "."},
		{"cat /etc/passwd | grep learner", "learner"},
		{"head -n 2 /etc/passwd", "root"},
		{"cat nothing", "No such file"},
		{"rm -rf a hi3.txt && ls", "link.txt"},
		{"touch .hidden && ls -a | grep hidden", ".hidden"},
		{"echo $HOME", "/home/learner"},
		{"echo ~", "/home/learner"},
		{"echo $PATH", "/usr/bin"},
		{"date +%Y", "20"},
		{"sleep 1 && echo done", "done"},
		{"id", "uid=1000"},
		{"groups", "learner"},
		{"env | grep HOME", "HOME="},
		{"printenv HOME", "/home/learner"},
	}},
}

func TestEverydayCommands(t *testing.T) {
	for _, group := range everyday {
		group := group
		t.Run(group.name, func(t *testing.T) {
			sim := newSim(t)
			session := start(t, sim, "everyday-"+group.name, 7)
			for _, step := range group.lines {
				out := send(t, sim, session, step.line+"\n")
				if !strings.Contains(out, step.want) {
					t.Errorf("%q: want %q in output, got %q", step.line, step.want, out)
				}
				if strings.Contains(out, "internal error") {
					t.Errorf("%q crashed: %q", step.line, out)
				}
			}
		})
	}
}

// clear must send the screen-clear codes, which the helper above hides.
func TestClearSendsTheScreenClearCodes(t *testing.T) {
	sim := newSim(t)
	session := start(t, sim, "clear-1", 7)
	out, err := sim.Input(context.Background(), session.ID, []byte("clear\n"))
	if err != nil || !strings.Contains(string(out), "\x1b[H\x1b[2J") {
		t.Fatalf("clear should send the clear codes, got %q (%v)", out, err)
	}
}

// Invisible characters must not change what a typed command means.
func TestInvisibleCharactersAreIgnoredWhileTyping(t *testing.T) {
	_, _, line := newTerminal(t)
	for _, typed := range []string{"ls\u200b /etc\r", "su\u00addo whoami\r", "sudo\u00a0whoami\r", "\u200dsudo whoami\r"} {
		out, delivered := typeKeys(t, line, typed)
		if strings.Contains(out, "command not found") {
			t.Fatalf("%q should run, got %q (delivered %q)", typed, out, delivered)
		}
	}
}

// A command name that cannot be found is shown escaped when it hides an invisible character.
func TestHiddenCharactersShowInNotFound(t *testing.T) {
	sim := newSim(t)
	session := start(t, sim, "hidden", 7)
	out := send(t, sim, session, "ls\u200b /etc\n")
	if !strings.Contains(out, "ls\\u200b") {
		t.Fatalf("the hidden character should be visible in the message, got %q", out)
	}
}

// Pressing Escape must not eat the next key.
func TestEscapeDoesNotEatTheNextKey(t *testing.T) {
	_, _, line := newTerminal(t)
	out, delivered := typeKeys(t, line, "\x1bls /etc\r")
	if len(delivered) != 1 || delivered[0] != "ls /etc\n" || strings.Contains(out, "command not found") {
		t.Fatalf("Escape then ls should run ls, got %q delivered %q", out, delivered)
	}
}

func TestMistypedSubcommandsGetTheHintRealToolsGive(t *testing.T) {
	sim := newSim(t)
	session, err := sim.Start(context.Background(), terminal.StartRequest{TeamID: "typo-team", ChallengeID: "cicd-the-workflow-that-never-starts", Seed: 5, PackVersion: 1})
	if err != nil {
		t.Fatal(err)
	}

	send(t, sim, session, "cd press-site\n")

	cases := []struct {
		line string
		want []string
	}{
		{"gh run lsit", []string{`unknown command "lsit" for "gh run"`, "Did you mean this?", "list", "Usage:  gh run"}},
		{"gh runn list", []string{`unknown command "runn" for "gh"`, "run"}},
		{"git stauts", []string{"'stauts' is not a git command", "The most similar command is", "status"}},
		{"git comit -m x", []string{"The most similar command is", "commit"}},
		{"gh run list", []string{"no runs found"}},
	}
	for _, step := range cases {
		out := send(t, sim, session, step.line+"\n")
		for _, want := range step.want {
			if !strings.Contains(out, want) {
				t.Errorf("%q: want %q in %q", step.line, want, out)
			}
		}
	}

	// The same for kubectl, on a challenge that has a cluster.
	cluster, err := sim.Start(context.Background(), terminal.StartRequest{TeamID: "typo-team-k8s", ChallengeID: "k8s-the-pod-that-wont-run", Seed: 5, PackVersion: 1})
	if err != nil {
		t.Fatal(err)
	}

	for line, want := range map[string]string{"kubectl gte pods": "get", "kubectl dscribe pod x": "describe", "kubectl zzzzzz": "unknown command"} {
		out := send(t, sim, cluster, line+"\n")
		if !strings.Contains(out, want) {
			t.Errorf("%q: want %q in %q", line, want, out)
		}
	}
}
