package sim

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/terminal"
)

// Config says where challenge files and the theme vocabulary live.
type Config struct {
	ChallengeDir string
	ThemeFile    string
}

// Sim implements terminal.Backend and terminal.Replayer with the in-process simulator.
type Sim struct {
	config   Config
	vocab    map[string]string
	mu       sync.Mutex
	sessions map[string]*liveSession
	byTeam   map[string]string
	counter  int
	cacheMu  sync.RWMutex
	cache    map[string]*Challenge
}

var (
	_ terminal.Backend  = (*Sim)(nil)
	_ terminal.Replayer = (*Sim)(nil)
)

// New creates a simulator.
func New(config Config) (*Sim, error) {
	vocab, err := LoadVocab(config.ThemeFile)
	if err != nil {
		return nil, err
	}

	return &Sim{config: config, vocab: vocab, sessions: map[string]*liveSession{}, byTeam: map[string]string{}, cache: map[string]*Challenge{}}, nil
}

// liveSession is one team's machine for one challenge. All access holds the mutex: one worker per team.
type liveSession struct {
	mu        sync.Mutex
	id        string
	request   terminal.StartRequest
	challenge *Challenge
	values    Values
	machine   *Machine
	shell     *Shell
	expected  map[int]string // answers frozen at start, so later changes cannot move them
	passed    map[int]bool
	points    int
	log       []terminal.LoggedInput
	editor    *Editor

	// internalErrors counts recovered panics; the tests require it to stay zero.
	internalErrors int
	lastPanic      string
}

// Kind reports the backend name.
func (sim *Sim) Kind() terminal.BackendKind { return terminal.BackendSimulator }

// Start builds the machine the first time a team opens a challenge, and returns the live one after that.
func (sim *Sim) Start(ctx context.Context, request terminal.StartRequest) (terminal.Session, error) {
	sim.mu.Lock()
	defer sim.mu.Unlock()

	key := request.TeamID + "/" + request.ChallengeID
	if existing, found := sim.byTeam[key]; found {
		return sim.describe(sim.sessions[existing]), nil
	}

	challenge, err := sim.challenge(request.ChallengeID)
	if err != nil {
		return terminal.Session{}, err
	}

	values := ResolveSeeds(challenge, sim.vocab, request.Seed)
	machine, err := NewMachine(challenge, values, request.Seed)
	if err != nil {
		return terminal.Session{}, err
	}

	sim.counter++
	live := &liveSession{
		id:        fmt.Sprintf("sim-%d", sim.counter),
		request:   request,
		challenge: challenge,
		values:    values,
		machine:   machine,
		shell:     newShell(machine),
		expected:  map[int]string{},
		passed:    map[int]bool{},
	}

	// Steps marked freeze take their answer from the starting machine; the rest read the live machine.
	for _, step := range challenge.Steps {
		if step.Kind == "answer" && step.Freeze {
			answer, err := live.answerValue(step)
			if err != nil {
				return terminal.Session{}, err
			}
			live.expected[step.N] = answer
		}
	}

	sim.sessions[live.id] = live
	sim.byTeam[key] = live.id

	return sim.describe(live), nil
}

func (sim *Sim) describe(live *liveSession) terminal.Session {
	seeded := map[string]string{}
	for name := range live.challenge.SeedVars {
		seeded[name] = live.values[name]
	}

	return terminal.Session{
		ID:           live.id,
		Backend:      terminal.BackendSimulator,
		Prompt:       []byte(live.prompt()),
		SeededValues: seeded,
	}
}

func (live *liveSession) prompt() string {
	user := live.shell.user
	home := homeOf(user)
	folder := live.shell.cwd
	if folder == home {
		folder = "~"
	} else if strings.HasPrefix(folder, home+"/") {
		folder = "~" + strings.TrimPrefix(folder, home)
	}
	sign := "$"
	if user == "root" {
		sign = "#"
	}

	// The prompt is coloured like a real Ubuntu shell: user and host in bold green, the folder in bold blue.
	return "\x1b[1;32m" + user + "@" + live.machine.Hostname + "\x1b[0m:\x1b[1;34m" + folder + "\x1b[0m" + sign + " "
}

func (sim *Sim) find(sessionID string) (*liveSession, error) {
	sim.mu.Lock()
	defer sim.mu.Unlock()

	live, found := sim.sessions[sessionID]
	if !found {
		return nil, terminal.ErrSessionNotFound
	}

	return live, nil
}

// Input runs each typed line and returns the output followed by a fresh prompt. Every input is logged for replay.
func (sim *Sim) Input(ctx context.Context, sessionID string, data []byte) ([]byte, error) {
	live, err := sim.find(sessionID)
	if err != nil {
		return nil, err
	}

	live.mu.Lock()
	defer live.mu.Unlock()

	live.log = append(live.log, terminal.LoggedInput{Sequence: len(live.log) + 1, Data: append([]byte(nil), data...), At: time.Now()})

	// Input is bounded: a paste of megabytes is refused rather than processed.
	if len(data) > maxInput {
		return []byte("bash: input too long\n" + live.prompt()), nil
	}

	out := strings.Builder{}
	live.guardedProcess(data, &out)

	// Output is bounded so one command cannot flood the stream.
	const limit = 64 * 1024
	if out.Len() > limit {
		return []byte(out.String()[:limit] + "\n[output truncated]\n"), nil
	}

	return []byte(out.String()), nil
}

// Verify checks one step by its 1-based number. Passing is sticky, so Verify is idempotent and awards points once.
func (sim *Sim) Verify(ctx context.Context, sessionID string, stepNumber int, answer *string) (terminal.VerifyResult, error) {
	live, err := sim.find(sessionID)
	if err != nil {
		return terminal.VerifyResult{}, err
	}

	live.mu.Lock()
	defer live.mu.Unlock()

	var step *Step
	for index := range live.challenge.Steps {
		if live.challenge.Steps[index].N == stepNumber {
			step = &live.challenge.Steps[index]
		}
	}
	if step == nil {
		return terminal.VerifyResult{}, terminal.ErrInvalidStep
	}
	if live.passed[step.N] {
		return terminal.VerifyResult{Passed: true, Message: "Already done."}, nil
	}

	passed := false
	evidence := ""

	if step.Kind == "answer" {
		if answer == nil {
			return terminal.VerifyResult{Message: "Type or choose an answer first."}, nil
		}
		want, ok := live.expected[step.N]
		if !ok {
			want, err = live.answerValue(*step)
			if err != nil {
				return terminal.VerifyResult{}, err
			}
		}
		passed = live.sameAnswer(*step, want, *answer)
		evidence = "answer=" + *answer
	} else {
		passed, err = live.evalGate(step.Gate)
		if err != nil {
			return terminal.VerifyResult{}, err
		}
	}

	if !passed {
		return terminal.VerifyResult{Message: "Not yet.", Evidence: evidence}, nil
	}

	live.passed[step.N] = true
	live.points += step.Weight

	return terminal.VerifyResult{Passed: true, Message: "Correct.", Evidence: evidence}, nil
}

// Destroy frees the machine.
func (sim *Sim) Destroy(ctx context.Context, sessionID string) error {
	sim.mu.Lock()
	defer sim.mu.Unlock()

	if live, found := sim.sessions[sessionID]; found {
		delete(sim.byTeam, live.request.TeamID+"/"+live.request.ChallengeID)
		delete(sim.sessions, sessionID)
	}

	return nil
}

// Replay rebuilds a session from its seed and command log, as after a server restart.
func (sim *Sim) Replay(ctx context.Context, request terminal.StartRequest, log []terminal.LoggedInput) (terminal.Session, error) {
	session, err := sim.Start(ctx, request)
	if err != nil {
		return session, err
	}

	for _, entry := range log {
		if _, err := sim.Input(ctx, session.ID, entry.Data); err != nil {
			return session, err
		}
	}

	return session, nil
}

// StepView is a step as the portal would show it, with placeholders filled for this team.
type StepView struct {
	N       int
	Kind    string
	Weight  int
	Prompt  string
	Options []string
	Hint    string
	Passed  bool
}

// Steps lists the team's steps and which are done.
func (sim *Sim) Steps(sessionID string) ([]StepView, int, error) {
	live, err := sim.find(sessionID)
	if err != nil {
		return nil, 0, err
	}

	live.mu.Lock()
	defer live.mu.Unlock()

	views := make([]StepView, 0, len(live.challenge.Steps))
	for _, step := range live.challenge.Steps {
		options := make([]string, 0, len(step.Options))
		for _, option := range step.Options {
			options = append(options, live.values.Text(option))
		}

		views = append(views, StepView{N: step.N, Kind: step.Kind, Weight: step.Weight, Prompt: live.values.Text(step.Prompt), Options: options, Hint: live.values.Text(step.Hint), Passed: live.passed[step.N]})
	}

	return views, live.points, nil
}

// Story returns the filled title and story text.
func (sim *Sim) Story(sessionID string) (string, string, error) {
	live, err := sim.find(sessionID)
	if err != nil {
		return "", "", err
	}

	return live.values.Text(live.challenge.Title), live.values.Text(live.challenge.Story), nil
}

func (live *liveSession) sameAnswer(step Step, want string, given string) bool {

	switch step.Accept {
	case "exact":
		return given == want
	case "case_insensitive":
		return strings.EqualFold(strings.Join(strings.Fields(given), " "), strings.Join(strings.Fields(want), " "))
	case "number":
		givenNumber, errGiven := strconv.Atoi(strings.TrimSpace(given))
		wantNumber, errWant := strconv.Atoi(strings.TrimSpace(want))
		return errGiven == nil && errWant == nil && givenNumber == wantNumber
	}

	return strings.TrimSpace(given) == strings.TrimSpace(want)
}

// Text fills placeholders in text with this session's seeded values, for tools and tests.
func (sim *Sim) Text(sessionID string, text string) (string, error) {
	live, err := sim.find(sessionID)
	if err != nil {
		return "", err
	}

	return live.values.Text(text), nil
}

// process runs input as shell lines, or as keystrokes while the editor is open, in the order the bytes arrive.
func (live *liveSession) process(data []byte, out *strings.Builder) {
	rest := data
	for len(rest) > 0 {
		if live.editor != nil {
			screen, used, done := live.editor.Feed(rest)
			out.WriteString(screen)
			rest = rest[used:]
			if done {
				out.WriteString(live.editor.Exit())
				live.editor = nil
				out.WriteString(live.prompt())
			}

			continue
		}

		// One shell line: up to and including the next newline.
		end := bytes.IndexByte(rest, '\n')
		line := rest
		if end >= 0 {
			line, rest = rest[:end], rest[end+1:]
		} else {
			rest = nil
		}
		line = bytes.TrimSuffix(line, []byte("\r"))
		if strings.TrimSpace(string(line)) != "" {
			out.WriteString(live.shell.Exec(string(line)))
			live.machine.Advance(time.Second)
		}
		if live.shell.pending != nil {
			live.editor, live.shell.pending = live.shell.pending, nil
			out.WriteString(live.editor.Enter())

			continue
		}
		out.WriteString(live.prompt())
	}
}

// InEditor reports whether the session is inside nano, so a client knows to send raw keystrokes.
func (sim *Sim) InEditor(sessionID string) bool {
	live, err := sim.find(sessionID)
	if err != nil {
		return false
	}
	live.mu.Lock()
	defer live.mu.Unlock()

	return live.editor != nil
}

// maxInput is the most bytes one Input call accepts.
const maxInput = 16 * 1024

// guardedProcess runs process and turns an unexpected panic into an error line, so one bad input can never stop the server.
func (live *liveSession) guardedProcess(data []byte, out *strings.Builder) {
	defer func() {
		if recovered := recover(); recovered != nil {
			live.editor = nil
			live.shell.pending = nil
			out.WriteString(fmt.Sprintf("\x1b[?1049lbash: internal error: %v\n%s", recovered, live.prompt()))
			live.internalErrors++
			live.lastPanic = fmt.Sprintf("%v\n%s", recovered, debug.Stack())
		}
	}()
	live.process(data, out)
}

// challenge returns a parsed challenge file, read from disk once. The returned value is shared and must not be changed.
func (sim *Sim) challenge(id string) (*Challenge, error) {
	sim.cacheMu.RLock()
	cached := sim.cache[id]
	sim.cacheMu.RUnlock()
	if cached != nil {
		return cached, nil
	}
	loaded, err := LoadChallenge(sim.config.ChallengeDir, id)
	if err != nil {
		return nil, err
	}
	sim.cacheMu.Lock()
	sim.cache[id] = loaded
	sim.cacheMu.Unlock()

	return loaded, nil
}

// ChallengeInfo is a challenge as one team sees it before and after opening it: seeded text, no answers.
type ChallengeInfo struct {
	ID       string
	Title    string
	CardName string
	Story    string
	Track  string
	Points int
	Steps  []StepInfo
}

// StepInfo is one step with its text filled for a team.
type StepInfo struct {
	N         int
	Kind      string
	Weight    int
	Prompt    string
	Options   []string
	Hint      string
	Skippable bool
}

// Preview describes a challenge for a team from its seed alone, without building the machine.
func (sim *Sim) Preview(id string, seed int64) (*ChallengeInfo, error) {
	challenge, err := sim.challenge(id)
	if err != nil {
		return nil, err
	}
	values := ResolveSeeds(challenge, sim.vocab, seed)
	info := &ChallengeInfo{ID: challenge.ID, Title: values.Text(challenge.Title), CardName: values.Text(challenge.CardName), Story: values.Text(challenge.Story), Track: challenge.Track, Points: challenge.Points}
	for _, step := range challenge.Steps {
		options := make([]string, 0, len(step.Options))
		for _, option := range step.Options {
			options = append(options, values.Text(option))
		}
		info.Steps = append(info.Steps, StepInfo{N: step.N, Kind: step.Kind, Weight: step.Weight, Prompt: values.Text(step.Prompt), Options: options, Hint: values.Text(step.Hint), Skippable: true})
	}

	return info, nil
}

// Catalog lists the basic facts of every challenge file in the folder, for loading the database.
func (sim *Sim) Catalog() ([]Challenge, error) {
	found := []Challenge{}
	for _, dir := range TrackDirs(sim.config.ChallengeDir) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
				continue
			}
			challenge, err := sim.challenge(strings.TrimSuffix(entry.Name(), ".yaml"))
			if err != nil {
				return nil, err
			}
			found = append(found, *challenge)
		}
	}

	return found, nil
}

// FilePath is the path of a challenge file, for the catalog loader.
func (sim *Sim) FilePath(id string) (string, error) {
	return ChallengeFile(sim.config.ChallengeDir, id)
}

// Prompt is the shell prompt of a session, for terminals that redraw the line.
func (sim *Sim) Prompt(sessionID string) string {
	live, err := sim.find(sessionID)
	if err != nil {
		return "$ "
	}
	live.mu.Lock()
	defer live.mu.Unlock()

	return live.prompt()
}

// EditorScreen returns the editor's current screen, and whether the session is inside the editor.
func (sim *Sim) EditorScreen(sessionID string) (string, bool) {
	live, err := sim.find(sessionID)
	if err != nil {
		return "", false
	}
	live.mu.Lock()
	defer live.mu.Unlock()
	if live.editor == nil {
		return "", false
	}

	return live.editor.Redraw(), true
}
