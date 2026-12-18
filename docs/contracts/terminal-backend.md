# Terminal backend contract

The Go interface lives in `services/api/internal/terminal/backend.go` and is the single seam between the api and
whatever runs the team's machine. Round 1 implements it with the simulator (`internal/sim`, in process). Round 2
implements it with a client for the runner agent. Handlers and scoring never know which one they use.

| Method | Meaning | Notes |
| --- | --- | --- |
| `Start(teamId, challengeId, seed)` | Build a machine the first time a team opens a challenge | Idempotent: a live session is returned again. Never called at release time |
| `Input(sessionId, bytes)` | Typed bytes in, bounded output out | Output is truncated with a notice, never blocks |
| `Verify(sessionId, stepIndex, answer?)` | Check one step | Idempotent. Answer steps pass the answer, do steps pass nothing |
| `Destroy(sessionId)` | Free the machine | Unknown session is not an error |
| `Replay(...)` (optional) | Rebuild from seed plus command log | The simulator implements it; the chaos test in Phase 8 depends on it |

Behaviour every backend must share:

- **Seed:** derived by the api from an event secret, the team id and the challenge id. Same seed, same machine,
  same seeded values, in any process.
- **Serial per session:** one worker per team in the simulator; calls for different sessions run in parallel.
- **Errors:** `ErrSessionNotFound`, `ErrRateLimited`, `ErrBackendBusy`, `ErrBackendDown`, `ErrInvalidStep`. The api maps
  them to 404, 429, 503, 503 and 409.
- **Verify results** carry a team-safe message, private evidence for organiser review, and an optional newly revealed fault.
- **Command log:** the api stores every `Input` in `command_log` before it reaches the backend, so replay is possible.
- **No terminal:** incident triage uses backend `none`; the api serves the seeded evidence and answers steps itself.

Transport to the browser: a WebSocket at `/v1/sessions/{id}/stream` (see `api/openapi.yaml`), with a plain
`POST /v1/sessions/{id}/input` fallback.
