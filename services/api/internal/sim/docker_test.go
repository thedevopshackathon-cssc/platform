package sim

import (
	"strings"
	"testing"
)

// The Docker engine behaves like the real one where beginners look: the messages, the states and the order of faults.
func TestDockerMessagesAndStates(t *testing.T) {
	sim := newSim(t)
	team := newPlayer(t, sim, "docker", "docker-ports-volumes-and-permissions", 3)
	live, _ := sim.find(team.session.ID)
	app := live.values["app_name"]
	other := live.values["other_name"]
	hostPort := live.values["host_port"]
	appPort := live.values["app_port"]
	tag := live.values["tag"]
	dataDir := live.values["data_dir"]

	expectIn := func(label string, output string, wanted ...string) {
		t.Helper()
		for _, text := range wanted {
			if !strings.Contains(output, text) {
				t.Fatalf("%s: want %q in:\n%s", label, text, output)
			}
		}
	}

	// A container left in the Created state shows up in docker ps -a but not in docker ps.
	expectIn("ps hides created", team.run("docker ps"), other)
	if strings.Contains(team.run("docker ps"), app) {
		t.Fatal("docker ps must not list a created container")
	}
	expectIn("ps -a shows it", team.run("docker ps -a"), app, "Created")

	// The name is taken, so a new run is refused with the real wording.
	expectIn("name conflict", team.run("docker run -d --name "+app+" gcpd/case-archive:"+tag), "is already in use by container")
	team.run("docker rm " + app)

	// The port is taken by another container.
	expectIn("port in use", team.run("docker run -d --name "+app+" -p "+hostPort+":"+appPort+" gcpd/case-archive:"+tag), "port is already allocated")
	// The failed attempt leaves a Created container behind, as the real engine does.
	expectIn("left behind", team.run("docker ps -a"), app, "Created")
	team.run("docker rm " + app)

	// Unknown images: the two real messages.
	expectIn("no such repo", team.run("docker run -d nosuchimage:1"), "pull access denied")
	expectIn("no such tag", team.run("docker pull gcpd/case-archive:99.9"), "manifest for gcpd/case-archive:99.9 not found")

	// The folder is owned by root and the program runs as a normal user.
	team.run("docker run -d --name " + app + " -p 8999:" + appPort + " -v /srv/" + dataDir + ":/data gcpd/case-archive:" + tag)
	expectIn("exited", team.run("docker ps -a"), "Exited (1)")
	expectIn("permission error", team.run("docker logs "+app), "PermissionError")
	expectIn("exit code", team.run("docker inspect -f '{{.State.ExitCode}}' "+app), "1")
	team.run("sudo chown -R learner:learner /srv/" + dataDir)
	team.run("docker start " + app)
	expectIn("running now", team.run("docker ps"), app, "0.0.0.0:8999->"+appPort+"/tcp")
	expectIn("page", team.run("curl -s http://localhost:8999"), "<h1>")

	// A manual stop is final even with a restart policy.
	team.run("docker update --restart always " + app)
	team.run("docker stop " + app)
	team.run("sleep 10")
	if strings.Contains(team.run("docker ps"), app) {
		t.Fatal("a container stopped by hand must stay stopped")
	}
}

// A container that crashes comes back by itself when its restart policy says so, and the count goes up.
func TestDockerRestartPolicy(t *testing.T) {
	sim := newSim(t)
	team := newPlayer(t, sim, "docker", "docker-the-container-that-vanishes", 5)
	live, _ := sim.find(team.session.ID)
	app := live.values["app_name"]
	team.run("docker update --restart on-failure " + app)
	team.run("sleep 8")
	count := team.run("docker inspect -f '{{.RestartCount}}' " + app)
	if strings.TrimSpace(count) == "0" || strings.TrimSpace(count) == "" {
		t.Fatalf("a crashing container with on-failure should have been restarted, count %q", count)
	}
	if !strings.Contains(team.run("docker ps -a"), "Restarting") && !strings.Contains(team.run("docker ps -a"), "Exited") {
		t.Fatal("a crash looping container shows as Restarting or Exited")
	}
}

// Without the docker group, the daemon socket is closed to the learner, with the real message.
func TestDockerNeedsTheGroup(t *testing.T) {
	sim := newSim(t)
	team := newPlayer(t, sim, "docker", "docker-the-container-that-vanishes", 2)
	live, _ := sim.find(team.session.ID)
	user := live.machine.FindUser("learner")
	kept := user.Groups[:0]
	for _, group := range user.Groups {
		if group != "docker" {
			kept = append(kept, group)
		}
	}
	user.Groups = kept
	if output := team.run("docker ps"); !strings.Contains(output, "permission denied while trying to connect to the Docker daemon socket") {
		t.Fatalf("expected the socket permission error, got %q", output)
	}
	if output := team.run("sudo docker ps"); !strings.Contains(output, "CONTAINER ID") {
		t.Fatalf("sudo docker ps should work, got %q", output)
	}
}

// docker compose reads the file, so a YAML mistake is reported with a line number, and missing variables warn.
func TestDockerComposeFileProblems(t *testing.T) {
	sim := newSim(t)
	team := newPlayer(t, sim, "docker", "docker-compose-cant-reach-the-database", 4)
	live, _ := sim.find(team.session.ID)
	project := live.values["proj"]
	team.run("cd /home/learner/" + project)
	team.run("printf 'services:\\n  web:\\n   image: redis:7\\n    ports: [\"1:1\"]\\n' > docker-compose.yml")
	if output := team.run("docker compose up -d"); !strings.Contains(output, "yaml: line") {
		t.Fatalf("a broken file must be reported with its line, got %q", output)
	}
	team.run("printf 'services:\\n  web:\\n    image: redis:7\\n    environment:\\n      KEY: ${NOT_SET_ANYWHERE}\\n' > docker-compose.yml")
	if output := team.run("docker compose up -d"); !strings.Contains(output, `The "NOT_SET_ANYWHERE" variable is not set`) {
		t.Fatalf("a missing variable must warn, got %q", output)
	}
	team.run("rm docker-compose.yml")
	if output := team.run("docker compose up -d"); !strings.Contains(output, "no configuration file provided") {
		t.Fatalf("no file must say so, got %q", output)
	}
}
