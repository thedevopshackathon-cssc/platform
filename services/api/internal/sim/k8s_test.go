package sim

import (
	"strings"
	"testing"
)

// Pods show what a real cluster shows, and a rollout keeps the old pods until the new ones are ready.
func TestKubernetesStatesAndRollouts(t *testing.T) {
	sim := newSim(t)
	team := newPlayer(t, sim, "k8s", "k8s-the-pod-that-wont-run", 6)
	live, _ := sim.find(team.session.ID)
	namespace, web, api, worker := live.values["ns"], live.values["web"], live.values["api"], live.values["worker"]
	need := func(label string, output string, wanted ...string) {
		t.Helper()
		for _, text := range wanted {
			if !strings.Contains(output, text) {
				t.Fatalf("%s: want %q in:\n%s", label, text, output)
			}
		}
	}

	pods := team.run("kubectl get pods -n " + namespace)
	need("statuses", pods, "ImagePullBackOff", "CrashLoopBackOff", "Pending", "Completed", "Running")
	need("describe shows the pull error", team.run("kubectl describe pod -n "+namespace+" $(kubectl get pods -n "+namespace+" -o name | grep "+web+" | head -1 | cut -d/ -f2)"), "Failed to pull image", "ErrImagePull")
	need("events show the schedule failure", team.run("kubectl get events -n "+namespace), "FailedScheduling", "Insufficient memory")
	need("logs of the crash", team.run("kubectl logs deployment/"+api+" -n "+namespace), "required setting")
	need("logs of a pod that never started", team.run("kubectl logs deployment/"+web+" -n "+namespace), "waiting to start")
	need("a missing namespace", team.run("kubectl get pods -n nowhere"), "No resources found")
	need("a missing pod", team.run("kubectl logs nopod -n "+namespace), "not found")
	need("edit is explained", team.run("kubectl edit deployment "+worker), "not available in this lab terminal")

	// Scaling to zero removes the pods, back to one creates a fresh one.
	team.run("kubectl scale deployment/" + worker + " --replicas=0 -n " + namespace)
	if strings.Contains(team.run("kubectl get pods -n "+namespace), worker+"-") {
		t.Fatal("scaled to zero must remove the pods")
	}
	team.run("kubectl scale deployment/" + worker + " --replicas=1 -n " + namespace)
	need("a new pod", team.run("kubectl get pods -n "+namespace), worker+"-")
}

// A bad release leaves the old pods serving, and an undo brings the good version back at once.
func TestKubernetesStuckRolloutKeepsServing(t *testing.T) {
	sim := newSim(t)
	team := newPlayer(t, sim, "k8s", "k8s-the-rollout-that-went-wrong", 2)
	live, _ := sim.find(team.session.ID)
	namespace, dep, port := live.values["ns"], live.values["dep"], live.values["node_port"]
	if !strings.Contains(team.run("curl -s http://localhost:"+port), live.values["real_word"]) {
		t.Fatal("the old pods must keep serving the right page while the release is stuck")
	}
	status := team.run("kubectl rollout status deployment/" + dep + " -n " + namespace)
	if !strings.Contains(status, "1 out of 3 new replicas have been updated") || !strings.Contains(status, "timed out") {
		t.Fatalf("a stuck rollout must say so, got:\n%s", status)
	}
	team.run("kubectl rollout undo deployment/" + dep + " -n " + namespace)
	team.run("kubectl rollout status deployment/" + dep + " -n " + namespace)
	if pods := team.run("kubectl get pods -n " + namespace); strings.Contains(pods, "ImagePullBackOff") {
		t.Fatalf("after the undo no pod may be stuck, got:\n%s", pods)
	}
	history := team.run("kubectl rollout history deployment/" + dep + " -n " + namespace)
	if !strings.Contains(history, "REVISION") || !strings.Contains(history, "3") {
		t.Fatalf("the undo makes a new revision, got:\n%s", history)
	}
}
