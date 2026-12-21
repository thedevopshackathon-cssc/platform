# infra

Everything to run the platform: a database, the api, and Caddy serving the portal, leaderboard and admin apps.

| File | What it is |
| --- | --- |
| `docker-compose.yml` | The whole stack: `db`, `api`, `web` (Caddy plus the three apps) |
| `docker-compose.dev.yml` | Only the database, for working on the code with `pnpm dev:*` |
| `web.Dockerfile` | Builds the three apps and puts them in a Caddy image |
| `Caddyfile` | One address per app. Each address forwards only the api paths that app needs |
| `.env.example` | Settings to copy to `.env` (never committed) |
| `../services/api/Dockerfile` | The api image |

## Work on the code (no containers for the app)

```powershell
docker compose -f infra/docker-compose.dev.yml up -d      # database on port 55432
pnpm dev:api                                               # api on http://localhost:8787
pnpm dev:portal                                            # http://localhost:5174
pnpm dev:leaderboard                                       # http://localhost:5175
pnpm dev:admin                                             # http://localhost:5176  (admin@example.test / dev-admin-password)
```

`scripts/dev-api.mjs` uses throwaway secrets and reads only `HK_DEV_*` variables, so settings of other projects on your
machine never leak in. The dev servers proxy `/api` to the api, so the apps behave as they do in production.

## Run the whole stack in containers

```powershell
copy infra\.env.example infra\.env      # then edit the passwords and HK_CHALLENGES_PATH
docker compose -f infra/docker-compose.yml --env-file infra/.env up --build -d
```

Open `http://portal.localhost`, `http://leaderboard.localhost` and `http://admin.localhost` (add `:8088` if you set
`HK_HTTP_PORT=8088`). `*.localhost` names point to your own machine in every modern browser, so no hosts file is needed.

`HK_CHALLENGES_PATH` must point to a checkout of the **private** `challenges-private` repository (the folder that contains
`linux/`). The challenge files hold the answers, so they are mounted into the api read only and never baked into an image.

## Put it on a server

1. A Linux server with Docker and the compose plugin, ports 80 and 443 open, and four DNS names pointing at it
   (portal, leaderboard, admin, and the site if you host it there). Hosting is still undecided, see `docs/BRIEF.md` section 17.
2. Copy `docker-compose.yml`, `Caddyfile` is inside the image, so only the compose file and a filled in `.env` are needed.
   In `.env` set the three `HK_*_ADDR` values to the real host names (no `http://`), `HK_AUTO_HTTPS=ignore_loaded_certs` (Caddy has no "on"; this keeps automatic HTTPS on),
   `HK_COOKIE_SECURE=true`, a long `HK_DB_PASSWORD` and `HK_SESSION_SECRET`, and `HK_CHALLENGES_PATH` to the private checkout.
3. Run the **Deploy stack** workflow (Actions tab) or push a tag such as `v0.1.0`. It builds both images, pushes them to
   `ghcr.io`, and, when the `HK_DEPLOY_*` secrets are set, logs in to the server and runs `docker compose pull && up -d`
   with the new image tag. Without the secrets it only pushes the images; on the server run the same two commands by hand
   with `HK_IMAGE_TAG` set to the tag it printed.
4. Roll back by running `up -d` again with an older `HK_IMAGE_TAG`.

Not covered yet (Phase 8, hardening): database backups to another machine, uptime alerts, log shipping, and a load test.

## Secrets

`HK_SESSION_SECRET` derives every team's secret seed. If it changes, every team's machine changes (answers recorded earlier
no longer match), so set it once before the event and keep it. Passwords are stored as argon2id hashes.
