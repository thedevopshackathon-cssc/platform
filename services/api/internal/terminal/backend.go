// Package terminal defines the one interface behind which both terminal
// backends sit: the round 1 simulator and the round 2 runner client.
// Everything above this package (HTTP handlers, scoring) is backend blind.
package terminal

import (
	"context"
	"errors"
	"time"
)

// BackendKind names an implementation. It is stored on every Session.
type BackendKind string

const (
	// BackendSimulator is the in-process round 1 engine (internal/sim).
	BackendSimulator BackendKind = "simulator"
	// BackendRunner is the remote round 2 agent that runs real containers.
	BackendRunner BackendKind = "runner"
)

// Errors every backend returns for the same situation, so callers can
// map them to HTTP statuses without knowing which backend is in use.
var (
	// ErrSessionNotFound means the session id is unknown or already destroyed.
	ErrSessionNotFound = errors.New("terminal: session not found")
	// ErrRateLimited means the caller exceeded the per-session input or verify rate.
	ErrRateLimited = errors.New("terminal: rate limited")
	// ErrBackendBusy means the backend is at capacity; the caller may retry.
	ErrBackendBusy = errors.New("terminal: backend busy")
	// ErrBackendDown means the backend cannot be reached (runner offline).
	ErrBackendDown = errors.New("terminal: backend unavailable")
	// ErrInvalidStep means the step index does not exist or is not a verifiable step.
	ErrInvalidStep = errors.New("terminal: invalid step")
)

// StartRequest creates a machine for one team on one challenge.
type StartRequest struct {
	TeamID      string
	ChallengeID string
	// Seed is derived by the api from (event secret, team id, challenge id).
	// The same seed must always produce the same machine and seeded values.
	Seed int64
	// PackVersion pins the challenge file version the session was built from.
	PackVersion int
}

// Session describes a started machine.
type Session struct {
	ID      string
	Backend BackendKind
	// Prompt is the first terminal text (banner and shell prompt).
	Prompt []byte
	// SeededValues are the resolved seed_vars, for the api to fill step text.
	SeededValues map[string]string
}

// VerifyResult is the outcome of checking one step.
type VerifyResult struct {
	Passed bool
	// Message is safe to show the team. It never reveals the answer.
	Message string
	// Evidence is stored for organiser review only, never sent to the team.
	Evidence string
	// RevealedFault is set when passing this step injected a new fault.
	RevealedFault string
}

// Backend is the terminal backend contract (docs/BRIEF.md section 9).
//
// Concurrency: calls for one session are serialised by the backend (one
// worker per team in the simulator). Calls for different sessions run in
// parallel. All methods honour context cancellation.
type Backend interface {
	// Kind reports which implementation this is.
	Kind() BackendKind

	// Start builds a machine lazily, the first time a team opens a challenge.
	// Calling Start again for the same (team, challenge) returns the existing
	// live session, so the call is idempotent.
	Start(ctx context.Context, request StartRequest) (Session, error)

	// Input sends raw bytes typed by the team and returns the output produced.
	// Output is bounded; a backend that has more must truncate with a notice
	// and never block (back-pressure, brief section 16).
	Input(ctx context.Context, sessionID string, data []byte) ([]byte, error)

	// Verify checks one step, identified by its 1-based step number (the same number the API and database use).
	// For answer steps, answer holds the team's
	// answer; for do steps, answer is nil and the gate inspects the machine.
	// Verify is idempotent: verifying a step already passed returns Passed.
	Verify(ctx context.Context, sessionID string, stepNumber int, answer *string) (VerifyResult, error)

	// Destroy frees the machine. Destroying an unknown session is not an error.
	Destroy(ctx context.Context, sessionID string) error
}

// Replayer is implemented by backends that can rebuild a session after a
// restart from its seed and command log (the simulator does; the runner
// restores from its own container state).
type Replayer interface {
	// Replay rebuilds the session by re-running the logged inputs in order.
	Replay(ctx context.Context, request StartRequest, log []LoggedInput) (Session, error)
}

// LoggedInput is one row of the command log (brief section 15, CommandLog).
type LoggedInput struct {
	Sequence int
	Data     []byte
	At       time.Time
}
