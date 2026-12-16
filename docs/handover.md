# Handover checklist

Everything the event depends on. Keep this list current so a new committee can take over.

## Accounts and ownership

- [ ] GitHub organisation `thedevopshackathon-cssc`: at least two owners (name them here).
- [ ] LATER, when more people join: create the team `owners` and turn on the CODEOWNERS line (it is commented out
  in `.github/CODEOWNERS` until then).
- [ ] Repositories: `platform` (public), `challenges-private` (private, holds answers and solution tests).
- [ ] Branch protection on `main`: pull request required, only the "all checks passed" job required.
- [x] Actions spending limit set to 0 (organisation Settings > Billing; done 16 December 2026).
- [x] GitHub Pages enabled (Source: GitHub Actions). Live at https://thedevopshackathon-cssc.github.io/platform/

## Domains and hosting

- [ ] Domain name and who controls the DNS.
- [ ] Site address, portal address, leaderboard address, admin address, api address (all in `config/event.yaml`).
- [ ] Hosting provider for the api and runners (open decision, see `docs/BRIEF.md` section 17).

## Secrets (never in the repository)

- [ ] List each secret, where it is stored, and who can rotate it. None exist yet in Phase 1.

## Event content to confirm

- [ ] Dates, prizes, partners, rules document link, community chat link, contact email.
