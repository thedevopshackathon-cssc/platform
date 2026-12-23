package sim

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/terminal"
)

const solutionsDir = "../../../../../challenges-private/solutions"

// Action is one thing a reference solution does.
type Action struct {
	Run    string `yaml:"run"`
	Expect string `yaml:"expect"`
	Set    *struct {
		Name    string `yaml:"name"`
		Run     string `yaml:"run"`
		Extract string `yaml:"extract"`
	} `yaml:"set"`
	Answer *struct {
		Step    int    `yaml:"step"`
		Run     string `yaml:"run"`
		Extract string `yaml:"extract"`
		Value   string `yaml:"value"`
	} `yaml:"answer"`
	Do   int    `yaml:"do"`
	Keys string `yaml:"keys"` // raw keystrokes, no newline added (for nano)
}

// SolutionFile is a challenge's reference solution and its shortcut scripts.
type SolutionFile struct {
	ID        string   `yaml:"id"`
	Seeds     []int64  `yaml:"seeds"`
	Solution  []Action `yaml:"solution"`
	Shortcuts map[string]struct {
		Actions    []Action `yaml:"actions"`
		ExpectFail []int    `yaml:"expect_fail"`
	} `yaml:"shortcuts"`
	// Alternatives are other valid ways to fix a step. Each runs on a fresh machine and the listed steps must pass.
	Alternatives map[string]struct {
		Actions    []Action `yaml:"actions"`
		ExpectPass []int    `yaml:"expect_pass"`
	} `yaml:"alternatives"`
}

var promptPattern = regexp.MustCompile(`(?:\x1b\[[0-9;]*m)*(?:learner|root)@[^:\s\x1b]+(?:\x1b\[[0-9;]*m)*:(?:\x1b\[[0-9;]*m)*[^$#\n\x1b]*(?:\x1b\[[0-9;]*m)*[$#] `)

// player drives one session the way a learner would, keeping a transcript for failure messages.
type player struct {
	t          *testing.T
	sim        *Sim
	session    terminal.Session
	vars       map[string]string
	transcript strings.Builder
}

func (p *player) text(value string) string {
	for name, content := range p.vars {
		value = strings.ReplaceAll(value, "{{"+name+"}}", content)
	}
	filled, err := p.sim.Text(p.session.ID, value)
	if err != nil {
		p.t.Fatal(err)
	}

	return filled
}

func (p *player) run(command string) string {
	command = p.text(command)
	out, err := p.sim.Input(context.Background(), p.session.ID, []byte(command+"\n"))
	if err != nil {
		p.t.Fatal(err)
	}
	clean := promptPattern.ReplaceAllString(string(out), "")
	fmt.Fprintf(&p.transcript, "$ %s\n%s", command, clean)

	return clean
}

func (p *player) extract(out string, pattern string) string {
	if pattern == "" {
		return strings.TrimSpace(out)
	}
	match := regexp.MustCompile(p.text(pattern)).FindStringSubmatch(out)
	if match == nil {
		p.t.Fatalf("pattern %q found nothing in:\n%s\ntranscript:\n%s", pattern, out, p.transcript.String())
	}
	if len(match) > 1 {
		return match[1]
	}

	return match[0]
}

func (p *player) verify(step int, answer string) bool {
	var given *string
	if answer != "" {
		given = &answer
	}
	result, err := p.sim.Verify(context.Background(), p.session.ID, step, given)
	if err != nil {
		p.t.Fatalf("step %d: %v", step, err)
	}
	fmt.Fprintf(&p.transcript, "[verify %d %q -> %v]\n", step, answer, result.Passed)

	return result.Passed
}

func (p *player) perform(actions []Action) {
	for _, action := range actions {
		switch {
		case action.Run != "":
			out := p.run(action.Run)
			if action.Expect != "" && !strings.Contains(out, action.Expect) {
				p.t.Fatalf("expected %q in output of %q, got:\n%s", action.Expect, action.Run, out)
			}
		case action.Set != nil:
			p.vars[action.Set.Name] = p.extract(p.run(action.Set.Run), action.Set.Extract)
		case action.Answer != nil:
			value := action.Answer.Value
			if value == "" {
				value = p.extract(p.run(action.Answer.Run), action.Answer.Extract)
			}
			value = p.text(value)
			if !p.verify(action.Answer.Step, value) {
				p.t.Fatalf("answer step %d rejected %q\ntranscript:\n%s", action.Answer.Step, value, p.transcript.String())
			}
		case action.Keys != "":
			out, err := p.sim.Input(context.Background(), p.session.ID, []byte(p.text(action.Keys)))
			if err != nil {
				p.t.Fatal(err)
			}
			fmt.Fprintf(&p.transcript, "[keys %q]\n%s", action.Keys, ansiPattern.ReplaceAllString(string(out), ""))
		case action.Do > 0:
			if !p.verify(action.Do, "") {
				p.t.Fatalf("do step %d did not pass\ntranscript:\n%s", action.Do, p.transcript.String())
			}
		}
	}
}

func newPlayer(t *testing.T, sim *Sim, team string, id string, seed int64) *player {
	t.Helper()
	session, err := sim.Start(context.Background(), terminal.StartRequest{TeamID: team, ChallengeID: id, Seed: seed, PackVersion: 1})
	if err != nil {
		t.Fatal(err)
	}

	return &player{t: t, sim: sim, session: session, vars: map[string]string{}}
}

func TestEveryChallengeSolutionAndShortcuts(t *testing.T) {
	if _, err := os.Stat(solutionsDir); err != nil {
		t.Skip("challenges-private/solutions is not checked out")
	}
	files, _ := filepath.Glob(filepath.Join(solutionsDir, "*.yaml"))
	sort.Strings(files)
	if len(files) == 0 {
		t.Fatal("no solution files found")
	}

	for _, file := range files {
		data, _ := os.ReadFile(file)
		var solution SolutionFile
		if err := yaml.Unmarshal(data, &solution); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		challenge, err := LoadChallenge(challengeDir, solution.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(solution.Seeds) == 0 {
			solution.Seeds = []int64{1, 2, 3, 5, 8, 13, 21}
		}
		// SIM_SEEDS=60 plays every challenge with seeds 1 to 60, to catch values that only break for some teams.
		if count, _ := strconv.Atoi(os.Getenv("SIM_SEEDS")); count > 0 {
			solution.Seeds = nil
			for seed := 1; seed <= count; seed++ {
				solution.Seeds = append(solution.Seeds, int64(seed))
			}
		}

		t.Run(solution.ID, func(t *testing.T) {
			sim := newSim(t)

			// The challenge file names its shortcut scripts; each must exist in the solution file.
			raw, _ := os.ReadFile(filepath.Join(challengeDir, solution.ID+".yaml"))
			var named struct {
				Tests struct {
					Shortcuts []string `yaml:"shortcuts"`
				} `yaml:"tests"`
			}
			_ = yaml.Unmarshal(raw, &named)
			for _, name := range named.Tests.Shortcuts {
				if _, found := solution.Shortcuts[name]; !found {
					t.Errorf("shortcut %q is listed in the challenge but has no script", name)
				}
			}

			for _, seed := range solution.Seeds {
				// 1. Every do step fails on the broken starting machine, and a wrong answer never passes.
				fresh := newPlayer(t, sim, fmt.Sprintf("fresh-%d", seed), solution.ID, seed)
				for _, step := range challenge.Steps {
					answer := ""
					if step.Kind == "answer" {
						answer = "zzz-wrong"
					}
					if fresh.verify(step.N, answer) {
						t.Fatalf("seed %d: step %d passes on the starting machine", seed, step.N)
					}
				}

				// 2. The reference solution passes every step and earns every point.
				team := newPlayer(t, sim, fmt.Sprintf("solve-%d", seed), solution.ID, seed)
				team.perform(solution.Solution)
				steps, points, _ := sim.Steps(team.session.ID)
				for _, step := range steps {
					if !step.Passed {
						t.Fatalf("seed %d: step %d not done after the solution\n%s", seed, step.N, team.transcript.String())
					}
				}
				if points != challenge.Points {
					t.Fatalf("seed %d: %d points, want %d", seed, points, challenge.Points)
				}

				// 3b. Each alternative valid fix makes the listed steps pass.
				for name, alternative := range solution.Alternatives {
					other := newPlayer(t, sim, fmt.Sprintf("alt-%s-%d", name, seed), solution.ID, seed)
					other.perform(alternative.Actions)
					for _, step := range alternative.ExpectPass {
						if !other.verify(step, "") {
							t.Fatalf("seed %d: alternative %s does not pass step %d\n%s", seed, name, step, other.transcript.String())
						}
					}
				}

				// 3. Each shortcut leaves the listed steps failing.
				for name, shortcut := range solution.Shortcuts {
					lazy := newPlayer(t, sim, fmt.Sprintf("lazy-%s-%d", name, seed), solution.ID, seed)
					lazy.perform(shortcut.Actions)
					for _, step := range shortcut.ExpectFail {
						if lazy.verify(step, "") {
							t.Fatalf("seed %d: shortcut %s passes step %d\n%s", seed, name, step, lazy.transcript.String())
						}
					}
				}
			}
		})
	}
}

// 150 teams play the 12 challenges at once (about 12 teams on each), the Round 1 design target.
// Run with -race to prove the locking is right.
func TestOneHundredFiftyTeamsPlayMixedChallenges(t *testing.T) {
	if _, err := os.Stat(solutionsDir); err != nil {
		t.Skip("challenges-private/solutions is not checked out")
	}
	files, _ := filepath.Glob(filepath.Join(solutionsDir, "*.yaml"))
	sort.Strings(files)
	solutions := []SolutionFile{}
	for _, file := range files {
		data, _ := os.ReadFile(file)
		var solution SolutionFile
		if err := yaml.Unmarshal(data, &solution); err != nil {
			t.Fatal(err)
		}
		solutions = append(solutions, solution)
	}

	sim := newSim(t)
	const teams = 150
	players := make([]*player, teams)
	started := time.Now()
	for team := 0; team < teams; team++ {
		players[team] = newPlayer(t, sim, fmt.Sprintf("team-%d", team), solutions[team%len(solutions)].ID, int64(1000+team))
	}
	startTime := time.Since(started)

	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	solved := time.Now()
	var group sync.WaitGroup
	for team := 0; team < teams; team++ {
		group.Add(1)
		go func(index int) {
			defer group.Done()
			players[index].perform(solutions[index%len(solutions)].Solution)
		}(team)
	}
	group.Wait()

	finished := 0
	for index, player := range players {
		steps, points, _ := sim.Steps(player.session.ID)
		info, err := sim.Preview(solutions[index%len(solutions)].ID, int64(1000+index))
		if err != nil {
			t.Fatal(err)
		}
		complete := true
		for _, step := range steps {
			complete = complete && step.Passed
		}
		if complete && points == info.Points {
			finished++
		}
	}
	if finished != teams {
		t.Fatalf("only %d of %d teams finished with full points", finished, teams)
	}

	var after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&after)
	t.Logf("started %d sessions in %v (%.1f ms each)", teams, startTime, float64(startTime.Microseconds())/1000/teams)
	t.Logf("150 teams solved their challenges concurrently in %v", time.Since(solved))
	t.Logf("heap after: %d MB for %d live sessions (%d KB each)", after.HeapAlloc/1024/1024, teams, after.HeapAlloc/1024/teams)
}
