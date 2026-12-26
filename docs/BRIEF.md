# The DevOps Hackathon: Platform Build Brief

Event name: **The DevOps Hackathon** (confirmed). First edition theme: **Operation Gotham**.
The platform has no separate brand; it is simply the DevOps Hackathon platform. Future editions keep the
name and swap the theme pack (for example Operation Gotham 2026, then a different theme next year).
Status: Phase 1 built (see section 19). Amendment 1 applied. Last updated: 16 December 2026.
Owner: Vimukthi Herath. Builders: mostly one person, up to four.

This file replaces the earlier PDF brief. It is written to be handed to Claude Desktop (or any
coding agent) so work can proceed phase by phase. Read sections 0 to 3 first, then jump to the
phase you are building. **Phase 1 (the public landing page) is fully specified in section 14.**

---

## Amendment 1 (16 December 2026): challenge mix and release model

This amendment overrides anything earlier in this file that conflicts with it. It has been folded
into sections 3, 6, 10, 11, 12, 13, 14 and 17 (old text deleted). The full text is kept here as the
reference.

### Event name
The event is "The DevOps Hackathon". Operation Gotham is the theme of the first edition only.

### Round 1 (online, simulated)
- Length: 3.5 hours.
- 24 challenges, grouped into 6 waves of 4. The grouping is only a convenience: admins release them
  (Amendment 2). About 20 minutes between waves is a planned hint, not a timer.
- All released challenges stay open. Teams can skip around and go back.
- Mix by track: 12 Linux, 4 Docker, 3 Kubernetes, 2 CI/CD, 2 networking and web servers, 1 incident
  triage (Amendment 3).
- Every wave mixes tracks. Difficulty rises across waves: easy Linux in waves 1 and 2, Docker and
  CI/CD in the middle, Kubernetes and the hardest Linux in waves 4 to 6.
- Each challenge keeps 10 to 15 guided steps. Early easy Linux challenges may be shorter (6 to 8).
- Content ownership: the 12 Linux challenges come from the user's 20 supplied labs (pick the best
  12, convert to steps). The other 12 challenges are written by Claude and reviewed by the user.
- Simulator scope for Round 1: see Amendment 3 (Linux, Docker, Kubernetes, CI/CD and a narrow
  networking and web command set; incident triage has no terminal).
- Release settings live in config/event.yaml as `waveSize: 4` and an optional
  `plannedIntervalMinutes: 20` hint, plus the track mix, so a future committee can change them.

### Release load handling
When an admin releases a wave, all teams open 4 new challenges within seconds. Build each team's challenge state
lazily, the first time the team opens that challenge, never all at release time. The load test
(Phase 8) must simulate about 150 bot teams hitting every wave.

### Round 2 (finals, real containers)
- 15 challenges: 5 Linux, 3 Docker, 2 Kubernetes, 2 CI/CD, 2 networking and web servers,
  1 incident triage.
- No Terraform anywhere.
- Incident triage is a challenge type with no terminal: seeded alerts, log excerpts and metrics
  snapshots, with steps like "is user impact real?", "rollback or scale?" and "which deploy
  caused it?". Seeding per team keeps answers unique.
- Optional idea, not decided: a short written post-mortem as a judged bonus.
- [OPEN] Finals duration. 15 real-container challenges for teams of 4 probably needs 4 to 5
  hours. If the finals are shorter, reduce the challenge count.

### Points
- [DECIDED, 26 December 2026, replaces 23 December] Points go by difficulty: easy 25, medium 50, hard 75 in every track,
  except Kubernetes (50, 75, 100) and incident triage (100). Step weights add up to these.
- [DECIDED, 26 December 2026] No multiple choice and no true or false questions. A player can click through every option.

### Effects on the phase plan
- Phase 5 (simulator): see Amendment 3 for scope and build order. Any unsupported command must
  print a realistic error, never fail silently.
- Phase 6 (content): about 24 challenges, roughly 240 to 340 steps. 12 Linux from the user's labs,
  the other 12 authored.
- Phase 8 (hardening): add the per-wave 150-bot load test.
- Phase 10 (runner): the finals use the same six tracks as Round 1, harder, with real containers.

### Decision log additions
- [DECIDED] Waves of 4 (a grouping only), 24 challenges, 12/4/3/2/2/1 mix (Amendment 3). Release timing is admin-controlled
  (Amendment 2).
- [DECIDED] Finals mix 5/3/2/2/2/1, no Terraform.
- [DECIDED] Round 1 and the finals cover the same tracks, so no finalist meets a track they have not faced.
- [OPEN] Finals duration. CI/CD, networking and incident point values. Whether to include the
  post-mortem bonus.

---

## Amendment 2 (16 December 2026): admin-controlled release

This amendment overrides Amendment 1 and anything earlier that mentions timed or automatic release. It
has been folded into sections 3, 6, 10, 11, 13, 14, 15 and 17 (old text deleted).

### Release model (admin-controlled, never time-hardcoded)
- Challenges are grouped into 6 waves of 4 in content (the grouping is only a convenience).
  Nothing is released automatically. No timer or cron ever opens a challenge.
- Admins release when they decide, from the admin app: a "Release wave N" button, and also
  a per-challenge release (single challenge, or any selection), for flexibility.
- A release is one server-side action that stores released_at using the SERVER clock, who
  released it, and which challenges. It is idempotent: double clicks or two admins clicking
  at once release only once. It is audited in an append-only log.
- A confirmation step shows exactly what will be released and to how many teams.
- Release is one-way. An admin can hold back a wave before releasing it, but cannot unrelease
  after the first team has opened it, because scoring has started.
- Round start, end and (optionally) pause are also admin actions with server timestamps. The
  round clock is derived from them, never from a fixed config time.
- Everything time-based hangs off the stored released_at of each challenge: the first-solver
  bonus window, timing logs and anti-cheat speed checks. A challenge released at 10:07 gets its
  bonus window from 10:07, whatever the schedule said.
- Contestants see new challenges appear live (SSE), with no refresh needed. Pages that load later
  or reconnect read the current released set from the server.
- Optional, informational only: admins may set a "next release planned at" note that shows
  contestants a countdown. It never triggers anything. If it passes with no release, the
  countdown simply shows "soon".
- config/event.yaml holds only the wave grouping and the track mix, plus an optional
  planned_interval_minutes used as a hint in the admin UI. It has no automatic release time.
- Release spike: admins can release a full wave at any moment, so per-team challenge state is
  built lazily on first open (already specified). The load test must cover a release while
  many teams are mid-challenge.

Decision log additions:
- [DECIDED] Releases are admin-triggered only, with server-clock timestamps and an audit log.

---

## Amendment 3 (16 December 2026): same tracks in both rounds

This amendment overrides Amendments 1 and 2 where they conflict. It is folded into sections 3, 10, 14 and 17
(old text deleted).

- 24 challenges, released in 6 waves of 4. (unchanged timing; release stays admin-controlled)
- Mix by track: 12 Linux, 4 Docker, 3 Kubernetes, 2 CI/CD, 2 networking and web servers,
  1 incident triage. The finals use the same tracks, harder, so no finalist meets a track
  they have not already faced.
- Content ownership: the 12 Linux challenges come from the user's 20 supplied labs (pick the
  best 12, convert to steps). The other 12 challenges are written by Claude and reviewed by
  the user.
- Simulator scope for Round 1: Linux, Docker, Kubernetes, CI/CD, and a narrow networking and web
  command set (dig, curl -v, ss, nc, openssl s_client, nginx -t). Incident triage is a
  no-terminal challenge type driven by seeded alerts, logs and metrics.
- Simulator build order: Linux, Docker, Kubernetes, CI/CD, then networking. Cut rule: if the
  networking simulation is not solid by Phase 8, replace those 2 challenges with extra Linux
  and Docker and keep networking for the finals only.

Effects on the phase plan:
- Phase 5 (simulator): add the networking commands as the last milestone.
- Phase 6 (content): about 24 challenges, 240 to 340 steps, 12 of the 24 authored by Claude.

Decision log additions:
- [DECIDED] Round 1 mix 12/4/3/2/2/1 so Round 1 and the finals cover the same tracks.

---

## Repository and organisation setup (do this before Phase 1)

- The GitHub **organisation** is `thedevopshackathon-cssc` (created; not a personal account, so ownership
  survives handover between committees). The original plan named it `devops-hackathon`; the real name wins.
- Main repository: `platform` (the monorepo described in section 5). Challenge content with answers and
  solution tests lives in a separate **private** repository `challenges-private`. Never put solutions in
  a public repository.
- Organisation owners: at least two people, always. Everyone else is a member in a team with write access.
- Branch protection on `main`: pull request required, the single "all checks passed" job required.
- Actions settings: set a spending limit of 0, cancel superseded runs with concurrency groups, path filters.
- Add a `CODEOWNERS` file and a `docs/handover.md` that lists every account, secret and domain the
  event depends on.

---

## 0. How to work with this document

### 0.1 Working agreement (for the coding agent)

- The human is the owner of every decision. Before a non-trivial choice (new dependency, a change
  to the data model, a change to a contract in section 9), explain the concept in plain words,
  give the recommended option, and wait for a yes.
- Build in small steps. After each step say what changed and how to run or check it. Do not build
  several phases at once.
- Explain concepts first with a short analogy, then show the code. Prefer practical framing over
  theory.
- Never hard-code event content (dates, prizes, names, colours, copy). It all comes from
  `config/event.yaml` and the active theme pack (sections 6 and 7).
- Anything marked **[OPEN]** is undecided. Use the stated default, record it in the decision log
  (section 17), and keep it easy to change.
- Where the human has supplied separate design inspirations, those override the default design
  tokens in this document. The structure and behaviour here still apply.

### 0.2 Code style (apply to every language)

- One function parameter per line when a function has more than one parameter.
- A comment on the line above each logical step.
- Braces on their own lines (where the language uses braces).
- A blank line between steps.
- Descriptive variable names (for example `teamId`, `stepIndex`, `idx`, `value`), never one-letter
  names except loop indexes.
- Full files when showing code to the human, not partial diffs, unless asked.

### 0.3 Facts that must not be guessed

- Numbers marked "estimate" (memory per container, cluster start time) must be measured, not
  assumed. See Phase 2 spikes.
- Capacity numbers are configuration, not constants (section 3).

---

## 1. What we are building

A browser platform for hackathons where teams fix broken Linux, Docker and Kubernetes
environments. Think KodeKloud-style labs, but for a competition: many teams at once, timed
release of challenges, automatic checking, and a live public leaderboard.

Two rounds behind one interface:

- **Round 1 (online, simulated).** Each team gets a *simulated* terminal that runs on our server.
  It is a pretend computer (virtual files, processes, services), so it costs almost nothing per
  team. Inspired by DeploySkool.
- **Round 2 (finals, real).** Finalists get *real* isolated containers and real Kubernetes
  clusters on separate runner servers. Inspired by KodeKloud.

Analogy: Round 1 is a flight simulator, so everyone can compete cheaply and fairly at the same
moment. Round 2 is the real aircraft: fewer people, more expensive, nothing pretend.

It is a **troubleshooting** hackathon: every challenge starts with something broken and the team
must find and fix the cause.

The platform is meant to be reused by future committees. The first theme is Operation Gotham, but
the theme must be easy to replace (section 7).

---

## 2. Reference products (what we learn from, not copy)

### 2.1 KodeKloud (real environments)

- Each lab runs a real isolated environment on provider servers, and a check script decides
  success. The valuable parts are server-side.
- We take: one challenge, one environment, one check; guided questions beside a terminal
  (Task / Hint / Solution tabs, "Question N of 10" with a progress bar, a skip action, a timer).
- We write all content ourselves. We do not copy their labs, scripts or code.

### 2.2 DeploySkool (simulated terminal)

- Simulation in the browser, progress in localStorage, step-by-step lessons with Show me and Hint.
- Weaknesses to avoid: unsupported command options are silently ignored (looks like a bug), and
  there are no accounts, teams or leaderboard. Checking in the browser can be forged.
- We take: speed, near-zero cost per user, staged steps.

### 2.3 Bashaway (SLIIT FOSS), the closest competition reference

Bashaway is a long-running Sri Lankan scripting and automation competition (the 2026 edition is
the fifth). Observed from its public pages and repositories:

- **Three separate web surfaces:** a public site, a contestant portal, and a public leaderboard,
  each on its own address.
- **Public site:** top navigation with Competition, Timeline, Rules, Prizes, Partners and a
  prominent **Go to Portal** button. A hero with the logo, a short description in a monospace
  font, and a button. Light background, black pill buttons, one red accent.
- **Portal:** login with email and password (with forgot password and sign-up), nav with Home,
  Profile, Leaderboard, Join (a community chat link) and Rules and Regulations (external link).
  Home lists challenges with search by name, a difficulty filter, and sorting by name, points or
  upload time, plus a friendly empty state before release. Profile shows the team name and its
  members, with a change-password button.
- **Team login model:** the team leader registers, fills in the members' details, and the team
  uses one login.
- **Repositories (separate repos, one per app):** a countdown display with admin controls, the
  official website, a scorekeeper that uses GitHub Actions to test and score submissions, a core
  backend server that every app connects to (Express), a React UI component library with
  Storybook, an admin portal, the event (contestant) portal, and the leaderboard.
- Their submission model is "download a zip, edit it, upload it", scored by GitHub Actions. Ours
  is different: no downloads, everything happens in the browser terminal.

### 2.4 What we copy from Bashaway's structure

- Separate public site, contestant portal, leaderboard and admin (section 5).
- Team-level login, leader registers the team.
- Challenge list with search, difficulty filter and sorting.
- A countdown display for projectors, controlled from admin.
- A UI component library shared by all front ends.

---

## 3. Event facts and assumptions

All of these live in `config/event.yaml` so a future committee can change them.

- **Capacity targets [OPEN, confirm]:** Round 1 designed for up to about 150 participants
  (roughly 35 to 40 teams); finals about 50 participants (10 to 12 teams). The human wrote "50"
  for round 1 once and "150" earlier. If round 1 really is about 50 people, everything gets
  easier; design for the larger number.
- **Team size:** up to 4 members.
- **Round 1 duration:** 3.5 hours. 24 challenges grouped into 6 waves of 4. Admins release a wave (or single
  challenges) by hand; nothing opens on a timer. Every released challenge stays open, so teams can skip around
  and go back. Wave size is configurable; the planned gap between waves (about 20 minutes) is only an admin hint.
- **Challenge mix for Round 1:** 12 Linux, 4 Docker, 3 Kubernetes, 2 CI/CD, 2 networking and web servers,
  1 incident triage. Every wave mixes tracks, and difficulty rises across waves (easy Linux first,
  Kubernetes and the hardest Linux last).
- **Challenge mix for Round 2 (finals):** the same six tracks as Round 1, harder, so no finalist meets a track
  they have not faced. 15 challenges: 5 Linux, 3 Docker, 2 Kubernetes, 2 CI/CD,
  2 networking and web servers, 1 incident triage. No Terraform. Finals duration is [OPEN] (probably
  4 to 5 hours).
- **Base points per challenge:** by difficulty. Easy 25, medium 50, hard 75. Kubernetes 50, 75, 100.
  Incident triage 100.
- **Steps per challenge:** 10 to 15, guided, like the KodeKloud question flow. Early easy Linux
  challenges may have 6 to 8.
- **First-solver bonus (proposed default):** 20% of the challenge points, fading linearly to zero
  over 30 minutes after the challenge is released. Ties go to whoever reached the score first.
- **Hint cost (proposed default):** 8% of the challenge points, minimum 1 point.
- **Skip:** allowed on answer steps only; it forfeits that step's points. Do-steps cannot be
  skipped.
- **Finals:** the top N teams from round 1 (default 12). In round 2 the next section unlocks
  when about 80% of the current section is solved.
- **Login:** team-level account (section 8).
- **AI:** allowed, but the design makes copy-paste answers ineffective (section 12).
- **Theme:** Operation Gotham, Batman inspired, replaceable.
- **Date:** not fixed.

---

## 4. Roles

- **Public visitor.** No login. Sees the public site and the public leaderboard.
- **Team.** One shared team account (leader registers). Sees the portal.
- **Organiser/admin.** Separate accounts. Sees the admin app only.

---

## 5. Architecture and the repository question

### 5.1 Surfaces and deployables

- `site`: public landing page. Static files. **No login, no API calls required to render.**
- `portal`: the contestant app (challenge list, terminal, profile).
- `leaderboard`: public, read-only, cacheable, projector friendly.
- `admin`: organiser dashboard, own authentication.
- `api`: one Go service that owns auth, teams, release timing, challenges, scoring, admin actions.
- `simulator`: round 1 engine, a Go package used inside `api` behind the terminal backend
  interface.
- `runner`: round 2 agent on separate machines (built in Phase 10).

```mermaid
flowchart TB
  V["Public visitors"] --> SITE["site (static, no login)"]
  TEAM["Teams"] --> PORTAL["portal"]
  CROWD["Anyone or a projector"] --> LB["leaderboard (read only)"]
  ORG["Organisers"] --> ADMIN["admin"]
  PORTAL --> API["api (Go)"]
  LB --> API
  ADMIN --> API
  API --> DB[("PostgreSQL")]
  API --> SIM["simulator (round 1, in-process)"]
  API --> RUN["runner agents (round 2, private network)"]
  RUN --> CONT["Docker + Sysbox containers, k3d and kind"]
```

### 5.2 Opinion: Bashaway's many-repo approach versus ours

Bashaway splits each app into its own repository and uses one core backend. That suits them: it
is a long-lived event with many volunteer contributors over many years, so separate repos let
different people own different apps.

For this project I recommend **one repository (a monorepo) with several separately deployed
apps**, not many micro-service repositories.

Why:

- You are mostly one person. Many repos multiply setup, version bumps and pull requests with no
  benefit.
- The apps share things that must change together: the API contract, the challenge schema, the
  theme tokens and the UI components. In one repo, one change updates all of them atomically.
- Future committees can fork one repository and get everything, instead of finding and
  assembling eight.
- Separate deployment is what actually matters, and a monorepo still gives it.

What to split into separate deployables (yes):

- The **public site** must stay up even if the API is down or overloaded. Make it static.
- The **leaderboard** is read-only and public, so it can be cached heavily and survive load.
- The **admin** app has stricter access and a different auth.
- The **runner** is a different machine with a different security posture.

What not to split (no):

- Auth, teams, scoring and challenges stay inside one API. Splitting them creates network
  failures and consistency problems with no gain at this size. Keep clear internal packages so
  splitting later is possible.

Keep the seams clean (interfaces between `api` and `simulator`, and between `api` and `runner`)
so a split is cheap if the project outgrows one repo.

### 5.3 Repository layout

```
repo/
  apps/
    site/              public landing page (static)
    portal/            contestant app
    leaderboard/       public live leaderboard
    admin/             organiser dashboard
  services/
    api/               Go: auth, teams, release, scoring, challenges, admin
      internal/
        sim/           round 1 simulator
        scoring/       transactional score ledger
    runner/            Go: round 2 agent
  packages/
    ui/                shared React components
    theme/             loads theme packs, exposes CSS variables
    api-client/        generated from the OpenAPI file
  themes/
    gotham/            edition 1 theme pack
    _template/         blank theme pack for future committees
  content/
    challenges/        YAML challenge files and the JSON Schema
  config/
    event.yaml         dates, rounds, capacity, scoring, URLs
    (packages/config   zod schema and loader for event.yaml, added in Phase 1)
  api/
    openapi.yaml       the API contract
  infra/               docker compose, Caddy, backup scripts, runbooks
  docs/                this brief, decision log, runbook, handover notes
```

### 5.4 Technology (decided)

- **Backend:** Go. Chosen for concurrency, robustness and speed (a goroutine per session; one
  worker per team in the simulator; `go test -race`).
- **Front ends:** React + TypeScript + Vite. Terminal widget: xterm.js. Styling: CSS variables
  from the theme pack (Tailwind may consume them).
- **Database:** PostgreSQL. Scores use transactions and unique constraints.
- **Contracts:** OpenAPI for the API; JSON Schema for challenge files.
- **Live updates:** Server-Sent Events for the leaderboard and release announcements.
- **Edge and deploy:** Caddy (automatic HTTPS), Docker Compose, GitHub Actions.
- **Fonts:** Bricolage Grotesque (headings), Archivo (wide: particle line and ticker), Schibsted Grotesk (body)
  and Martian Mono (description, numbers, code and terminal), self-hosted inside the theme pack as woff2 files.
  Fonts are theme data, so a pack may use any.
- **Round 2 runtime:** Docker on Ubuntu 24.04 with Sysbox; k3d and kind for Kubernetes.
- **Hosting [OPEN]:** Hetzner or Google Cloud (free trial credit has reported low CPU limits for
  new accounts). Decide after the Phase 2 runner spike.

---

## 6. Event configuration (`config/event.yaml`)

Everything an organising committee should change without touching code:

- Event name, edition number, tagline, organising committee, contact links.
- Dates and times: registration open and close, round 1 start and end, round 2 start and end.
- Round settings: capacity, finalist count, wave grouping (size), an optional planned-interval hint, challenge count and track mix for each round.
  No automatic release time.
- Scoring: base points per section, bonus percentage and decay, hint percentage.
- Prizes and partners lists, with logo paths.
- Public URLs of each surface (site, portal, leaderboard, admin, api).
- Links: rules document, community chat, social links.
- Active theme name.

Rule: the public site, portal and admin read this file (served through the API or built into the
static site). No front end contains hard-coded event text.

---

## 7. Theming for future committees

Goal: the first edition is Gotham, and a future committee can switch to another theme by adding a
folder and changing one setting.

### 7.1 Theme pack

A theme pack is a folder under `themes/<name>/` containing:

- `theme.yaml`
  - `name`, `tagline`, `description`
  - **Design tokens:** background, surface, border, text, muted text, accent, accent text,
    success, warning, error, three difficulty colours, terminal colours, fonts, corner radius.
  - **Vocabulary** (see 7.2).
  - **Copy:** hero text, section titles, rules summary text, empty-state messages.
- `assets/`: logo, emblem, hero image, favicon, social card. Original artwork only.
- `README.md`: how to edit this pack.

`themes/_template/` is a blank pack with every key present and commented.

### 7.2 Separating story from technical content

To change the story without rewriting challenges, every challenge is written in two layers:

- **Technical core:** the machine state, faults, steps and gates. This never changes with theme.
- **Narrative skin:** names and flavour text written as placeholders, filled from the theme's
  vocabulary, for example `{{vocab.police}}`, `{{vocab.asylum_service}}`, `{{vocab.city}}`.

The Gotham vocabulary maps those keys to Gotham names. A future committee writes a different
vocabulary and every challenge re-skins automatically. Limit: this only works where challenge
authors used placeholders, so make it a review rule.

### 7.3 Default Gotham tokens

(Override with the human's supplied design inspirations.)

- Page background `#0B0F17`, surface `#121826`, raised `#1A2236`, border `#26304A`.
- Text `#E6EAF2`, secondary `#9AA6BF`, muted `#5F6B85` (disabled or decorative only; it is below
  readable contrast).
- Accent: warm signal yellow `#FACC15` with dark text `#0B0F17` on buttons.
- Status: pass `#22C55E`, warning `#F59E0B`, error `#EF4444`.
- Difficulty: easy `#2DD4BF`, medium `#FBBF24`, hard `#F472B6`. Always show the word, not colour
  alone.
- Terminal: background `#0A0E14`, text `#C9D1D9`, prompt `#7EE787`, errors `#FF7B72`, paths
  `#79C0FF`.
- Rank colours: gold `#FACC15`, silver `#CBD5E1`, bronze `#D97706`.
- Text must meet 4.5:1 contrast against its background (3:1 for 24 px and larger).

### 7.3.1 Intellectual property note

**Owner override (16 December 2026):** the owner chose to use two pencil drawings that read as Batman and
the Joker (with an infinity mark on the forehead) as hero edge portraits, shown only under the cursor, accepting
the risk of a takedown request. Treat them as removable: set `effects.portraits: false` in the theme, or delete
`assets.portraitLeft` and `assets.portraitRight`. The rules below still apply to everything else.

Batman, Gotham and related names, logos and artwork belong to Warner Bros. and DC. For a student
event, Gotham-flavoured text and a dark yellow-and-black look are common, but:

- Do **not** use the bat emblem, character likenesses or film art. Use an original emblem.
- Prefer generic city-flavoured names in visible branding. Check with your faculty or sponsors if
  the event will be publicised widely or has commercial sponsors.

---

## 8. Authentication and accounts

Chosen to match the reference hackathon and to stay simple: **one account per team**.

- **Registration:** the team leader registers with an email and password, enters the team name,
  and fills in the details of up to 4 members. Member details are stored for the committee only.
- **Approval:** an organiser approves or rejects each team before it can log in (prevents junk
  and duplicates). **[OPEN]** If approval is too slow, auto-approve with an organiser review
  list.
- **Login:** email and password. Several people on the team may be logged in at once.
- **Passwords:** hashed with argon2id. Login is rate limited. Sessions use httpOnly, secure,
  same-site cookies. CSRF protection on state-changing requests.
- **Reset:** organisers can issue a password reset (a one-time link or a temporary password),
  because mail delivery can be unreliable on the day. The "forgot password" page explains this.
- **Admin accounts:** separate table, separate login page, stronger rules (longer password,
  optional IP allowlist, every action logged).
- **Personal data:** collect only what is needed (name, email, university, year; phone
  optional). Show member details only to the owning team and to admins, never on public pages.
  Delete or anonymise after the event. Sri Lanka's Personal Data Protection Act may apply, so
  confirm requirements with your university.

---

## 9. Contracts (written in Phase 2, listed here for orientation)

1. **Challenge file format** (YAML, validated by JSON Schema): section 10.
2. **Terminal backend interface:** `start(teamId, challengeId)`, `input(sessionId, bytes)`,
   `verify(sessionId, stepIndex, answerOrNothing)`, `destroy(sessionId)`. Round 1 implements it
   with the simulator; round 2 with the runner.
3. **API contract:** `api/openapi.yaml`. Front-end clients are generated from it.
4. **Scoring rules:** section 11.
5. **Data model:** section 15.

---

## 10. Challenge model

A challenge is a short guided story of **10 to 15 steps** (6 to 8 for the easiest early Linux ones), mixing two kinds of step:

- **Answer step:** a multiple-choice or typed answer that can only be found by looking at the
  team's own machine ("which process holds this port?"). The correct answer is usually generated
  from the machine state, so authors do not type it.
- **Do step:** the team changes the machine and Verify checks the resulting state. A do step may
  reveal a new fault when it passes.

Each step has a weight. Weights add up to the challenge's points.

Rules:

- Checks look at results or evidence, never at "typed the expected command".
- Lazy fixes that AI often suggests (kill the process, `chmod 777`, run as root) are rejected by
  the gate.
- Per-team **seeded values** (ports, process names, file contents) make every team's machine
  different, so a shared answer is useless.
- Hints cost points. Verify is rate limited.
- Every challenge has an automated test: the check fails at the start, passes after the
  reference fix, and rejects known shortcuts.
- Authoring cost is the biggest risk (about 240 to 340 steps for Round 1). Reduce it with a library of
  reusable gate types and answer templates (service state, port owner, file contains, path owner,
  process alive, stays active for N seconds, and so on).

Example (shortened):

```yaml
id: gcpd-evidence-api-down
section: linux
difficulty: medium
points: 25
seed_vars:
  api_port:      { pick: [8081, 8082, 8090, 9001] }
  squatter_name: { pick: ["{{vocab.sync_service}}", "{{vocab.metrics_service}}"] }
steps:
  - { n: 1, kind: answer, weight: 1, prompt: "The {{vocab.evidence_api}} is down. What state does systemd report?",
      options: [failed, inactive, activating, active], answer_from: service_state(evidence-api) }
  - { n: 4, kind: answer, weight: 2, prompt: "Which process already listens on that port?",
      answer_from: port_owner(api_port) }
  - { n: 7, kind: do, weight: 4, prompt: "Keep that process running. Get the API up on another port.",
      gate: { all: [ service_active: evidence-api, process_alive: "{{squatter_name}}" ] },
      on_pass: { inject_fault: "evidence-api dies after 10s: permission denied on its log file" } }
```

The 12 Round 1 Linux challenges come from the human's existing set of 20 Linux labs: pick the best 12
and rewrite each as steps. The other 12 Round 1 challenges are written by Claude and reviewed by the human. Known issues found earlier: a check that matched its own
wrapper process (use anchored patterns or a pidfile); a process-rename trick that does not work
in the shell used by cron; a file-handle check that shows the interpreter instead of the program;
a DNS challenge bypassable through `/etc/hosts`; firewall tooling that may fail inside
containers; shuffle multiple-choice options; add a solution script per lab.

**Release and load.** Admins can release a wave at any moment, so all teams may open 4 new challenges
within seconds, possibly while many are mid-challenge. Build each
team's challenge state lazily, the first time the team opens that challenge, never all at release time.

**Incident triage** (Round 1 and the finals) is a challenge type with no terminal: seeded alerts, log excerpts and
metrics snapshots, with steps like "is user impact real?", "rollback or scale?" and "which deploy
caused it?". Per-team seeding keeps answers unique. An optional short written post-mortem as a judged
bonus is an undecided idea.

Tracks (linux, docker, kubernetes, cicd, networking, incident) are labels in the challenge schema so
committees can reweight them. The Round 1 simulator covers Linux, Docker, Kubernetes, CI/CD and a narrow
networking and web command set (dig, curl -v, ss, nc, openssl s_client, nginx -t). Incident triage has no
terminal. Cut rule: if the networking simulation is not solid by Phase 8, replace those 2 challenges with
extra Linux and Docker and keep networking for the finals only.

---

## 11. Scoring

- Points per challenge as in section 3, split across steps by weight. Track weights are configuration.
- Hint cost and skip forfeits are deducted from that challenge only.
- First-solver bonus decays after release and is awarded once per challenge, decided by the
  **server clock** inside the scoring transaction. The bonus window starts at the challenge's stored released_at.
- Scores are an **append-only ledger**. The leaderboard is derived from it. Corrections are new
  ledger rows (with a reason), never edits.
- Ranking: total points, then the earliest time the team reached that total.
- A leaderboard **freeze** option hides changes during the last N minutes and reveals at the end.
- All numbers come from `config/event.yaml`.

---

## 12. AI policy and anti-cheating

AI is allowed. We cannot stop contestants pasting terminal output or screenshots into an AI, so
we make that slow and tedious rather than pretend to block it.

- Every question concerns the team's own seeded machine. Pasting the question alone gets nothing.
- Steps chain: later steps depend on earlier answers and on changes the team made.
- Outputs are noisy: the relevant line is one of many.
- Gates reject lazy fixes, so blindly pasted AI fixes cost points and reveal nothing.
- About 24 challenges of 10 to 15 steps (fewer for the easiest) is roughly 240 to 340 steps in 3.5 hours, which makes
  copy-pasting everything exhausting.
- Log every attempt with timestamps. Flag suspiciously fast, perfectly correct teams for human
  review.
- Published rule: AI may be used to understand concepts; teams must not paste outputs to obtain
  direct answers. Enforcement is by organiser review and discretion, not by software.

---

## 13. User flows

### 13.1 Visitor to team

```mermaid
flowchart TD
  A["Visitor opens public site"] --> B["Reads Competition, Timeline, Rules, Prizes, Partners"]
  B --> C{"Has a team account?"}
  C -- "No" --> D["Leader registers team: email, password, member details"]
  D --> E["Organiser approves team"]
  E --> F["Team logs in at portal"]
  C -- "Yes" --> F
  F --> G["Challenge list: only released challenges can be opened"]
  G --> H["Open challenge: terminal and steps"]
  H --> I["Answer or do each step, then Verify"]
  I --> J{"All steps done?"}
  J -- "No" --> I
  J -- "Yes" --> K["Points added and leaderboard updates"]
  K --> G
```

### 13.2 Challenge lifecycle

```mermaid
stateDiagram-v2
  [*] --> Locked
  Locked --> Open: an admin releases it
  Open --> InProgress: team opens challenge
  InProgress --> InProgress: step passed or skipped
  InProgress --> Solved: last step passed
  Open --> Closed: round ends
  InProgress --> Closed: round ends
  Solved --> [*]
  Closed --> [*]
```

### 13.3 What happens on Verify

```mermaid
sequenceDiagram
  participant B as Browser
  participant A as API
  participant S as Simulator
  participant D as Database
  B->>A: submit answer or press Verify for step N
  A->>S: check the gate against the team machine
  S-->>A: pass or fail with a message
  A->>D: begin transaction
  A->>D: insert score entry if this step is not already awarded
  A->>D: commit
  A-->>B: result and new progress
  A-->>B: leaderboard update event to all viewers
```

Verify must be idempotent: a double click or retry can never award points twice.

### 13.4 Organiser flow

1. Before the event: configure `event.yaml`, load the challenge pack, approve teams, run the
   dress rehearsal.
2. Event day: open the countdown display on the projector; nothing is released automatically: an admin releases each wave or single challenges from the admin app;
   admin can pause, release now, reset a team's machine, reset a password, disqualify, freeze or
   unfreeze the leaderboard, and post an announcement.
3. After round 1: review flagged teams, then **promote** the top N teams to round 2 (a flag on
   the team; same account).
4. After the event: export results, anonymise member data, archive logs, write the retrospective.

### 13.5 Event-day timeline (relative)

- One week before: dress rehearsal with 15 to 20 volunteers on a shortened event.
- Two days before: code freeze. Only fixes for serious bugs.
- One day before: final backup and restore drill; confirm uptime alerts.
- Round 1: admins release waves of 4 (or single challenges) when they decide, typically about 20 minutes apart;
  admin monitors errors and load.
- After round 1: results, review, promotion.
- Round 2: real terminals; the next section unlocks at about 80% solved.

---

## 14. Phase plan

Each phase ends with something demonstrable. Do not start a phase until the previous one is
demonstrated and the human says go.

### Phase 1: Public landing page (no login) and repo scaffold  **<- start here**

Goal: a public, static, fast page that any visitor can open without logging in, plus the monorepo
and theme system it sits on.

Deliverables:

1. Monorepo created with the layout in 5.3 (empty folders are fine for later apps).
2. `config/event.yaml` with placeholder values, and a loader.
3. `themes/gotham/` and `themes/_template/` with the token and copy keys in section 7.
4. `packages/theme` that turns a theme pack into CSS variables.
5. `packages/ui` with the first shared components (button, nav bar, section heading, card).
6. `apps/site`: the landing page below.
7. CI that builds and lints on every push; a deploy step that publishes the static files.

Landing page content and layout (inspired by the public Bashaway page, restyled with the theme):

- **Header:** event logo on the left; navigation links Competition, Timeline, Rules, Prizes,
  Partners; a prominent **Go to Portal** button on the right. Sticky on scroll. On small screens
  collapse to a menu button.
- **Hero:** event name, a one-paragraph description in the monospace font, and a **Go to Portal**
  button. A subtle themed background (original artwork only). Optional countdown to the next
  milestone (registration close or round 1 start), taken from `event.yaml`. The page must still
  read correctly with JavaScript off.
- **Competition:** what the event is, the two rounds explained in plain words (online simulated
  round, then real-terminal finals), the three tracks (Linux, Docker, Kubernetes) and any extra
  tracks, team size, and how a challenge works (steps, hints, leaderboard).
- **Timeline:** dates from `event.yaml` as a vertical timeline: registration, round 1, results,
  round 2, awards.
- **Rules:** a short summary (team size, AI policy in plain words, fair play, how ties are
  broken) with a link to the full rules document.
- **Prizes:** from `event.yaml`; placeholders until confirmed.
- **Partners and organisers:** logo grid from `event.yaml`; placeholders until confirmed.
- **FAQ:** a short accordion (who can join, team size, do we need to install anything, can we use
  AI, what happens if we lose connection).
- **Footer:** organiser, contact links, community chat link, copyright, and a small
  "inspired by" credit if appropriate.
- **Leaderboard teaser (optional):** a link to the public leaderboard, shown only once the event
  has started.

Non-functional requirements:

- Static output; no API calls needed to render. Fast on a slow phone connection.
- Responsive from 360 px wide to large desktop screens.
- Accessible: semantic landmarks, one `h1`, visible focus, keyboard navigation, text contrast per
  section 7.3, reduced-motion respected.
- Metadata: title, description, favicon, social share image.
- No third-party tracking. Fonts self-hosted.

Acceptance checklist:

- [ ] Opens without login on desktop and phone.
- [ ] Every visible string and date comes from `event.yaml` or the theme pack.
- [ ] Changing the active theme name changes colours, fonts and copy without editing components.
- [ ] Go to Portal points to the portal URL from config.
- [ ] Passes an accessibility scan with no serious issues; keyboard-only navigation works.
- [ ] CI is green and the page is deployed to a real address.

### Phase 2: Contracts and risk spikes

- Write the challenge schema, terminal backend interface, OpenAPI file and data model.
- Throwaway spikes: (a) one challenge in the simulator with about 15 commands; (b) a real server
  with Docker and Sysbox, measuring memory per container and k3d start time and memory;
  (c) 150 simultaneous connections against a bare server.
- Output: written numbers and a go or change decision for each spike.

### Phase 3: Walking skeleton

- Team registration (leader), approval, login, one hard-coded challenge, a terminal with fake
  output, Verify, score recorded, leaderboard updates. Deployed with CI/CD.

### Phase 4: Competition core

- Admin-controlled release (no timers): "Release wave N", release single or selected challenges, a confirmation
  step, one-way and idempotent releases that store the server-clock released_at and who released, an append-only
  audit log, live SSE updates to contestants, round start, end and pause as admin actions, and an optional
  informational "next release planned" note; all released challenges stay open, the transactional score ledger, hint and skip rules, live leaderboard events,
  first-solver bonus with decay, the audit log.
- Admin app: approve teams, release now, pause, reset a team, reset a password, disqualify,
  freeze, announcements, and the countdown display page.

### Phase 5: Simulator engine

Build in layers, testing each: virtual filesystem and command parsing, processes and services,
the gate library, per-team seeded values, replay from seed plus command log, rate limits. Where a
command option is unsupported, print a realistic error. Never ignore silently. Build order: Linux, Docker,
Kubernetes, CI/CD, then the narrow networking command set (dig, curl -v, ss, nc, openssl s_client, nginx -t)
as the last milestone.

### Phase 6: Content

- About 24 challenges (roughly 240 to 340 steps) for Round 1: convert the best 12 of the human's Linux labs
  to steps, and write the other 12 (4 Docker, 3 Kubernetes, 2 CI/CD, 2 networking and web servers, 1 incident
  triage), reviewed by the human. Automated solution test for every challenge. Record what an AI suggests for each and
  confirm the simulator handles it.

### Phase 7: Portal and leaderboard polish

- Challenge list with search, difficulty filter and sorting; challenge page with Task and Hint
  tabs, step progress, terminal and Verify; profile page; public leaderboard.

### Phase 8: Hardening

- A load test with 150 bots pressing Verify at once, plus a per-wave test where about 150 bot teams open
  every wave's 4 new challenges within seconds, including a release while many teams are mid-challenge; a chaos test (kill the server mid-event,
  confirm replay restores every team); backup and restore drill; uptime alerts; security review;
  dress rehearsal with volunteers; code freeze; runbook.

### Phase 9: Run round 1, then review logs and fix issues.

### Phase 10: Round 2 runner

- Runner agent, container lifecycle, terminal bridge (consider reusing an existing browser
  terminal tool), Verify through the check script, Sysbox isolation with escape attempts tested,
  Kubernetes warm pool, a second runner and the failover switch (move teams by changing a runner
  assignment in the database), the finalist challenges (15 challenges; networking and web server
  tooling such as dig, curl, openssl and nginx; and the no-terminal incident triage type), its own dress rehearsal.

### Phase 11: Run the finals.

### Phase 12: Handover

- Write the retrospective, the "how to run the next edition" guide, and the theme authoring
  guide, so the next committee can reuse everything.

Cut order if time runs short: Docker and Kubernetes challenges in round 1, then hint costs, then
the decaying bonus. Never cut the load test, the dress rehearsal or the backups.

---

## 15. Data model (conceptual)

- **Team:** id, name, leader email, password hash, status (pending, approved, rejected,
  disqualified), round2 eligible flag, assigned runner id, created time.
- **Member:** id, team id, name, email, university, year, optional phone. Admin and owning team
  only.
- **Admin user:** id, email, password hash, role.
- **Challenge:** id, section, difficulty, points, release offset, steps (from the YAML pack), pack
  version.
- **Release:** one row per release action: which challenges, released_at (server clock), who released, and an
  idempotency key. A challenge is open when it has a release. Never computed from config or timers.
- **StepProgress:** team id, challenge id, step number, state (open, passed, skipped), time.
- **HintUse:** team id, challenge id, step number, cost, time.
- **ScoreEntry (ledger, append only):** id, team id, challenge id, step number or bonus, points,
  reason, server timestamp. Unique constraint so a step or bonus is awarded once per team.
- **Session:** terminal session id, team id, challenge id, backend (simulator or runner),
  seed, started time, state.
- **CommandLog:** session id, sequence number, input, time (for replay and review).
- **Announcement, AuditLog, EventConfigSnapshot.**

Key constraints: one score award per (team, challenge, step); one first-solver bonus per
challenge; ledger rows are never updated or deleted.

---

## 16. Non-functional requirements

- **Capacity:** design for 150 participants active at the same moment in round 1 (configurable).
- **Concurrency:** one serial worker per team in the simulator; idempotent Verify; database
  transactions for scoring; bounded output buffers and back-pressure for terminal streams;
  reconnect and resume.
- **Reliability:** automatic restart, database backups every few minutes to a different machine,
  uptime alerts, replay of team state after a restart, a failover plan for runners.
- **Security:** hashed passwords, rate limits, CSRF protection, strict input validation,
  separate admin surface, audit log, no secrets in the repository, least privilege.
- **Runner security (round 2):** non-root containers, dropped capabilities, resource limits, no
  outbound internet, the cloud metadata address blocked, a private network with a shared secret
  between api and runner, Sysbox instead of privileged containers.
- **Observability:** structured logs, request metrics, per-team error counts, an admin health page.
- **Accessibility and performance:** see Phase 1 requirements.

---

## 17. Decision log and open questions

Decided:

- Two terminal backends behind one interface (simulated round 1, real round 2).
- One monorepo with separately deployed apps; not many micro-service repositories.
- Separate public site, portal, leaderboard and admin.
- Team-level login; leader registers; organiser approval.
- Go backend; React front ends; PostgreSQL; OpenAPI and JSON Schema contracts.
- Step-based challenges (10 to 15 steps), answer and do steps.
- **[DECIDED, Amendment 2]** Releases are admin-triggered only, with server-clock timestamps, one-way and
  idempotent, and an audit log. No timer or cron opens a challenge.
- **[DECIDED, 19 December 2026]** No hints in Round 1 (Round 2 only); skips allowed; the Round 1 terminal cannot be copied; the simulator offers nano.
- **[DECIDED, Amendment 1]** Round 1: waves of 4 (a grouping only), 24 challenges, 12/4/3/2/2/1 mix
  (Linux, Docker, Kubernetes, CI/CD, networking and web servers, incident triage). Finals: 15 challenges,
  5/3/2/2/2/1 mix, no Terraform. Both rounds cover the same six tracks (Amendment 3).
- Points: by difficulty, 25, 50, 75; Kubernetes 50, 75, 100; incident 100 (owner, 26 December).
- Theme packs and a story-versus-technical split for challenges.
- Gotham theme with a signal-yellow accent on a dark base; original emblem only.
- **[DECIDED, Phase 1]** Look: Gotham dark with the yellow accent. Bashaway supplies structure only (sticky nav,
  Go to Portal, ticker band, horizontal timeline, tiered partners). KodeKloud supplies the lab UI (Task and Hint,
  Question N of M, terminal tab, loading ring with a quote).
- **[DECIDED, Phase 1]** The public site is pre-rendered to static HTML at build time (React `renderToString`,
  then hydrate), because a plain client-rendered Vite page is blank with JavaScript off, which the brief forbids.
- **[DECIDED, Phase 1]** No Tailwind: plain CSS reading theme CSS variables. TypeScript is pinned to 6.x because
  typescript-eslint does not support 7 yet. Tooling: pnpm workspaces, Vite 8, Vitest, ESLint 10 with a local rule
  for the one-parameter-per-line style.
- **[DECIDED, 16 December 2026]** The page renders at 80% size (theme setting tokens.rootFontSize), matching browser zoom at 80%.
  GitHub CI runs lint, typecheck and build only, no tests.
- **[DECIDED, owner override]** Two Batman-like and Joker-like drawings (themes/Art) are used as hero edge
  portraits, cursor-revealed only. The owner accepts the IP risk; they are easy to remove (see 7.3.1).
- **[DECIDED, Phase 1]** Site hosting: GitHub Pages (free, static). Real backend hosting is still [OPEN].
- **[DECIDED, 22 December 2026; TO BUILD before the real event]** Registration must be closed before a round can be started. Starting a round
  while registration is open must be refused with a plain message ("Close registration first."), so nobody can join a team halfway
  through a round and the team list is fixed when play begins. Not built yet: during the testing phase an organiser can start a round with
  registration open. When it is built: refuse `start` in `RoundAction` when `settings.registration_open` is true, show the message in
  the admin, disable or explain the Start button, and add a test. Reset, pause, resume and end are not affected.

Open (use the default until the human decides):

- **[OPEN]** Round 1 size: 50 or about 150 participants. Default: design for 150.
- **[OPEN]** Finalist count. Default: top 12 teams.
- **[OPEN]** Event dates.
- **[OPEN]** Finals duration (probably 4 to 5 hours). If shorter, reduce the challenge count.
- **[OPEN]** Points for CI/CD (suggest 50), networking and web servers (suggest 50 or 75) and incident
  triage (suggest 75).
- **[OPEN]** Whether to include a short written post-mortem as a judged bonus.
- **[OPEN]** Hosting provider and budget cap. Default: decide after the runner spike.
- **[DECIDED]** Event name is The DevOps Hackathon. Edition one theme is Operation Gotham.
- **[OPEN]** Team approval versus automatic approval. Default: organiser approval.
- **[OPEN]** Hint cost percentage and bonus percentage. Defaults in section 3.
- **[OPEN]** Whether the leaderboard is frozen near the end. Default: freeze the last 30 minutes.

---

## 18. Glossary

- **Wave:** a batch of 4 challenges that admins release together. Only a grouping; release is always by hand.
- **Track:** the label of a challenge (linux, docker, kubernetes, cicd, networking, incident).
- **Gate:** the rule that decides whether a step passed.
- **Seed:** the number that generates a team's randomised machine values.
- **Replay:** rebuilding a team's simulated machine from its seed and command log.
- **Runner:** a separate server that runs real containers for round 2.
- **Theme pack:** a folder of tokens, copy, vocabulary and assets that skins the whole event.
- **Ledger:** the append-only list of score entries.

---

## 19. Build log (update at the end of every phase)

The full account of 21 December 2026 (hosting, domain, email verification, the review and its fixes, the screens, the question lock, every decision and how it was done) is in `docs/DAY-LOG-2026-12-21.md`; how to operate the live system is in `docs/RUNBOOK.md`.

### 21 December 2026 (evening): pre-launch review and fixes

- **One driver per question (21 December, late).** A team shares one login and one simulated server per question, so two teammates on the same question undid each other's work and one could reset or skip the other's. The first person to act on a question becomes its driver (`internal/play/driver.go`); a teammate who opens it sees "A teammate is working on this question" and the list marks the card "A teammate is on this". Only the driver can type, Check, Skip and Reset. The lock lives in memory (an api restart frees every lock; the next person to act becomes the driver) and is keyed by login session, so it can say "a teammate" but not who. It holds while the driver's page is open (the page reports in every 20 seconds) for up to 10 minutes without typing or Check, and 3 minutes after the page goes away (closing or leaving the page releases it at once). A teammate gets "Take over now" once the driver's page has been silent for a minute. Endpoints: `POST /challenges/{id}/lock` and `/lock/release`; a refused action answers 423 `challenge_busy`. Tests: `play/driver_test.go`, `TestOnePersonDrivesAQuestion`.

Three independent reviewers (security, infrastructure, product and event day) audited the live system; this is what changed because of them.

- **Registration rules.** A team is 2 to 3 people (the leader plus 1 or 2 teammates; `teams.minSize`, `teams.maxSize` in `config/event.yaml`; the owner set this on 21 December, replacing an earlier 3 to 4 reading). Every person has a name, email, phone (9 to 15 digits), university and year; the leader's member email is always the login email. A person (email) can be on one team in the whole event (unique index on `members`). The leader must tick a consent box (privacy notice and rules shown to the whole team); the moment is stored in `teams.consented_at`.
- **Registration is closed until an organiser opens it** (admin, Teams tab, switch; `settings.registration_open`). `teams.maxTeams` (50, from 150 participants / 3) caps verified teams: the code of a team that does not fit is refused with `event_full` and kept.
- **Unconfirmed teams never hold a name or an email.** A new registration replaces any pending team with the same name, leader email or a member email; pending teams older than 24 hours are deleted every 10 minutes. Approved teams cannot be displaced.
- **Mail.** Codes are sent in the background; at most `HK_MAIL_BUDGET_PER_HOUR` (120) emails an hour leave the whole api (answers 503 `mail_busy` beyond that), so registration cannot burn the Gmail quota or flood strangers. `verify-email` now answers like a wrong code for any team that is not pending (it used to confirm an email was registered).
- **Forgot password** is self service: a reset code to the leader email, `POST /auth/forgot-password` and `/auth/reset-password`, which ends every login of the team. The organiser reset stays as a fallback.
- **Rate limits** are keyed per address plus email (a stranger cannot use up someone else's attempts), IPv6 addresses count as their /64, the address is the last `X-Forwarded-For` entry (the one Caddy adds), and the per-address limits are generous for a campus behind one connection. Too many logins at once (argon2 slots) answer 503 `busy` instead of queueing without end.
- **Rounds end and freeze by themselves** (`TickRounds`, every 15 seconds): the board freezes when `leaderboardFreezeMinutes` are left and the round ends when its time is up, both written to the audit log with no admin. Manual buttons still work; an organiser's unfreeze is not undone.
- **Overload.** At most 20 line breaks per terminal message; the leaderboard is built once a second (and at once after a change) for all viewers; live streams are capped (1,500 in all, 150 per address); a simulated machine may hold 16 MB and 20,000 files in memory; 12 wrong answers to one step in 5 minutes pause answers to that step.
- **Admin.** Edit a team (name, leader email, member details; a corrected leader email on an unconfirmed team gets a fresh code), delete a team that has no points, and download everyone as a CSV. The old Approve button is "Verify manually" (a leader whose email never arrives).
- **Rules and privacy.** The rules on the site were rewritten to match the system (no organiser approval, no hints, skipped steps give nothing, freezing by the organisers, AI allowed, no sharing or double teams). The privacy notice section was added and then removed on the owner's request the same evening; the registration checkbox now only confirms that the team has read the rules. A privacy notice and a retention period are still an open question under Sri Lanka's data protection law.
- **Server.** Containers rotate their logs and have memory and process limits; Postgres is tuned; only the track folders are mounted into the api (never `solutions` or `research`); Caddy sends HSTS and a Content Security Policy. Scripts in `infra/ops/`: `backup.sh` (dump every 10 minutes, kept 2 days, daily copy kept 30 days, with a copy of `.env`), `restore.sh drill|live`, `deploy.sh` (time-tagged build, health check, automatic and manual rollback), `harden.sh` (updates, fail2ban, SSH), `install-cron.sh`, `pull-backups.sh` (copies backups to the owner's PC).
- **Owner decision: no CAPTCHA on registration** (the email code, the hourly mail budget and the per-address limits are the protection; winners and finalists are identity-checked by hand).
- **Still open (owner decisions or things only the owner can set up):** the real contact address (the site still shows a placeholder); who may enter and when student status is checked (finalists and winners); the appeals window and how winners are verified; a mail provider with a verified sending domain (SPF and DKIM) instead of Gmail; an off-VM backup target (the scripts only copy to the owner's PC); an external uptime alert; the 150-connection load test; a restore rehearsal on the second Oracle account a week before the event.

### 21 December 2026: hosting, domain and email verification

- **Hosting decided: Oracle Cloud** (Hyderabad, trial credit; Google Cloud wanted a $30 charge at sign-up). Round 1 runs on one VM (`hackathon-web`, 2 cores, 8 GB, Ubuntu 24.04, shape E5 Flex; the free ARM shape and E4 had no capacity). The stack is the Docker Compose file in `infra/`: Postgres, the api, and Caddy with automatic HTTPS. The VM, network and firewall are created by `infra/oci/create-infra.sh` (OCI command line tool, `cloud-init.yaml` installs Docker), so a second Oracle account (a friend's, for the contest, with a fresh trial credit) is a rerun. Round 2 will need a separate, bigger runner server on the same private network, called only by the api with a secret token; the browser never talks to it (spike (b) still to do).
- **Domain: `devopshackathon.dev`** (free for a year through the GitHub Student Developer Pack, registered at Name.com, auto-renew off, expires 21 December 2027). Site on GitHub Pages at the root domain, apps at `portal.`, `leaderboard.` and `admin.` pointing at the VM. Whoever runs the next edition must renew it or register a new one and change `urls` in `config/event.yaml` plus the DNS records; if it lapses anyone can register the name.
- **Caddy fix:** `auto_https on` is not a valid Caddy value; production uses `HK_AUTO_HTTPS=ignore_loaded_certs`.
- **Dates:** `datesConfirmed: false` in `config/event.yaml` shows "To be decided" on every date of the public site; the home page countdown runs to `placeholderCountdownTo` meanwhile.
- **Email verification replaces organiser approval.** Registering creates the team as `pending` and emails the leader a 6 digit code (valid 15 minutes). The right code sets the team to `approved` by itself (`POST /auth/verify-email`); a team cannot log in before that (`email_not_verified`). Only a keyed hash of the code is stored (`email_verifications`, migration 0005). Five wrong guesses kill the code; resends (`POST /auth/resend-code`) are limited to one a minute and five an hour per team and always answer the same, so they do not reveal which emails exist. Only the leader's email is verified (it is the login); member emails are not. In the admin app a pending team reads "awaiting email code" and the old Approve button is now "Verify manually" for a leader whose email never arrives. Mail goes out through SMTP (`HK_SMTP_*`, see `infra/.env.example`); with no host set the codes are only written to the api log. Tests: `verify_test.go`.
- **Admin login** is a server side session (random token in an `HttpOnly`, `Secure`, `SameSite=Lax` cookie, only its hash stored; 8 hours for admins, 12 for teams), not a JWT, so a login can be ended at once. Passwords are argon2id hashes; sign-in attempts are rate limited.

### End of day, 20 December 2026

Round 1 is complete and tested end to end. What exists: the public site, the portal (teams), the admin app, the leaderboard, the venue countdown screen, the Go API with the simulator, and 24 Round 1 challenges (Linux 12, Docker 4, Kubernetes 3, CI/CD 2, networking 2, incident 1), each with a Gotham story, a solution file with shortcuts and alternatives, and a manual test guide (`challenges-private/TEST-GUIDE.md`).

Done today, in the order it happened (details in the entries below):
- Dropped three Phase 4 leftovers, built the reusable countdown and the venue screen.
- Researched common beginner problems for Docker, Kubernetes, CI/CD, networking and incident work; built 12 challenges and the simulator engines they need (docker, compose, kubectl, git, gh, GitHub Actions, curl, openssl, nginx proxying).
- Rewrote all 24 stories, grouped the admin challenge list by track, ran an impeccable critique of the new screens and fixed it.
- Played all 24 challenges through the real portal page with the test team's own values (25 of 25 each), plus wrong answers and several break paths. Bugs found and fixed: long pastes refused, wide tables wrapped, lowercase sentence starts, a page overflow with announcements, small click targets.
- Terminal: 90 by 24, a narrower terminal font, coloured prompt, tab header, 3 to 5 split with the challenge panel, mistyped `gh`, `git` and `kubectl` words get "did you mean".
- Waiting scene: a detective owl at a GCPD case board, "Big things are on the way . . .", used on the leaderboard (no scores) and the portal list (nothing open), and an admin switch, the cooking page, that hides every challenge from teams.
- Take back: released challenges can be taken back from the admin list and released again later.
- Menus in every app share the website's sliding underline; the leaderboard header uses plain links like the other apps.

Decisions made today: AI use is allowed, so there is no review of fast or perfect attempts; support and release news go through the WhatsApp group (no health page, no "next release" note); no hints in Round 1; releases are reversible (take back); the cooking page is an organiser switch, not a timer.

Plan for 21 December 2026:
1. Owner plays the 24 challenges by hand with `TEST-GUIDE.md` and reports wording, fairness and difficulty problems; fix them. Decide the points (all are 25 now, so hard and easy pay the same).
2. Close the one known gap: a terminal already open on a taken-back challenge keeps accepting typing until the page closes.
3. Phase 1 leftovers on the public site: real dates, prizes, partners, rules and links; a transparent logo and a share image; branch protection in GitHub (owner); check the GitHub Actions run (the `gh` tool is not installed here).
4. Hosting decision, then spike (b) (Docker, Sysbox and k3d start time on a real Linux server) and spike (c) (150 simultaneous connections on a bare server).
5. Start Round 2: the runner for real machines, hints (Round 2 only), the 15 finals challenges.

### 20 December 2026: take back a release

Decision changed: a release is no longer one-way. In the admin Challenges tab an organiser ticks released challenges and presses "Take back" (with a confirmation). Teams stop seeing them at once and cannot open them; points, progress and machines stay; releasing again brings everything back (the first-solver bonus window starts again from the new release, and a bonus already paid is not paid twice). Written to the audit log as `release.take_back`. Endpoint `POST /admin/releases/take-back`; test `TestTakeBackHidesAReleasedChallengeAndReleaseBringsItBack`. Section 17 of this brief still says releases are one-way in its older entries: this entry replaces them.

### 20 December 2026: the cooking page and the waiting scene

- Admin, Round tab: "Show the cooking page" and "Show the challenges again". While the cooking page is on, the portal shows no challenges at all, released ones included, only the waiting scene (the detective owl at the case board) with "Big things are on the way . . .". The server hides the challenges too (list, open and verify are refused), so it is not only the screen. It is a plain switch on the round (`preparing`, migration 0004), unlike a release it can be undone, and nobody loses progress. Tested in `TestCookingPageHidesEveryChallengeUntilItIsSwitchedOff`.
- Portal list: only open challenges are shown, so a challenge that is taken back disappears as if it was never there and the pages close up (no locked tiles; the earlier locked tile idea was dropped on 20 December). With nothing open the list shows the waiting scene. The leaderboard shows the scene when no points are scored. The scene is `InvestigationScene` in `packages/ui`.

### 20 December 2026: stories, admin grouping and a design critique

- All 24 challenges have a full Gotham story: the setting, who is waiting, what is at stake, and (from wave 2) a clue on the trail of Mr. Cipher, as in `challenges-private/linux/STORY.md`. A story sentence may begin with a theme word; the simulator now adds the capital letter.
- Admin, Challenges tab: the list is grouped by track (Linux, Docker, Kubernetes, CI/CD, Networking and web servers, Incident triage), easy first inside a track, with a tick on each track band that picks every locked challenge of that track.
- Impeccable critique of the screens built since the last one (countdown screen, challenge page, admin list), single pass without the engine download. Fixed: the challenge page overflowed the window by about 54 pixels while an announcement was showing (the stage now fills what is left under the header and the announcement); the question jump bars were 5 pixels tall to click (now a 26 pixel target around the same thin bar); the Skip and Reset links were 23 and 28 pixels tall (35 and 33 now); labels under 13 pixels were raised. The countdown screen passed: one clear hierarchy, readable at a distance, no stray decoration.

### 20 December 2026: browser test of the new tracks

All 24 challenges were released and tested in the real portal. Docker challenge 1 was played from question 1 to 13 in the browser (25 of 25): typed answers, a wrong typed answer, a wrong multiple choice answer, a wrong container setting that failed the check, the correct fix, and `clear`. The CI/CD, Kubernetes and networking challenges were opened and played in the terminal (git, gh, kubectl events, `curl -v`, nano save at the new size, Reset machine with its confirmation, the Story tab, the pager with all six track labels). Found and fixed: the 80 column terminal wrapped `docker ps` and `kubectl` tables into a mess (the terminal is now 90 by 24, and nano, `tput` and `ls` follow it), and a vocabulary word that opens a sentence read "the Commissioner" in lower case (a capital letter is now added at the start of a sentence in prose; commands, paths and hostnames are untouched).

### 20 December 2026: the other five tracks (research, simulator, 12 challenges)

Research first, then build. The common beginner problems of each tool were gathered from public troubleshooting guides and forum threads (sources and the table of "what people get stuck on" are in `challenges-private/research/scenarios.md`), and every challenge is built on one or more of them, chained so a fix shows the next fault, with a decoy and rejected shortcuts. Wording is for beginners and the answer steps read the live machine.

Round 1 now has 24 challenges: Linux 12, Docker 4, Kubernetes 3, CI/CD 2, networking and web servers 2, incident triage 1 (the planned mix). Four per wave, two of them Linux. Wave plan in `challenges-private/linux/STORY.md`. Each has a solution file with alternatives and shortcuts that must fail, replayed over 30 to 80 team seeds, and through the real API and terminal.

Simulator engines added (all in `services/api/internal/sim`, driven by the `# sim:` program lines and the new machine sections in `docs/contracts/machine-library.md`):
- Docker: images, containers, published ports (docker-proxy), mounts with permission and free-space checks, restart policies, logs, exit codes, `docker build` from a Dockerfile (COPY, `.dockerignore`, RUN checks), exec, volumes, networks, and `docker compose` (file parsing, `${VAR}` warnings, depends_on with health, recreate by config hash, down -v).
- Kubernetes: deployments with a rolling update controller, revisions and `rollout undo/restart/status/history`, pod states worked out from the template and the age (ImagePullBackOff, CrashLoopBackOff with real backoff, Pending, OOMKilled, readiness), services and endpoints, NodePort, config maps read at pod start, events, `kubectl get/describe/logs/apply/delete/set/scale/patch/exec/run`.
- CI/CD: git (status, add, commit, branch, switch, push with upstream, merge fast-forward, mv, restore, log, diff), `gh run list/view --log-failed`, `gh secret`, `npm install/ci/test`, and a GitHub Actions engine (triggers with branch globs, jobs and needs, `if` expressions, secrets, token permissions, setup-node and engines, known action versions, continue-on-error, YAML errors reported on the line a person would fix).
- Network: other machines with open, closed and filtered ports, expired certificates and slow pages; a new `curl` (verbose stages, exit codes 6, 7, 22, 28, 35, 60, `-w`, `-o`, `--max-time`, `--resolve`), `openssl s_client` and `x509`, `nc -zv`; nginx locations, upstreams and proxying with 502 and 504 and their log lines, 403 on unreadable folders; `sed` text commands (a, i, c); `$?` read when its command runs.
- Challenge files are found in any track folder next to the Linux one; the contracts schema, gate list and answer templates cover the new names; every private challenge passes `packages/contracts`.

Decision: no hints in Round 1 still holds, so the wording of each step carries the nudge. Not covered yet: browser checks of the new screens with a real learner, the Round 2 runner for these tracks, balancing of points between easy and hard challenges (all 25).

### 20 December 2026: the countdown screen, and three features dropped

- Decided by the owner: AI help is allowed in public, so the job is to make answers hard to get in one shot, not to detect perfect or fast attempts. The review page (`/admin/review/attempts`) is dropped. Teams ask the organisers in the WhatsApp group, so the admin health page is dropped. Release plans are announced in the same group, so the "next release planned" note is dropped (the column and API field exist but nothing uses them).
- Built: the venue countdown at `/countdown` on the leaderboard host. It shows "Round 1 starts in" (planned start from `config/event.yaml`), then "Round 1 ends in" while running, a frozen "paused" clock, and "ended". It follows the server clock, not the projector's.
- The clock: migration `0003_round_clock.sql` adds `paused_at` and `paused_seconds`. `GET /event` rounds now carry `plannedStartAt` and `endsAt` (start + `durationHours` + pauses; while paused it moves later every second so the time left stays still). Starting, pausing and ending are still organiser actions; nothing here is a timer that changes a round.
- One reusable `Countdown` (`packages/ui`) serves the public site and the venue screen. New options: `show` (which tiles, seconds included), `clockOffsetMs`, `frozenAtIso`, `size="large"`. The site's hero uses the defaults and looks as before.
- Test: `TestRoundClockShowsTheEndAndMovesWhilePaused`.

### End of day, 19 December 2026: what changed today

Order of work: Phase 2 contracts and simulator spike, the 12 Linux challenges, the full simulator and nano, Phase 3, Phase 4, then the front end rework. Details of each part are in the entries below this one; this is the day in one place.

Challenges and simulator
- The user's 20 Linux labs were merged and hardened into 12 challenges with one Gotham story (Commissioner, the Vigilante, the villain Mr. Cipher). Names, ports and values are seeded per team. Every challenge lists its reference solution, alternative fixes and shortcuts that must fail. All of it lives in `challenges-private` (see `linux/STORY.md`).
- The simulator (`services/api/internal/sim`) is a virtual Ubuntu: files, accounts, sudo, processes, systemd, cron, nginx, ufw, DNS, SSH, about 150 commands, a nano editor, a line editor with history and Tab, aliases, variables, one line loops. Machines are rebuilt from a seed plus the command log. Checked with 200 seeds per challenge, 240,000 random inputs, the race detector, and 150 teams at once.
- Every solution, alternative and shortcut is replayed through the real API and terminal in `solutions_api_test.go`.

Platform
- Phase 3 (walking skeleton) and Phase 4 (competition core) are built and tested: see the two entries below. Added after those entries: skip any question, reset machine, typing stops when a round is paused or ended, `HK_URL_*` build settings, caching headers that stop old pages being served.
- Leaderboard rows now carry the team leader's university (`LeaderboardRow.university`).

Front end (all driven by the theme pack, one icon library: Phosphor)
- Header: the product logo, a yellow product block, a x, and the committee logo (from `config/assets`). Links, profile icon and log out sit on the right. The leaderboard header has Website and Open portal buttons.
- Portal: plain centred login, challenges four per page with a pager, a two panel challenge page (question and terminal, no copy from the terminal, a pause before Next), profile with a centred team header and outlined member cards with a round initials badge, separate change password page.
- Leaderboard: results board with place, team, points and university cells, ten per page, search by name, sort by points or name, top three always lit, first place solid, Round 1 and a disabled Final toggle, projector mode.
- Copy was cleaned with the no-ai-slop skill and the portal was reviewed with impeccable (degraded mode, no engine download). Skills installed in `~/.claude/skills`: `no-ai-slop`, `impeccable`.

Decisions taken today
- No hints in Round 1 (kept for Round 2). Skips allowed in Round 1.
- Round 1 terminal is not copyable.
- nano is supported in the simulator; vim and vi tell the learner to use nano.
- All 12 Linux challenges are worth 25 points (open question: pay more for the 15 step capstones).
- Local test passwords live only in the gitignored `infra/.env`.

Still open
- Phase 4 leftovers: countdown display page, review of fast or perfect attempts, admin health page, the next release note.
- Phase 5 onwards: Docker, Kubernetes, CI/CD, networking and incident tracks and their simulators.
- Spikes (b) Docker, Sysbox and k3d on a real server, and (c) 150 connections against a bare server.
- Hosting is undecided. GitHub CI results were not checked (no `gh` on this machine).
- Phase 1 leftovers: branch protection, placeholder content, transparent logo, share image.

### Phase 3: walking skeleton (19 December 2026)

Built and tested: register a team, organiser approval, login, release a challenge, a real terminal in the browser, Verify,
score recorded, leaderboard updating live, all running in containers. Unlike the plan ("a terminal with fake output") it uses
the real simulator and all 12 Linux challenges.

What exists:
- `services/api` (Go): teams, argon2id logins with database-backed sessions (cookie `hk_team` or `hk_admin`, httpOnly, same
  site), CSRF token derived from the session, Origin checks, rate limits on login, registration, Verify and terminal input;
  challenge catalog loaded from the private challenge folder into PostgreSQL; releases (one way, idempotent, audit logged);
  round start, pause, resume, end and freeze flag; per team machines built lazily on first open; every terminal input written to
  `command_log` before the machine sees it, so after a restart a machine is rebuilt by replay (proved in a test and in a browser);
  Verify with an idempotent score ledger (unique award per team, challenge, step); leaderboard and per team events over
  server-sent events; the terminal over a WebSocket with a server-side line editor (echo, backspace, arrows, history, Tab
  completion, Ctrl+C, Ctrl+U/W/L) that passes raw keys through while nano is open, and redraws nano if the page reloads.
- `apps/portal`: login, register (up to 4 members), challenge list that updates when something is released, challenge page
  with seeded story, steps that unlock in order, shuffled answer options, Verify buttons and an xterm.js terminal fitted to
  the pane. `apps/leaderboard`: live standings, projector mode with `?tv=1`. `apps/admin`: approve, reject or disqualify
  teams, release challenges behind a confirmation dialog, start, pause and end the round.
- `packages/api-client` (types generated from `api/openapi.yaml`, with a CI check that they are fresh) and `packages/app-kit`
  (theme plugin for Vite, shared components and styles). A Go test keeps the served routes and `openapi.yaml` in step.
- `infra`: api image (distroless), web image (Caddy plus the three apps), compose files, GitHub Actions: CI builds the api and
  both images; "Deploy stack" pushes images to ghcr.io and updates a server over SSH when the `HK_DEPLOY_*` secrets exist.

Decisions taken (change them if wrong):
- Every app talks to the api at `/api/v1` on its own origin; Caddy forwards only the paths that app needs (the portal host has
  no admin paths, the leaderboard host is read only). So cookies are never cross origin.
- All api settings use the `HK_` prefix (`HK_DATABASE_URL` and so on) so another project's variables on a machine cannot leak in.
- A team's seed is HMAC(session secret, team, challenge). Changing `HK_SESSION_SECRET` changes every machine; set it once.
- The terminal is 90 by 24 (it was 80 by 24 until 20 December, when docker ps and kubectl tables wrapped into a mess) and the portal shrinks the font to fit it, because nano draws for that size.
- Browsers treat Ctrl+X as cut, so the portal terminal sends it explicitly; Ctrl+C copies only when text is selected.
- Verify is limited to about 2 a second per team (burst 6). Steps unlock in order in the screen only; the api accepts any step.
- Hosting is still open. The images and compose file run on any Linux server with Docker.

Not built yet (planned for Phase 4 and later): hints and skips (the api answers 501), first solver bonus and decay, announcements,
password reset and team reset, audit log viewer, health page, the countdown display page, the freeze behaviour (the flag is
stored but the board does not hide changes), the other challenge tracks, backups, and the load test.

Tested: Go integration tests against PostgreSQL 16 (registration, approval, login, release idempotency, play, restart recovery,
security rules, live stream, route list against the spec) and a full pass in a real browser: registration form, approval,
challenge release and round start in the admin app, login, terminal commands, nano with Ctrl+O and Ctrl+X, a server restart
with a page reload in the middle of nano, answer and do steps, live leaderboard, then the same through the container stack
behind Caddy.

### Phase 4: competition core (2026-12-19)

Decision from the human: no hints in Round 1. Hints are kept for Round 2 (the endpoint still answers "not implemented" and the portal shows no hint control). Skips stay in Round 1.

- Scoring: the first team to finish a challenge gets a bonus of 20% of its points, fading to zero over 30 minutes from the challenge's stored release time (`config/event.yaml`, `scoring`). One bonus per challenge, decided inside the scoring transaction by a unique index.
- Leaderboard freeze: freezing saves the standings and everyone sees that copy until the organisers unfreeze. No timers; it is an admin action.
- Admin: announcements (pushed live to every team), audit log view, score corrections (a new ledger row with a reason, never an edit), reset a team's password (one-time password, the team is signed out and must choose its own), reset a team's machines (points stay).
- Portal: profile icon and `/profile` (team name, login email, leader, member details, change password), forced password change after a reset, announcement bar under the header, header links on the right, plain Challenges title.
- Guards: a test checks that every route is forwarded by `infra/Caddyfile` (a missing path answered 404 in the real stack but not in the tests).
- Not built: the countdown display page, review of fast or perfect attempts (`/admin/review/attempts`), admin health page, the "next release planned" note.

### Phase 3, test and fix pass (2026-12-19)

- Every reference solution, alternative fix and shortcut of all 12 challenges is now replayed through the real api and terminal (`solutions_api_test.go`), not only inside the simulator. Plus tests for skipping and answering later, wrong-answer limits, a paused or ended round, duplicate accounts, release rules, disqualify and reinstate, a nano file and the handover note across a restart.
- Found and fixed: typing was not stopped when a round was paused or ended (only Verify was); the terminal allowed only one key a second after a burst of 30; nano went blank (the no-copy handler cleared the screen); the terminal could overshoot its panel; `which`, `type` and `command -v` did not know sudo; Escape swallowed the next key; invisible characters could change a typed command; the portal linked to a placeholder leaderboard address; browsers kept an old `index.html` after an update (now `no-cache`, with hashed assets kept for a year); the challenge list had no order.
- Added: skip any question (no points, can be answered later), reset machine (fresh machine, points and finished questions kept), `HK_URL_*` build settings for the apps' own addresses.
- Still missing (Phase 4): hints, first-solver bonus, announcements, password and team resets, audit log view, leaderboard freeze behaviour.

### Phase 3, follow-up (2026-12-19)

- Simulator: real `clear` and `history`, aliases (`ll`, `la`, `l`, and `alias`), `su`, `sudo -i` and `sudo su` with `exit`, shell variables, `$?`, `!!`, one-line `for` and `if`, `~` expansion, and a prompt that follows the user. About 50 more commands (sort, uniq, cut, awk, xargs, diff, stat, tree, test, free, uptime, lsblk, mount, apt and others), and full rewrites of ls, grep, find, sed, head, tail and wc. Heredocs and multi-line loops are still not supported. 240,000 random inputs, 200 seeds per challenge and the race detector all pass.
- Apps: portal, leaderboard and admin restyled on the ClickHouse DESIGN.md rules (flat surfaces, hairline borders, tight headings, one accent), with stat tiles, a split sign-in page, a step timeline and a terminal window. All colours, fonts and radii still come from the theme pack.

### Phase 2, part 1: contracts (18 December 2026)

Written and checked (lint, typecheck, 24 tests, Go vet all pass; `pnpm run ci` passes):

- Challenge file format: `content/challenges/challenge.schema.json` (JSON Schema 2020-12) plus a worked example in
  `content/challenges/_example/`. `packages/contracts` validates files against the schema and runs the rules a schema
  cannot express (consecutive step numbers, weights add up to points, 10 to 15 steps or 6 to 8 for easy). Gate checks
  and answer templates are listed in `docs/contracts/gate-library.md`.
- Terminal backend interface: `services/api/internal/terminal/backend.go` (Start, Input, Verify, Destroy, optional
  Replay, shared errors) and `docs/contracts/terminal-backend.md`.
- API contract: `api/openapi.yaml` (OpenAPI 3.1, validated in tests). Releases exist only as `POST /admin/releases`
  with an `Idempotency-Key`; no timer endpoint exists and a test guards that.
- Data model: `services/api/migrations/0001_init.sql`. Append-only ledger and audit log by trigger, one award per
  (team, challenge, step), one first-solver bonus per challenge, `releases` and `release_items` (one-way), `round_state`
  for start, pause, end and freeze, a `leaderboard` view. Run on PostgreSQL 16 (18 December 2026): all statements apply, the ledger
  rejects updates and deletes, a duplicate award and a second first-solver bonus fail, and the leaderboard view ranks correctly.

Decisions taken while writing (change them if wrong):
- Incident triage is backend `none` and carries seeded `evidence` items instead of a machine.
- Each challenge names a `reference_solution` and `shortcuts` by id; the scripts live in `challenges-private`.
- Terminal transport is a WebSocket per session with a plain POST fallback.
- The api stores each input in `command_log` before the backend sees it.

Phase 2, part 2: the 12 Linux challenges (18 December 2026). The owner's 20 labs (`linux-troubleshooting-labs.md`, in
the folder above `platform/`) were merged into 12 hardened challenges, kept in the PRIVATE repository under
`challenges-private/linux/`, 25 points each (300 in all, 144 steps). Each file documents, in its own `design` block and
header comment, which labs it combines, how it was hardened, the reference fix and known pitfalls. Ten files merge
labs in pairs (1+2, 3+4, 5+13, 7+9, 6+8, 10+20, 11+12, 14+19, 15+16, 17+18); two capstones stack skills from several labs
in new layouts to reach twelve. Hardening applied everywhere: per-team seeded names, ports and tokens, typed answers,
chained steps, decoys that must survive, lazy fixes rejected by gates (777, `ufw disable`, kill only, deleting files).
The contracts package validates them (shape, step numbers, weights, 10 to 15 steps, answer templates, placeholders in
every theme pack). To support them the schema gained machine sections (users, mounts, fill, archives, firewall,
resolver, ssh_keypair, process behaviours) and about 25 gate checks, listed in `docs/contracts/gate-library.md` and
`docs/contracts/machine-library.md`; four vocab keys (`news_site`, `archive_service`, `report_service`, `market_site`)
were added to both theme packs. None of this has run in a simulator yet: the Phase 5 simulator must implement every
gate, template and machine section used, and each challenge still needs its solution and shortcut scripts in
`challenges-private` (Phase 6). Several labs were lightly renamed (for example lab 11's wait for cron now uses a virtual
clock), and the original lab 16 and 17 checks that ran from a second container become `reachable_from_outside`.

Spike (a), the simulator, full result for the Linux pack (18 December 2026). `services/api/internal/sim` now runs all 12 Linux
challenges. It has 85 commands, about 40 gate checks, about 40 answer templates and models for the filesystem with mount limits,
accounts and sudo, processes and signals, systemd, a virtual clock with cron, an nginx config parser, ufw, DNS, SSH and curl.
Every challenge has a reference solution and shortcut scripts in `challenges-private/solutions/<id>.yaml`. Measured: on 80 team
seeds per challenge, every do step fails on the starting machine, a wrong answer never passes, the reference solution passes every
step for the full 25 points, and every shortcut script (kill only, chmod 777, ufw disable, rm of an open log, and so on) leaves its
target steps failing. Deliberately breaking a solution or a shortcut makes the tests fail, so they do detect problems. 150 teams
playing the 12 challenges at once: 1.4 ms and about 17 KB per session to start, 35 ms to solve all of them, no data races under the
Go race detector (run in Docker). The simulator found real problems in the challenge files, now fixed: a gate that passed on the
starting machine, a gate that checked the wrong process name, a wrong answer option, a step order that could not be satisfied, a
"shortcut" that was not one, and answers that depend on the moment they are asked (new `freeze` flag on answer steps). Decision: GO for
the simulator for Round 1. A nano editor was added afterwards at the owner's request (19 December 2026): full screen, raw keystrokes in, ANSI screen out, Ctrl+O, Ctrl+X with the save question, cut and paste, search, go to line, permission checks on save; tested with unit tests and in a real pseudo-terminal. Known limits are in `services/api/internal/sim/README.md` (mainly: no here-documents). Not yet done for the simulator: wiring it into the HTTP API (Phase 3), the Docker, Kubernetes,
CI/CD, networking-tool and incident challenges (Phase 5 and 6), and a replay test that also reproduces clock advances made by Verify.

Earlier, first result of spike (a) (18 December 2026). `services/api/internal/sim` is a working round 1 simulator for
`night-shift-onboarding` behind the `terminal.Backend` interface, with a playable terminal (`go run ./cmd/simplay -seed 7`
from `services/api`). It has 17 commands (hostname, whoami, pwd, uname, echo, id, cat, ls, grep, wc, getent, visudo,
sudo, useradd, usermod, userdel, plus pipes, `;`, `&&`, `>` and `>>`), 8 gate checks and 3 answer templates, about 1,100
lines of Go with tests. Measured: all 8 steps solve to 25 of 25 points using only shell output for the facts; every do step
fails on the starting machine; shortcuts (root group instead of sudo, userdel without -r) are rejected; commands without
sudo are denied and a redirect into /etc fails even with sudo, as on a real server; unsupported commands and flags print
realistic errors. Replay from seed plus command log rebuilt the machine exactly after a simulated restart. 150 teams at
once: 1.1 ms and about 20 KB per session to start (mostly parsing the challenge file, which should be cached), 15 ms to run
about 15 commands and 8 verifies for all 150, and the Go race detector (run in Docker, because the local compiler has no
64-bit cgo) found nothing. Decision: GO for the simulator approach, with one caveat. This was the simplest challenge
(accounts and files only). Services and systemd, processes and cron on a virtual clock, nginx config checks, mounts and
disk usage, ufw, DNS and SSH are not tried yet, and those carry the real cost: 12 Linux challenges use about 25 gate
checks, 45 answer templates and 8 machine sections. Rough estimate for the full simulator: 4,000 to 8,000 lines of Go.
Findings: answers must be frozen from the starting machine (done here); Verify uses 1-based step numbers; challenge files
should be parsed once and cached. Next for this spike: run a second, harder challenge (`web-server-wont-start`) to test the
service, process and nginx models before Phase 5 is committed to.

Full test pass (19 December 2026): see `docs/reports/2026-12-19-simulator-test-report.md`. All checks pass; it found and fixed 6 groups of problems (including
`usermod -a -G`, three crash bugs found by random input, and about 20 commands a learner would reasonably try). The simulator is ready to be
wired into the API in Phase 3. Not covered: anything through a browser, nano in a real Windows console, human playtesting.

Not started: spikes (b) and (c) and the rest of (a) (Docker plus Sysbox memory and k3d start time on a
real server; 150 simultaneous connections), the go or change decisions, and the generated `packages/api-client`.

### End of day, 16 December 2026: Phase 1 status

State: the public site is built, live on GitHub Pages at https://thedevopshackathon-cssc.github.io/platform/ and
pushed to main (latest commit f52d11c). Local `pnpm check` passes (lint, typecheck, 13 tests, build, built-page
verification, every theme pack). GitHub CI runs only `pnpm run ci` (lint, typecheck, build): the owner wants no
tests in CI for now.

Done today, beyond the scaffold below:
- Owner logo (yellow mark, white name) and the CSSC logo in the header as "The DevOps Hackathon x CSSC", and in the footer.
- Hero: logo, particle "Operation Gotham" line, static Team Registration button (opens urls.portalRegister), split-flap
  countdown (days, hours, minutes) near the ticker strip. Hero portraits (themes/Art drawings, converted by
  apps/site/scripts/make-portraits.mjs) at the edges, half of each face, shown only under the cursor; owner accepted
  the IP risk (section 7.3.1).
- Page-wide hidden mesh of original motifs revealed under the cursor, drawn behind the page and cut away around text.
- Competition trail (The DevOps Labs, Online round, Final round), six equal track boxes in their own colours,
  timeline, rules as long cards lit by the cursor, prizes, partners, About CSSC with the photo strip (photos in
  CSSC_PHOTOS, named 1.jpg to 5.jpg, resized at build), FAQ, footer. Yellow separator line after each section except the last.
- Type: Bricolage Grotesque (headings), Archivo (wide), Schibsted Grotesk (body), Martian Mono. Whole page scaled
  to 80% with the theme setting tokens.rootFontSize.
- Amendments 1 to 3 folded into the brief and config/event.yaml (admin-controlled release, 24 challenges in waves of 4,
  12/4/3/2/2/1 track mix in Round 1, same tracks in the finals). No site text promises timed release.
- Particle fly-in made time-based so it finishes on schedule on slow computers; per-frame cost of the cursor effects
  cut (cached measurements, throttled frames).
- QA: axe scan clean (one real contrast issue fixed), reduced-motion behaviour verified, keyboard check clean, build
  with the Pages base path (/platform/) verified.

Not done or not verified: Lighthouse; Firefox and Safari; a real phone; branch protection; the `owners` team (CODEOWNERS
line is commented out until more people join, see docs/handover.md); real contact email, portal and leaderboard
addresses, dates, prizes, partners, rules and community links; points for CI/CD, networking and incident triage;
finals duration; an SVG or transparent PNG of the logo; a designed social share image; tracks and About links in the
top menu. Owner-only GitHub steps still open: branch protection requiring the CI job. Done: Pages enabled, Actions
spending limit $0.

Next: Phase 2 (contracts and risk spikes). Start from the challenge file schema, the terminal backend interface,
the OpenAPI file and the data model, with the admin-controlled release model from Amendment 2.

### Phase 1: public landing page and scaffold (done, 16 December 2026)

What exists:

- Monorepo in `platform/` with pnpm workspaces: `apps/site`, `packages/ui`, `packages/theme`, `packages/config`,
  `themes/gotham`, `themes/_template`, `config/event.yaml`. Empty placeholders for portal, leaderboard, admin,
  api, runner, challenges and infra.
- `config/event.yaml`: validated by a zod schema; a typo fails the build with the key named.
- Theme packs: tokens, fonts, effect switches, vocabulary (`{{vocab.city}}`) and all public copy. `_template` is a
  complete neutral light pack. `HACKATHON_THEME=<name>` builds the site with any pack (used by `pnpm check:themes`).
- Public site sections: header, searchlight hero with particle edition name and countdown, ticker band, competition
  with a working step demo, tracks bento, timeline, rules with AI policy, prizes podium, partners, FAQ, footer,
  and a once-per-session loading splash. All effects (cursor spotlight, particle scatter, magnetic button, border
  glow, scroll reveal, splash) are switchable in the theme pack and obey reduced motion.
- CI: one path-filtered workflow with a single "all checks passed" job, cancel-superseded runs, pnpm cache.
  Deploy workflow publishes the site to GitHub Pages. Both call local commands (`make check`).
- `make check` runs lint, typecheck, tests (theme contrast 4.5:1, placeholder resolution, config validity), build,
  a dist verifier (landmarks, one h1, no unresolved text, no third-party assets, size budgets), and a build of every
  theme pack.

Amendment 3 applied (16 December 2026): Round 1 mix is 12/4/3/2/2/1 (config/event.yaml trackMix). The site shows
all six tracks as equal boxes in one grid, with no "final round only" row.

Amendment 2 applied (16 December 2026): release is admin-controlled. config/event.yaml now has waveSize and an
optional plannedIntervalMinutes hint (no release interval). Site text no longer promises timed release: the
rules say organisers open challenges in waves of 4 and new ones appear by themselves, the timeline note says
"opened by the organisers", and the FAQ gained "When do challenges open?".

Amendment 1 applied to the site and config (16 December 2026): config/event.yaml now holds waveSize,
waveIntervalMinutes (since replaced by a hint, see Amendment 2), challengeCount and trackMix for both rounds. The tracks section shows all six tracks as
equal boxes, each in its own colour (Linux, Docker, Kubernetes, CI/CD, networking and web servers, incident
triage); the site does not separate final-only tracks. Rules, timeline and ticker text now describe waves. Points for
the three new tracks show as "Points to be announced" until decided.

Revision after owner review (16 December 2026): hero made minimal (placeholder logo, one plain line, countdown in
months/days/hours/minutes/seconds above one centred Go to Portal button). The log-text spotlight and the step demo were
removed. Cursor reveal is now a page-wide hidden mesh of original Gotham-city motifs (signal lamp, skyline, terminal,
server, gear) with a small radius (`effects.revealRadius`, tile in `assets.mesh`). Landing copy rewritten in plain
language. Batman figures or art were declined: they are Warner Bros and DC property and section 7.3.1 forbids them.
A reusable `EmptyState` (assets.waiting, copy.states) covers not-released and frozen screens for the portal and leaderboard.

Second revision (16 December 2026): owner logo added (themes/gotham/assets/logo.webp, yellow mark, white name; accent
set to the logo yellow #FCC900). Cursor reveal is a canvas behind the page that cuts the art away around any text,
card, button or image, so it only shows on empty background. Hero enlarged to fill the first screen minus the ticker
strip, which stays visible. Hero copy: organised by CSSC, first university-level DevOps hackathon, 2027 is the start.
Countdown shows days, hours and minutes. Particle line assembles from a swarm, shimmers, and swirls from the cursor.

Changes to this brief: organisation name, fonts, section 17 decisions above, `packages/config` added.

Still open or to do by the owner: see the end-of-day status above (this list is kept for history).

Next (Phase 2): contracts and risk spikes (challenge schema, terminal backend interface, OpenAPI, data model; the
simulator, runner and 150-connection spikes).

### 22 December 2026: round reset and fresh start

- **Reset round** (admin, Round 1 tab): a new `reset` round action puts a round back to "not started" and clears its clock, freeze, waiting screen and saved
  leaderboard snapshot. Teams, scores and released challenges are kept. Needed because an ended round could not be started again, which made rehearsals
  impossible. Tested (`TestResetRoundPutsItBackToNotStarted`) and logged in the audit log. The Round 1 page text no longer says nothing runs on a timer (the
  round freezes and ends by itself).
- **Decision (owner):** keep the test teams for now; clear the database before the real contest. `infra/ops/fresh-start.sh` does that (see RUNBOOK.md section 4).
  It needs an exact confirmation phrase, takes a backup that is never pruned, and clears everything in one transaction; only the admin account, the challenge
  list and the database structure stay. Tested on a throwaway copy; not yet run on the live database.
- **Shared header:** below 1100px wide the logo, menu and account no longer fit in one row (the CSSC logo ran into the menu at 1024px); the header now takes
  two rows there, as it already did on phones.
- **Ended round (owner decision):** once a round has ended, a team sees one plain line, "The round has ended.", in place of the challenges (no animation, no
  cards), on the list and on a challenge page it is sitting in, switching on its own without a reload. The server enforces it: after the end no challenge counts
  as released for a team (`isReleased` and `ListChallenges` check `status = 'ended'`), so the list is empty and a challenge page is "not found", and opening,
  checking, skipping, resetting and typing were already refused while the round is not running. Test: `TestEndedRoundShowsNoChallengesAndAllowsNoPlay`.
  Not started and paused behave as before (paused keeps the challenges visible but nobody can type).
- **Marked for later (owner):** registration must be closed to start a round. Recorded in section 17 as a decision still to build; it is not enforced
  yet because this is the testing phase.
- **Live data:** Round 1 was reset by hand in the live database at the owner's request after the rehearsal ended (backup taken first, audit entry `round.reset`).

### 23 December 2026: email through Brevo, setup guide

- Codes sent from the committee Gmail went to spam. Mail now goes through Brevo's SMTP relay as `no-reply@devopshackathon.dev`, with the domain's ownership, DKIM
  and DMARC records at Name.com. No code change was needed to switch provider; only `HK_SMTP_*` on the server. Inbox delivery still to be confirmed.
- The sign-up and password reset emails were rewritten in plain language, with the code at the end of the subject. Deployed as `20261223-044142`.
- The whole setup (domain, DNS, server, email, deployments) is written up in `docs/SETUP-GUIDE.md`.

### 23 December 2026: challenge fixes and points

- Points by track as decided (see section 3). Every step weight in Docker, incident and Kubernetes was scaled to match.
- A skipped question is now final: Check answers 409 `step_skipped`. Later questions often state earlier answers, so skip then answer was a leak.
- "No space left on device" names the cron file it checks and accepts `-mtime +0`. The incident LOG_LEVEL question moved before the clean-up (new step 11) and asks from the live container.
- All 24 challenges are reviewed in `challenges-private/CHALLENGE-REVIEW.md` (private, contains answers).

### 26 December 2026: no time limit on a round

- A round runs until an organiser ends it (owner). The automatic end and the automatic leaderboard freeze are removed, for both rounds. Freeze and end are buttons in the admin. The leaderboard shows "is running" in place of a countdown.

### 26 December 2026: questions reworked

- All 75 multiple-choice questions replaced by typed facts found on the machine, or tasks. Step counts unchanged.
- Points now follow difficulty (section 3). The public track list shows the ranges.
- Simulator: process numbers differ per team, `stat -c` works, a finished pod logs what it echoed, `/etc/os-release` has the codename, the image build check finds the COPY line by name, and there is a `cert_expiry_date` answer template.
- Challenge cards show a short name (`card_name` in the challenge file, approved by the owner); the long title stays as the heading inside. The reboot challenge title now says the market stays down.
- Open: some answers are still the same for every team, and small numbers can be guessed within the wrong-answer limit.

