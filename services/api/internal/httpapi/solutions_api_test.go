package httpapi

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"gopkg.in/yaml.v3"

	simterminal "github.com/thedevopshackathon-cssc/platform/services/api/internal/terminal"
)

const solutionsDir = "../../../../../challenges-private/solutions"

type apiAction struct {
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
	Keys string `yaml:"keys"`
}

type apiSolution struct {
	ID        string      `yaml:"id"`
	Solution  []apiAction `yaml:"solution"`
	Shortcuts map[string]struct {
		Actions    []apiAction `yaml:"actions"`
		ExpectFail []int       `yaml:"expect_fail"`
	} `yaml:"shortcuts"`
	Alternatives map[string]struct {
		Actions    []apiAction `yaml:"actions"`
		ExpectPass []int       `yaml:"expect_pass"`
	} `yaml:"alternatives"`
}

// sendRaw types keystrokes that finish by leaving nano, and waits for the shell prompt.
func (term *terminal) sendRaw(keys string) string {
	term.t.Helper()
	if err := term.conn.Write(term.ctx, websocket.MessageBinary, []byte(keys)); err != nil {
		term.t.Fatal(err)
	}

	return term.read("$ ")
}

// apiPlayer plays one team's machine through the real api: the terminal over a WebSocket and Verify over HTTP.
type apiPlayer struct {
	t          *testing.T
	team       *client
	term       *terminal
	id         string
	text       func(string) string
	vars       map[string]string
	transcript strings.Builder
}

func (p *apiPlayer) fill(value string) string {
	for name, content := range p.vars {
		value = strings.ReplaceAll(value, "{{"+name+"}}", content)
	}

	return p.text(value)
}

func (p *apiPlayer) run(command string) string {
	command = p.fill(command)
	if strings.HasPrefix(command, "nano ") || strings.HasPrefix(command, "sudo nano ") {
		// Opening nano does not return to the prompt: wait for its footer, and the next action sends the keys.
		out := p.term.sendKeys(command+"\r", "Go To Line")
		fmt.Fprintf(&p.transcript, "$ %s\n[nano opened]\n", command)

		return out
	}
	out := p.term.run(command)
	fmt.Fprintf(&p.transcript, "$ %s\n%s\n", command, out)

	return out
}

func (p *apiPlayer) extract(out string, pattern string) string {
	if pattern == "" {
		return strings.TrimSpace(out)
	}
	match := regexp.MustCompile(p.fill(pattern)).FindStringSubmatch(out)
	if match == nil {
		p.t.Fatalf("pattern %q found nothing in %q\n%s", pattern, out, p.transcript.String())
	}
	if len(match) > 1 {
		return match[1]
	}

	return match[0]
}

func (p *apiPlayer) verify(step int, answer string) bool {
	var body any
	if answer != "" {
		body = map[string]any{"answer": answer}
	}
	// The verify limiter allows a short burst, so give it room between attempts.
	time.Sleep(550 * time.Millisecond)
	status, result, _ := p.team.call("POST", fmt.Sprintf("/challenges/%s/steps/%d/verify", p.id, step), body)
	if status != 200 {
		p.t.Fatalf("verify step %d: status %d %v", step, status, result)
	}
	passed, _ := result["passed"].(bool)
	fmt.Fprintf(&p.transcript, "[verify %d %q -> %v]\n", step, answer, passed)

	return passed
}

func (p *apiPlayer) perform(actions []apiAction) {
	for _, action := range actions {
		switch {
		case action.Run != "":
			out := p.run(action.Run)
			if action.Expect != "" && !strings.Contains(out, action.Expect) {
				p.t.Fatalf("expected %q in the output of %q, got %q", action.Expect, action.Run, out)
			}
		case action.Set != nil:
			p.vars[action.Set.Name] = p.extract(p.run(action.Set.Run), action.Set.Extract)
		case action.Answer != nil:
			value := action.Answer.Value
			if value == "" {
				value = p.extract(p.run(action.Answer.Run), action.Answer.Extract)
			}
			value = p.fill(value)
			if !p.verify(action.Answer.Step, value) {
				p.t.Fatalf("step %d rejected the answer %q\n%s", action.Answer.Step, value, p.transcript.String())
			}
		case action.Keys != "":
			fmt.Fprintf(&p.transcript, "[keys %q]\n", action.Keys)
			p.term.sendRaw(p.fill(action.Keys))
		case action.Do > 0:
			if !p.verify(action.Do, "") {
				p.t.Fatalf("do step %d did not pass\n%s", action.Do, p.transcript.String())
			}
		}
	}
}

func TestEveryChallengeThroughTheApi(t *testing.T) {
	if _, err := os.Stat(solutionsDir); err != nil {
		t.Skip("challenges-private/solutions is not checked out")
	}
	files, _ := filepath.Glob(filepath.Join(solutionsDir, "*.yaml"))
	sort.Strings(files)
	solutions := []apiSolution{}
	ids := []string{}
	for _, file := range files {
		data, _ := os.ReadFile(file)
		var solution apiSolution
		if err := yaml.Unmarshal(data, &solution); err != nil {
			t.Fatal(err)
		}
		solutions = append(solutions, solution)
		ids = append(ids, solution.ID)
	}

	relaxLimits = true
	t.Cleanup(func() { relaxLimits = false })
	database := newDatabase(t)
	harness := start(t, database)
	admin := harness.loginAdmin()
	status, body, _ := admin.call("POST", "/admin/releases", map[string]any{"round": 1, "challengeIds": ids, "confirm": true}, "Idempotency-Key", "release-key-all")
	expect(t, status, 201, body)
	admin.call("POST", "/admin/rounds/1/start", nil)

	counter := 0
	newPlayer := func(t *testing.T, id string) *apiPlayer {
		t.Helper()
		counter++

		return newAPIPlayer(t, harness, admin, id, fmt.Sprintf("Team %d", counter), fmt.Sprintf("team%d@example.test", counter))
	}

	for _, solution := range solutions {
		solution := solution
		t.Run(solution.ID, func(t *testing.T) {
			// Happy path: the reference solution earns every point and completes the challenge.
			player := newPlayer(t, solution.ID)
			player.perform(solution.Solution)
			status, detail, _ := player.team.call("GET", "/challenges/"+solution.ID, nil)
			expect(t, status, 200, detail)
			for _, step := range detail["steps"].([]any) {
				if step.(map[string]any)["state"] != "passed" {
					t.Fatalf("step %v is not passed after the solution\n%s", step, player.transcript.String())
				}
			}
			if detail["pointsEarned"].(float64) != detail["points"].(float64) {
				t.Fatalf("points earned %v of %v", detail["pointsEarned"], detail["points"])
			}

			// Alternatives: each other valid fix passes the listed steps.
			for name, alternative := range solution.Alternatives {
				other := newPlayer(t, solution.ID)
				other.perform(alternative.Actions)
				for _, step := range alternative.ExpectPass {
					if !other.verify(step, "") {
						t.Fatalf("alternative %s does not pass step %d\n%s", name, step, other.transcript.String())
					}
				}
			}

			// Shortcuts: each lazy fix leaves the listed steps failing.
			for name, shortcut := range solution.Shortcuts {
				lazy := newPlayer(t, solution.ID)
				lazy.perform(shortcut.Actions)
				for _, step := range shortcut.ExpectFail {
					if lazy.verify(step, "") {
						t.Fatalf("shortcut %s passes step %d\n%s", name, step, lazy.transcript.String())
					}
				}
			}
		})
	}
}

// newAPIPlayer registers and approves a team, opens its machine for a challenge and returns a player for it.
func newAPIPlayer(t *testing.T, harness *harness, admin *client, id string, teamName string, email string) *apiPlayer {
	t.Helper()
	team, teamID := harness.approvedTeam(admin, teamName, email)
	_, opened, _ := team.call("POST", "/challenges/"+id+"/open", nil)
	session, ok := opened["sessionId"].(string)
	if !ok {
		t.Fatalf("could not open %s: %v", id, opened)
	}
	term := team.openTerminal(session)
	seed := harness.service.Sessions.Seed(teamID, id)
	live, err := harness.service.Sim.Start(context.Background(), simterminal.StartRequest{TeamID: teamID, ChallengeID: id, Seed: seed, PackVersion: 1})
	if err != nil {
		t.Fatal(err)
	}

	return &apiPlayer{
		t: t, team: team, term: term, id: id, vars: map[string]string{},
		text: func(value string) string {
			filled, _ := harness.service.Sim.Text(live.ID, value)
			return filled
		},
	}
}

// loadSolution reads one reference solution.
func loadSolution(t *testing.T, id string) apiSolution {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(solutionsDir, id+".yaml"))
	if err != nil {
		t.Skip("challenges-private/solutions is not checked out")
	}
	var solution apiSolution
	if err := yaml.Unmarshal(data, &solution); err != nil {
		t.Fatal(err)
	}

	return solution
}
