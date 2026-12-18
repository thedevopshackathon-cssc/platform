# sim: the round 1 simulator

A virtual Ubuntu-like machine built from a challenge file. It sits behind `terminal.Backend`, so the API does not know it is
not a real computer. Everything a team does goes through typed commands, so a machine can be rebuilt from its seed plus the
command log (`Replay`).

## What it models

| Area | Detail |
| --- | --- |
| Filesystem | owners, groups, permission bits, symlinks, tar.gz archives, per-mount space and inode limits |
| Accounts | users, groups, sudo rules from `/etc/sudoers` and `/etc/sudoers.d` (checked like `visudo -c`) |
| Processes | CPU use, ignored signals, zombies, open and deleted-but-open files, respawn by cron |
| systemd | start, stop, restart, reload, enable, disable, status, journal, unit files, `daemon-reload`, `Restart=always` |
| Time | a virtual clock. Each command takes 1 second, `sleep` advances it, cron fires on minute boundaries |
| cron | `/etc/cron.d` rules (mode, user column), PATH differences, logging to syslog |
| nginx | a real parser for the config (syntax errors, unknown directives), bind conflicts, full-disk failure, 403 from file permissions, reload versus restart |
| Network | ufw rules, DNS (resolv.conf, /etc/hosts, a local DNS server), SSH with key checks and StrictModes, curl, a probe from "outside" |

## Commands (85)

Files and text: `cat ls cd pwd mkdir touch rm mv cp ln chmod chown chgrp file namei du df truncate tar find sed tee dos2unix head tail
grep wc echo printf date sleep true false : which command type less more env printenv clear history exit man groups`.
Accounts and admin: `id whoami hostname uname getent useradd usermod userdel deluser gpasswd groupadd visudo sudo sh bash`.
Services, processes, network: `systemctl journalctl ps top pgrep pkill killall kill ss netstat lsof fuser curl dig ping ip ifconfig ufw
ssh sshd nginx crontab`.
Shell: pipes, `;`, `&&`, `||`, `>`, `>>`, `$(...)`, `$VAR`, quotes, `*` wildcards, `sudo -u`.

Where an option or command is not supported it prints a realistic error. It never ignores input silently.

## Known limits

- No full screen editors. `nano`, `vim` and `vi` print a message pointing at `sed -i`, `tee` and `>`. Learners edit with those.
- No here-documents (`<<EOF`) and no job control (`&`, `fg`).
- `wc` only supports `-l`; `grep` has `-q -c -i -v` and `-r` is accepted but does not recurse; `find` supports the predicates used by the labs.
- One simulated host. Network targets other than this machine do not exist.

## Tests

`go test ./internal/sim/` needs `challenges-private` checked out next to `platform`.

- `solutions_test.go` plays every challenge with the reference solution in `challenges-private/solutions/<id>.yaml`
  on seven team seeds (`SIM_SEEDS=80` for eighty). For each seed it checks that every step fails on the starting machine, that the
  solution passes every step and earns every point, and that each shortcut script leaves the listed steps failing.
- The same file runs 150 teams on the 12 challenges at once. Run with `-race` (needs a 64-bit C compiler; Docker works).
- `sim_test.go` covers the first spike's checks (replay, idempotent Verify, seeding, denied commands).

Try one by hand: `go run ./cmd/simplay -challenge web-server-wont-start -seed 3`.
