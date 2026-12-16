# The DevOps Hackathon platform

A browser platform for troubleshooting hackathons: teams fix broken Linux, Docker and Kubernetes
environments, with timed challenge release, automatic checking and a live leaderboard.
Edition one is themed Operation Gotham; future committees swap the theme pack.

Start with [`docs/BRIEF.md`](docs/BRIEF.md). It explains what is being built and in which order.

## Run the public site

Needs Node 22 and pnpm 10.

```
pnpm install
pnpm dev:site
```

## Check everything

```
pnpm check
```

This runs lint, type checks, tests, a production build, a verification of the built page, and builds the
site once for every theme pack. GitHub CI runs only the light version, `pnpm run ci` (lint, type checks and
build, no tests), so the full `pnpm check` is for your laptop.

## Change the event or the look

- Dates, prizes, partners, links, FAQ: edit `config/event.yaml`.
- Colours, fonts, wording, story words and effects: edit `themes/<name>/theme.yaml`.
- A new edition: copy `themes/_template`, rename it, set `theme:` in `config/event.yaml`.

## Layout

```
apps/site         public landing page (static, no login)
apps/portal       contestant app (later)
apps/leaderboard  public leaderboard (later)
apps/admin        organiser dashboard (later)
packages/ui       shared React components and effects
packages/theme    loads theme packs, builds CSS variables and page data
packages/config   validates config/event.yaml
themes/           theme packs (gotham, _template)
config/           event.yaml
services/         Go api and runner (later)
content/          challenge files (public parts only)
docs/             brief, handover notes
```
