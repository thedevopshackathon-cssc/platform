# Working on this repository

Read `docs/BRIEF.md` first. It is the source of truth: decisions, phase plan, data model, code style.
At the end of every phase, update its section 17 (decisions) and section 19 (build log).

House style (enforced by `pnpm lint`, which can auto-fix with `pnpm exec eslint . --fix`):

- Braces on their own lines. One function parameter per line when there is more than one.
- A comment above each logical step, a blank line between steps, descriptive names (`stepIndex`, not `i`).
- No event text, dates, colours or fonts in components. They come from `config/event.yaml` and `themes/<name>/`.
- No em dashes in visible copy.

Commands (from the repository root):

- `pnpm install`
- `pnpm dev:site` for the public site with hot reload
- `pnpm check` (same as `make check`): lint, typecheck, tests, build, verify, and every theme pack
- `pnpm run ci` (same as `make ci`): lint, typecheck and build only. This is all GitHub CI runs; no tests there
- `HACKATHON_THEME=_template pnpm --filter @hackathon/site build` builds with another theme

Run the system (see `infra/README.md`):

- `docker compose -f infra/docker-compose.dev.yml up -d` for the database, then `pnpm dev:api`, `pnpm dev:portal`, `pnpm dev:leaderboard`, `pnpm dev:admin`
- Go: `cd services/api; go vet ./...; go test ./...` (flow tests need `TEST_DATABASE_URL` and the private challenge repository next to this one)
- Api settings are `HK_*` environment variables. After changing `api/openapi.yaml` run `pnpm generate:client`

Layout: `apps/` deployables, `packages/` shared code, `themes/` theme packs, `config/` event settings,
`services/` Go services (later phases), `content/` challenge files, `infra/` deployment, `docs/` notes.
Solutions never go in this public repository: they live in `challenges-private`.
