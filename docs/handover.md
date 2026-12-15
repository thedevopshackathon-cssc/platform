# Handover checklist

Everything the event depends on. Keep this list current so a new committee can take over.

## Accounts and ownership

- [ ] GitHub organisation `thedevopshackathon-cssc`: at least two owners (name them here).
- [ ] Team `owners` exists (CODEOWNERS points at it).
- [ ] Repositories: `platform` (public), `challenges-private` (private, holds answers and solution tests).
- [ ] Branch protection on `main`: pull request required, only the "all checks passed" job required.
- [ ] Actions spending limit set to 0 (organisation Settings > Billing).
- [ ] GitHub Pages enabled (Settings > Pages > Source: GitHub Actions).

## Domains and hosting

- [ ] Domain name and who controls the DNS.
- [ ] Site address, portal address, leaderboard address, admin address, api address (all in `config/event.yaml`).
- [ ] Hosting provider for the api and runners (open decision, see `docs/BRIEF.md` section 17).

## Secrets (never in the repository)

- [ ] List each secret, where it is stored, and who can rotate it. None exist yet in Phase 1.

## Event content to confirm

- [ ] Dates, prizes, partners, rules document link, community chat link, contact email.
