# Builds the portal, leaderboard and admin apps and serves them with Caddy.
# Build from the platform folder: docker build -f infra/web.Dockerfile .
FROM node:22-slim AS build
RUN corepack enable
WORKDIR /repo
COPY . .
# Where the apps link to each other. Set at build time; the defaults come from config/event.yaml.
ARG HK_URL_SITE
ARG HK_URL_PORTAL
ARG HK_URL_LEADERBOARD
ENV HK_URL_SITE=$HK_URL_SITE HK_URL_PORTAL=$HK_URL_PORTAL HK_URL_LEADERBOARD=$HK_URL_LEADERBOARD
RUN pnpm install --frozen-lockfile --filter "@hackathon/portal..." --filter "@hackathon/leaderboard..." --filter "@hackathon/admin..."
RUN pnpm --filter @hackathon/portal build && pnpm --filter @hackathon/leaderboard build && pnpm --filter @hackathon/admin build

FROM caddy:2-alpine
COPY --from=build /repo/apps/portal/dist /srv/portal
COPY --from=build /repo/apps/leaderboard/dist /srv/leaderboard
COPY --from=build /repo/apps/admin/dist /srv/admin
COPY infra/Caddyfile /etc/caddy/Caddyfile
