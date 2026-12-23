# Setup guide: how the live system was put together

What we set up, where we got it, how we did it and why, from 21 to 23 December 2026. Written so that someone new to the
project could understand it, or build it again.

- Day-to-day operation: `docs/RUNBOOK.md`.
- The full story of 21 December (screens, review findings, decisions): `docs/DAY-LOG-2026-12-21.md`.
- No password or key is written here. See "Where the secrets live".

---

## 1. The whole picture

| Piece | What we use | Cost |
| --- | --- | --- |
| Domain `devopshackathon.dev` | Name.com, free through the GitHub Student Developer Pack | free for the first year |
| Public website | GitHub Pages | free |
| Portal, leaderboard, admin, API, database | one virtual machine on Oracle Cloud | trial credit (about US$55 a month at this size) |
| Sending email | Brevo (SMTP relay) | free plan |
| HTTPS certificates | Caddy with Let's Encrypt, automatic | free |
| Code | GitHub, `thedevopshackathon-cssc/platform` | free |

How a visitor reaches it:

```
devopshackathon.dev          -> GitHub Pages (the public website, plain files)
portal. / leaderboard. / admin.devopshackathon.dev
                             -> Oracle VM 144.24.140.35 -> Caddy -> API (Go) -> Postgres
a verification email         <- API on the VM -> Brevo -> the student's inbox
```

---

## 2. The domain

**Where it came from.** The GitHub Student Developer Pack (already approved on the owner's GitHub account) includes a free
one-year domain from partners. We claimed `devopshackathon.dev` at Name.com.

**How.**

1. Opened the pack at `education.github.com/pack` and started from the Name.com offer there. Going to Name.com directly showed a
   price (about US$15), because the free offer was not applied.
2. Chose `.dev` over `.live` and `.tech`: it fits a DevOps event, and browsers only ever open it over HTTPS.
3. Checked out at US$0 and declined paid extras. The "Get an SSL" prompt afterwards is an upsell: Caddy gets certificates for free.
4. Turned **auto-renew off** and **removed the saved card**, so nothing can be charged.

**What to remember.**

- Paid until **21 December 2027**. It will not renew by itself. Renew by hand, or let it go.
- If it lapses, anyone can register it and old links would lead to them.
- It is on a personal Name.com account. Hand it over to the next committee before leaving.

---

## 3. DNS records (all of them, at Name.com)

DNS is the list that says where each name points.

| Type | Host | Value | What it is for |
| --- | --- | --- | --- |
| A | (empty) | 185.199.108.153 | public website on GitHub Pages |
| A | (empty) | 185.199.109.153 | the same |
| A | (empty) | 185.199.110.153 | the same |
| A | (empty) | 185.199.111.153 | the same |
| CNAME | `www` | `thedevopshackathon-cssc.github.io` | `www.` goes to the website too |
| A | `portal` | 144.24.140.35 | team portal |
| A | `leaderboard` | 144.24.140.35 | leaderboard |
| A | `admin` | 144.24.140.35 | organiser console |
| TXT | (empty) | `brevo-code:4aff541b4c2c7e2df72c29bea98f08b2` | proves to Brevo that we own the domain |
| CNAME | `brevo1._domainkey` | `b1.devopshackathon-dev.dkim.brevo.com` | email signature (DKIM) |
| CNAME | `brevo2._domainkey` | `b2.devopshackathon-dev.dkim.brevo.com` | email signature (DKIM) |
| TXT | `_dmarc` | `v=DMARC1; p=none; rua=mailto:rua@dmarc.brevo.com` | email policy (DMARC) |

Name.com adds `.devopshackathon.dev` to the Host box by itself, so it is never typed. There is no MX record, so the domain
**cannot receive email**: replies to `no-reply@` go nowhere.

---

## 4. The public website (GitHub Pages)

1. The workflow `.github/workflows/deploy-site.yml` builds `apps/site` and publishes it whenever `main` changes.
2. In the repository: Settings, Pages, custom domain `devopshackathon.dev`, Enforce HTTPS.
3. The site was first built for the address `.../platform/`. That base path was removed so it serves from the root of the domain.
4. The old `github.io/platform/` address redirects to the new one.

Its text, dates and links come from `config/event.yaml` and `themes/gotham/`. Changing them needs a push.

---

## 5. The server (Oracle Cloud)

**Why Oracle.** The first plan was Google Cloud, which asked for about US$30 at sign-up. Oracle asked for a US$1 card check and
gives about US$300 of trial credit for 30 days.

**What it is.** `hackathon-web`, region India South (Hyderabad, `ap-hyderabad-1`), shape VM.Standard.E5.Flex, 2 OCPUs (4 virtual
CPUs), 8 GB of memory, 60 GB disk, Ubuntu 24.04, public address 144.24.140.35. The free ARM servers were sold out, and the E4
shape was out of capacity, so E5 was used.

**How it was created.** With Oracle's command line tool, not by clicking:

1. `pip install --user oci-cli`
2. `oci session authenticate --region ap-hyderabad-1 --profile hackathon` (the owner signs in through the browser; it lasts
   about an hour)
3. `bash infra/oci/create-infra.sh`, which creates the network, the firewall rules (ports 22, 80, 443 only), an SSH key
   (`~/.ssh/hackathon_oci`) and the VM. `infra/oci/cloud-init.yaml` installs Docker and opens ports 80 and 443 inside the VM too,
   which Oracle's Ubuntu blocks by default.

We chose this script over Terraform or Ansible: one fewer tool, and it works from Windows.

**What runs on it.** Docker Compose (`infra/docker-compose.yml`) with three containers:

- `hackathon-db-1`: Postgres 16, data in a Docker volume.
- `hackathon-api-1`: the Go API.
- `hackathon-web-1`: Caddy, serving the portal, leaderboard and admin with HTTPS, and passing API calls on.

The private challenge files were copied to `~/challenges-private`; only the challenge folders are visible to the API, not the
solutions.

**Protection and care.** Key-only SSH, no root login, fail2ban, system updates applied (`infra/ops/harden.sh`), memory and log
limits, a reboot tested.

**Backups.** `infra/ops/backup.sh` every 10 minutes (kept 2 days), one a day kept 30 days, with a copy of the settings file. A
restore drill was done. The copies are still only on the VM.

---

## 6. Email

### What it is called

**Email authentication** on a **custom sending domain**, sent through a **transactional email service** (also called an SMTP
relay). We do not run a mail server of our own: Brevo's servers do the sending.

The three standards:

| Name | In plain words |
| --- | --- |
| SPF | which servers may send for a domain. With Brevo's free shared addresses Brevo handles this on its own return address, so we added no SPF record |
| DKIM | a signature on every email that proves it really came from us and was not changed (the two `brevo*._domainkey` records) |
| DMARC | what a receiving inbox should do if the checks fail. Ours is `p=none`: watch and report only |

### How we got there

1. **21 December:** teams were approved by an organiser. Replaced with a 6-digit code emailed at sign-up, so addresses are real.
2. **First sender:** the committee Gmail with a Google "app password". It worked, but codes landed in spam: a new free address
   sending automatic mail is not trusted, and nothing tied it to the event's domain.
3. **23 December:** moved to Brevo, sending as `The DevOps Hackathon <no-reply@devopshackathon.dev>`.

### How Brevo was set up (to repeat it)

1. Signed up at `brevo.com` with the committee Gmail, free plan, and verified a phone number.
2. Senders, domains, IPs, then Domains: added `devopshackathon.dev`. Left "branded subdomain" empty (it only changes tracked
   links). Chose to add the records by hand.
3. Added the four records from section 3 at Name.com and checked them from outside (all matched).
4. Authenticate domain, then added the sender `no-reply@devopshackathon.dev`.
5. SMTP & API, SMTP tab: generated an SMTP key and noted the login.
6. On the server, in `~/platform/infra/.env`: `HK_SMTP_HOST=smtp-relay.brevo.com`, `HK_SMTP_PORT=587`, `HK_SMTP_USER`,
   `HK_SMTP_PASSWORD` (the key), `HK_SMTP_FROM=The DevOps Hackathon <no-reply@devopshackathon.dev>`; then restarted the API (done
   here by the deploy). The previous settings were saved as `~/backups/env-before-brevo`.

The code needed no change to switch provider: it speaks ordinary SMTP (`services/api/internal/mail/mail.go`).

### The emails themselves

Two, both in `services/api/internal/play/verify.go`: the sign-up code and the password reset code. Rewritten on 23 December in
plain language. The subject no longer starts with a number:

- `Your code for The DevOps Hackathon: 123456`
- `Reset your password for The DevOps Hackathon: 123456`

Rules: the code lasts 15 minutes, 5 wrong tries lock it, one resend a minute and five an hour, and at most 120 emails an hour
for the whole system. Brevo's free plan also has a daily limit (about 300 when we signed up; check the current figure).

### Still to confirm

- A test password reset email was sent through Brevo on 23 December with no error on our side. **Whether it reached the inbox or
  spam has not been confirmed yet.** Brevo shows this under Transactional, then Logs.
- Test a university address before registration opens.
- Delete the old Gmail app password (no longer used).

---

## 7. Deployments

**Deploy** means putting a new version on the server. **Push** means sending the code to GitHub. They are separate: the website
updates on push; the portal, leaderboard, admin and API update on deploy.

**How.** `infra/ops/deploy.sh` builds the images on the server (about 4 minutes), tags them with the time, switches over, waits
until the API is healthy, and goes back by itself if it is not. `deploy.sh --rollback` returns to the previous version. A backup
is taken before each deploy. Commands are in the runbook, section 3.

**The owner's rule:** work and test locally, deploy only when told, everything at once. Never during a round.

**History** (tags are UTC time; Sri Lanka is 5 hours 30 minutes ahead):

| Version | What went live |
| --- | --- |
| first builds, untagged (21 Dec) | first launch over HTTPS, then the real domain, email verification |
| `20261221-110355` | review fixes: registration rules, overload limits, round timers, backups. The first run of the new deploy script took the site down for a few minutes (the tag was lost under `sudo`); fixed |
| `20261221-110525` | deploy and rollback tested |
| `20261221-111528` | teams of 2 to 3, no CAPTCHA |
| `20261221-112603` | friendlier "registration closed" screen |
| `20261221-122249` | simpler code page, plain wording, years 1 to 4, privacy notice removed |
| `20261221-124848` | new profile page, WhatsApp join, challenge list message removed |
| `20261221-152208` | one person drives a question at a time, spam reminder, menu fixes |
| `20261222-052848` | "The round has ended." screen, Reset round button, fresh-start script, header fix |
| `20261223-044142` | Brevo mail settings and the new email wording (current) |

The last version was applied to the server as a patch, so GitHub was behind the server at that moment. Before the next
`git pull` on the server run `git checkout -- . && git clean -fd -q`.

---

## 8. Where the secrets live

| Secret | Where |
| --- | --- |
| Database password, session secret, admin first login, Brevo login and key | `~/platform/infra/.env` on the server |
| Copy of the first server settings | the owner's PC, outside the repository (its mail settings are now out of date) |
| SSH key to the server | `~/.ssh/hackathon_oci` on the owner's PC |
| Accounts: GitHub, Name.com, Oracle, Brevo, committee Gmail | the owner |

---

## 9. Still to do before the real event

- Change the admin password (the current one is weak and the admin page is public).
- Confirm email delivery (section 6).
- Require registration to be closed before a round can start (decided, not built).
- Run `infra/ops/fresh-start.sh` after the last rehearsal to clear test data.
- Close registration until the announced date.
- A real contact email on the site, and a way for the domain to receive mail if replies are wanted.
- Copies of backups off the server, an uptime alert, a test with 150 teams at once.
- Rebuild on the friend's Oracle account about a week before (runbook, section 6). The trial credit lasts 30 days.
- Round 2's runner server and challenges are not built.

---

## 10. Building it all again from nothing

1. Domain: claim or renew it (section 2).
2. Oracle account, then `create-infra.sh` (section 5).
3. DNS: the eight website and app records (section 3), with the new server address.
4. On the server: clone the repository, copy the private challenges, write `infra/.env`, `deploy.sh`, `install-cron.sh`,
   `harden.sh` (runbook, section 6).
5. GitHub Pages custom domain (section 4).
6. Brevo: domain records, sender, key (section 6).
7. Test: register with a real email, log in, leaderboard, admin, reboot, restore drill.
