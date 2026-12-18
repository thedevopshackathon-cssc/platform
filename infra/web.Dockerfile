# Builds the portal, leaderboard and admin apps and serves them with Caddy.
# Build from the platform folder: docker build -f infra/web.Dockerfile .
FROM node:22-slim AS build
RUN corepack enable
WORKDIR /repo
COPY . .
RUN pnpm install --frozen-lockfile --filter "@hackathon/portal..." --filter "@hackathon/leaderboard..." --filter "@hackathon/admin..."
RUN pnpm --filter @hackathon/portal build && pnpm --filter @hackathon/leaderboard build && pnpm --filter @hackathon/admin build

FROM caddy:2-alpine
COPY --from=build /repo/apps/portal/dist /srv/portal
COPY --from=build /repo/apps/leaderboard/dist /srv/leaderboard
COPY --from=build /repo/apps/admin/dist /srv/admin
COPY infra/Caddyfile /etc/caddy/Caddyfile
