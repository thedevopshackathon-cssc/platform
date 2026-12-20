package sim

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestPrintSolution is a helper for manual testing, not a check. Run it with HK_PRINT_SOLUTION=challenge-id:seed (the seed of a
// team is in the terminal_sessions table) and it prints what to type for that team: every command with the team's own values,
// and every answer, in the order of the reference solution.
func TestPrintSolution(t *testing.T) {
	target := os.Getenv("HK_PRINT_SOLUTION")
	if target == "" {
		t.Skip("set HK_PRINT_SOLUTION=challenge-id:seed to print a solution")
	}

	id, seedText, _ := strings.Cut(target, ":")
	seed, err := strconv.ParseInt(seedText, 10, 64)
	if err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(filepath.Join(solutionsDir, id+".yaml"))
	if err != nil {
		t.Fatal(err)
	}

	var file SolutionFile
	if err := yaml.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}

	sim := newSim(t)
	player := newPlayer(t, sim, "print-"+id, id, seed)
	var lines []string

	for _, action := range file.Solution {
		switch {
		case action.Run != "":
			lines = append(lines, "RUN    "+player.text(action.Run))
			player.perform([]Action{action})
		case action.Set != nil:
			player.perform([]Action{action})
		case action.Answer != nil:
			value := action.Answer.Value
			if value == "" {
				value = player.extract(player.run(action.Answer.Run), action.Answer.Extract)
			}

			value = player.text(value)
			lines = append(lines, fmt.Sprintf("ANSWER step %d: %s", action.Answer.Step, value))

			if !player.verify(action.Answer.Step, value) {
				t.Fatalf("step %d rejected %q", action.Answer.Step, value)
			}
		case action.Keys != "":
			lines = append(lines, fmt.Sprintf("KEYS   %q", player.text(action.Keys)))
			player.perform([]Action{action})
		case action.Do > 0:
			lines = append(lines, fmt.Sprintf("CHECK  step %d", action.Do))
			player.perform([]Action{action})
		}
	}

	path := filepath.Join(os.TempDir(), "hk-solution-"+id+".txt")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Logf("wrote %s", path)
}
