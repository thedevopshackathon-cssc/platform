# services/api

The Go server: teams and logins, challenge release, the terminal over WebSocket, Verify and the score ledger, the leaderboard,
live events, and the admin actions.

```
cmd/api            the server (also: `api healthcheck`, used by Docker)
internal/config    settings from HK_* environment variables and config/event.yaml
internal/store     PostgreSQL pool and migrations (migrations/*.sql are embedded)
internal/auth      argon2id passwords, login sessions, CSRF tokens, rate limits
internal/sim       the round 1 simulator, the nano editor and the terminal line editor
internal/play      the application layer: teams, challenges, sessions, verify, scoring, admin
internal/httpapi   REST handlers, server-sent events, the terminal WebSocket
internal/terminal  the interface between the api and a machine backend
```

Settings (all `HK_`): `DATABASE_URL`, `SESSION_SECRET` (32+ characters), `ADMIN_EMAIL` and `ADMIN_PASSWORD` (creates the first
organiser), `LISTEN_ADDR`, `CHALLENGES_DIR`, `THEME_FILE`, `EVENT_FILE`, `COOKIE_SECURE`, `TRUST_PROXY`, `ALLOWED_ORIGINS`.

Tests: `go test ./...` from this folder. The simulator and flow tests need the private `challenges-private` repository next to
`platform`, and the flow tests also need a database: set `TEST_DATABASE_URL`, for example
`postgres://postgres:x@localhost:55432/postgres?sslmode=disable` (the dev database from `infra/docker-compose.dev.yml`). Each test
creates and drops its own database. Without those, those tests skip.
