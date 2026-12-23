# Runbook: running the platform

How to look after the live system. Written 21 December 2026. The story of how it was built is in
`docs/DAY-LOG-2026-12-21.md`, the whole setup (domain, server, email, deploys) is in `docs/SETUP-GUIDE.md`; decisions are in `docs/BRIEF.md`. Passwords are never written here; section 11 says where each lives.

---

## 1. What is where

| Thing | Where |
| --- | --- |
| Public site | `https://devopshackathon.dev` on GitHub Pages (rebuilds when `main` changes under `apps/site`, `packages`, `themes`, `config`) |
| Team portal, leaderboard, admin | `portal.`, `leaderboard.`, `admin.devopshackathon.dev`, all on one Oracle VM |
| VM | `hackathon-web`, Oracle Cloud, India South (Hyderabad, `ap-hyderabad-1`), VM.Standard.E5.Flex, 2 cores, 8 GB, 60 GB, Ubuntu 24.04, IP `144.24.140.35` |
| Code on the VM | `~/platform` (a git clone of `github.com/thedevopshackathon-cssc/platform`) |
| Private challenges on the VM | `~/challenges-private` (copied, not a git repo; only the track folders are mounted into the API) |
| Containers | `hackathon-db-1` (Postgres 16, volume `db-data`), `hackathon-api-1` (Go), `hackathon-web-1` (Caddy with the three apps, volumes for certificates) |
| Settings | `~/platform/infra/.env` (secrets, never in git) and `~/platform/config/event.yaml` (event settings, in git) |
| Backups | `~/backups` on the VM |
| SSH | `ssh -i ~/.ssh/hackathon_oci ubuntu@144.24.140.35` (key only; root login and passwords are off; fail2ban is on) |

Public DNS (Name.com): `A portal`, `leaderboard`, `admin` to the VM IP; four `A @` records to GitHub Pages; `CNAME www` to
`thedevopshackathon-cssc.github.io`; and the four email records for Brevo (see `SETUP-GUIDE.md`, section 3).

---

## 2. Everyday jobs

**Open or close registration:** admin, Teams tab, "Open registration" or "Close registration". It starts closed on a new database.

**A team cannot get its code:** in the admin Teams tab press "Confirm email for them" (check by WhatsApp first), or fix a typo with
"Edit details" (a corrected email gets a new code), or delete the team ("Delete", only while it has no points). The code is
also in the API log if mail is down: `sudo docker logs hackathon-api-1 --since 15m | grep "Your code"`.

**A team lost its password:** "Forgot password?" on the login page (code to the leader's email). Fallback: admin "Reset password"
gives a one time password to read out. Reset only after the leader asks from the registered phone or email.

**Download all teams:** admin, Teams tab, "Download everyone as CSV".

**Start and end a round:** admin, Round 1 tab (Start, Pause, Resume, End, Freeze, Unfreeze). Start, End and Freeze ask first. The
round also freezes the leaderboard `leaderboardFreezeMinutes` before the end and ends by itself when its time is up.

**Run a round again (rehearsal):** admin, Round 1 tab, "Reset round" (asks first). It puts the round back to "not started" and clears
the clock, the freeze and the waiting screen. Teams, scores and released challenges stay. An ended round cannot be started again any other way.

**Hide every challenge for a moment:** admin, Round 1 tab, "Hide all challenges (waiting screen)". Teams keep their progress.

**See what happened:** admin, Audit log (every organiser action in plain words; automatic actions show "Automatic").

**Logs:** `sudo docker logs hackathon-api-1 --since 30m`, same for `hackathon-web-1` and `hackathon-db-1`. Logs rotate (3 files of 10 MB).

**Disk and memory:** `df -h /`, `free -h`, `sudo docker stats --no-stream`.

---

## 3. Deploying a change

The server builds the images itself, tagged by the time, and keeps the previous tag for rollback.

Normal way (after pushing to GitHub):

```bash
ssh -i ~/.ssh/hackathon_oci ubuntu@144.24.140.35
cd ~/platform && git pull --ff-only
cd infra/ops && ./backup.sh && ./deploy.sh
```

`deploy.sh` builds (about 4 minutes), switches, waits until the API is healthy, and if it is not healthy goes back by itself. The
tag is written to `infra/.env` (`HK_IMAGE_TAG`), so a plain `docker compose up -d` keeps the same version.

If you have not pushed, copy the changes as a patch instead (what was done on 21 December):

```bash
# on your PC, in the platform folder
git diff origin/main HEAD > final.patch
scp -i ~/.ssh/hackathon_oci final.patch ubuntu@144.24.140.35:
# on the server
cd ~/platform && git checkout -- . && git clean -fd -q && git apply --whitespace=nowarn ~/final.patch && chmod +x infra/ops/*.sh
```

(before the next `git pull`, run `git checkout -- . && git clean -fd -q` so the pull is clean).

**Rollback:** `./infra/ops/deploy.sh --rollback` (switches to the previous tag, no build); `./infra/ops/deploy.sh --list` shows the
current and earlier tags. Rolling back does not undo database changes.

**A settings-only change** (for example a mail password) needs no build: edit `~/platform/infra/.env`, then
`cd ~/platform/infra && sudo docker compose -f docker-compose.yml --env-file .env up -d api`.

**Do not deploy during a round.** Deploys restart the API (terminals reconnect, question locks reset), and a failed one can take the
site down for a few minutes.

Before any deploy that touches the database, run the backup (`./infra/ops/backup.sh`). Migrations run by themselves when the API starts.

---

## 4. Backups and restore

- `infra/ops/backup.sh` runs from cron every 10 minutes. It writes `~/backups/hackathon-<time>.dump` (kept 2 days),
  `daily-<date>.dump` (kept 30 days) and a copy of `.env` (`env-<date>`, mode 600) because the session secret in it is needed to
  restore a working system. A dump that cannot be read back is thrown away.
- **Restore drill** (changes nothing real; do it before the event and again after any move):

```bash
cd ~/platform/infra/ops && ./restore.sh drill $(ls -1t ~/backups/hackathon-*.dump | head -1)
```

  It restores into a throwaway database and prints the number of teams and score entries.
- **Real restore** (replaces the live database; type `RESTORE` to confirm): `./restore.sh live <dump file>`. It stops the API and web
  containers, restores, starts them again.
- **Copy backups off the VM:** on your PC (Git Bash) `infra/ops/pull-backups.sh [folder]`. The VM is the only copy otherwise; an
  off-VM target is still to be set up.
- The session secret (`HK_SESSION_SECRET`) must never change: it derives every team's server values. Restore it together with the data.

### Fresh start for the real contest (clears every test team and score)

`infra/ops/fresh-start.sh` clears everything created while testing: teams and members, scores, progress, terminals, sessions,
releases, announcements and the audit log. It keeps the admin account, the challenge list and the database structure, resets both
rounds to "not started", and closes registration. Everyone, admins included, logs in again afterwards.

```bash
cd ~/platform/infra/ops
./fresh-start.sh                                          # shows what is there, changes nothing
./fresh-start.sh --confirm "wipe devopshackathon.dev"     # backs up, clears, restarts the API
```

- It refuses to run without the exact phrase, so a stray run is harmless.
- The backup is copied to `~/backups/before-fresh-start-<time>.dump`, which no cleanup deletes. If the backup fails, nothing is cleared.
- The clearing is one database transaction: it all happens or none of it does. The score ledger and audit log protections are switched
  back on inside it, and the new audit log starts with one line, `event.fresh_start`.
- **Undo:** `./restore.sh live ~/backups/before-fresh-start-<time>.dump` (section above).
- **When:** after the last rehearsal and before registration opens for the real event. Do it again only if you mean to lose everything.
- It was tested on a throwaway copy of the development data (scores, a frozen ended round and open registration were cleared; a second
  run was safe; the protections were back on). It has not been run on the live database.

---

## 5. Server care

- `infra/ops/harden.sh` was run once (updates, fail2ban, no root SSH, no passwords). Re-run it only a week or more before an event,
  then reboot when nobody is playing: `sudo reboot` (the stack, firewall rules, fail2ban and cron all start by themselves;
  tested).
- The Oracle firewall (security list) allows only ports 22, 80 and 443. To limit SSH to your own address, change rule 22 in the
  Oracle console (or in `infra/oci/create-infra.sh`, which replaces the whole list when rerun).
- Certificates are issued and renewed by Caddy. If a new IP is used, certificates are obtained again a few minutes after DNS points
  at it. Let's Encrypt has rate limits, so do not repeat that many times in a day.

---

## 6. Moving to a new Oracle account (the friend's account for the contest)

Rehearse this at least a week before Round 1. About an hour when it goes well.

1. The friend signs up (their name, their card), invites you as a user. Do not use their login. Sign up about a week before Round 1:
   the trial credit lasts 30 days. Decide who pays if the event runs past the trial (the account can be upgraded to pay as you go).
2. On your PC: `pip install --user oci-cli`, then
   `oci session authenticate --region <their home region> --profile hackathon`.
3. Run the infrastructure script (Git Bash; sessions expire after about an hour):

```bash
export OCI_BIN="$APPDATA/Python/Python313/Scripts/oci.exe"
# if a shape has no capacity: VM_SHAPE=VM.Standard.E5.Flex (or E4, Standard3, E3, A1) VM_OCPUS=2 VM_MEMORY_GB=8
bash infra/oci/create-infra.sh
```

   It prints the new public IP. The new region may need another shape; the script reuses what already exists.
4. Lower the DNS TTL beforehand. Point `A portal`, `leaderboard`, `admin` at the new IP. Wait for it to spread.
5. On the new VM: `git clone` the platform repo to `~/platform`, copy the private challenges to `~/challenges-private` (tar over ssh),
   create `infra/.env` from `infra/.env.example` (generate fresh secrets, or copy the old `env-<date>` backup if you are
   restoring data), set the real addresses and `HK_AUTO_HTTPS=ignore_loaded_certs`, `HK_COOKIE_SECURE=true`, the mail settings.
6. `cd infra/ops && ./deploy.sh`, then `./install-cron.sh`, then `./harden.sh`.
7. To bring the data across: copy a dump (`pull-backups.sh` then `scp`), keep the **old** `HK_SESSION_SECRET` in `.env`, and
   `./restore.sh live <dump>`. Or start the contest fresh there.
8. Test: registration (a real email arrives), login, a team page, the leaderboard, the admin, a reboot, a restore drill.
9. Update `config/event.yaml` only if the domain changed.

Round 2 later adds a second, bigger server on the same private network (see the brief); not built yet.

---

## 7. Money and expiry

- Server cost about US$1.8 a day (US$55 a month). The trial credit (about $300) lasts 30 days from sign-up. Check the balance and
  the expiry date in the Oracle console: Billing and Cost Management, then Credits. After the trial the paid VM can be stopped
  unless the account is upgraded.
- The command line can show spending: `oci usage-api usage-summary request-summarized-usages ...` (usage appears a few hours late).
- Domain: paid until **21 December 2027**, auto-renew off, no card saved. Renew by hand before then, or register a new name and
  change `urls` in `config/event.yaml` plus the DNS records. If it lapses anyone can register the name.

---

## 8. Event settings (`config/event.yaml`)

`datesConfirmed` (false shows "To be decided" everywhere; set true when dates are final), `placeholderCountdownTo` (the home
page countdown target until then), `teams.minSize` 2, `teams.maxSize` 3, `teams.maxTeams` 50, round settings, scoring
(`leaderboardFreezeMinutes` 30), `urls`, `links` (rules, WhatsApp group in `community`, Instagram, LinkedIn, repository). The
public site reads it at build time (push to rebuild); the API reads it at start (restart or redeploy).

---

## 9. Limits to know

- Sign in: per address a burst of 60 then one a second; per address plus email a burst of 5 then one every 6 seconds.
- Mail: at most 120 verification or reset emails an hour for the whole API; Brevo's free plan also has a daily limit (about 300; check it).
- Verification code: 6 digits, 15 minutes, 5 wrong guesses, one resend a minute and five an hour.
- Terminal: 20 line breaks per message, 16 MB and 20,000 files per simulated machine, 12 wrong answers per step in 5 minutes.
- Live streams: 1500 in all, 150 per address.
- Question lock: held while the driver's page is open for up to 10 minutes without typing; 3 minutes after the page goes;
  "Take over" after 60 quiet seconds.
- Not tested yet: 150 simultaneous teams (spike (c)); the measured memory per simulated machine.

---

## 10. If something breaks

| Symptom | Check |
| --- | --- |
| Site down | `ssh` in, `sudo docker ps`, `sudo docker logs hackathon-web-1 --since 10m`; `./infra/ops/deploy.sh --rollback` |
| Web container restarting | the Caddyfile or `HK_*_ADDR` values are wrong; read its log (a bad `auto_https` value was the first cause) |
| API unhealthy | `sudo docker logs hackathon-api-1 --since 10m`; database up? `sudo docker exec hackathon-db-1 pg_isready -U hackathon` |
| Nobody gets codes | `grep "mail not configured"` in the API log means no SMTP host; `could not send an email` means Brevo refused (wrong or deleted SMTP key); with no error here, look in Brevo under Transactional, Logs; also check the hourly budget (503 `mail_busy`) |
| Certificate problem | DNS must point at the VM; Caddy logs show the attempt; wait a few minutes after a DNS change |
| Data lost or corrupted | restore the newest dump (section 4); keep the old secret |
| Locked out of SSH | the Oracle console has an instance console connection; or recreate with the infra script |
| Can't sign in to admin | the admin account is only created when none exists. Before anyone has used the admin, delete the row (`DELETE FROM admin_users;` in the database) and restart the API with new `HK_ADMIN_*` values. After real use other tables point at the admin, so update the password hash instead of deleting |

---

## 11. Secrets inventory (values are not written anywhere in git)

| Secret | Lives in |
| --- | --- |
| Database password, session secret, admin email and first password | `~/platform/infra/.env` on the VM (mode 600); a copy on the owner's PC in `C:\Users\vimuk\hackathon-oracle-secrets.env`; daily copy in `~/backups/env-<date>` |
| Mail (Brevo SMTP login and key, from address) | the same `.env` (`HK_SMTP_*`) |
| SSH key to the VM | `~/.ssh/hackathon_oci` on the owner's PC (no passphrase) |
| Oracle login session | `~/.oci/` on the owner's PC (expires after about an hour) |
| Admin password | chosen by the owner (weak, to be changed) |

If the Brevo key is ever exposed, delete it in Brevo (SMTP & API), create a new one, put it in `.env` and run
`docker compose ... up -d api`.
