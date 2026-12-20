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

## The nano editor

`nano FILE` (or `sudo nano FILE`) switches the session to keystroke mode: the client sends raw bytes and gets back ANSI screen
updates (alternate screen, inverse title bar, 120 by 30, shortcut footer). Supported keys: typing and Enter, Backspace and Delete,
arrows, Home, End, Page Up and Down (and Ctrl+A, E, Y, V, B, F, N, P), `^O` write out (with the file name prompt), `^X` exit
(with the Save modified buffer question, Y, N, `^C`), `^K` cut line and `^U` paste, `^W` search, `^_` go to line (`line,column`),
`^C` show position. `^G`, `^R`, `^T`, `^\` and `^J` show a "not available" message. Saving keeps the file's owner and mode and
enforces permissions, so a normal user gets "Permission denied" on a system file and needs `sudo nano`. Escape sequences that
arrive in two pieces are handled. Replay works, because the keystrokes are in the command log.

## Known limits

- `nano` (also `pico`) is a full screen editor, see below. `vim` and `vi` print a message pointing at nano.
- No here-documents (`<<EOF`) and no job control (`&`, `fg`).
- The screen is fixed at 120 by 30, and long lines are cut at the right edge with `$` instead of scrolling sideways.
- The shell takes whole typed lines. A web client has to do the line editing (echo, backspace, history) itself, and switch to raw
  keystrokes while `InEditor` is true.
- `wc` only supports `-l`; `grep` has `-q -c -i -v` and `-r` is accepted but does not recurse; `find` supports the predicates used by the labs.
- One simulated host. Network targets other than this machine do not exist.

## Tests

`go test ./internal/sim/` needs `challenges-private` checked out next to `platform`.

- `solutions_test.go` plays every challenge with the reference solution in `challenges-private/solutions/<id>.yaml`
  on seven team seeds (`SIM_SEEDS=80` for eighty). For each seed it checks that every step fails on the starting machine, that the
  solution passes every step and earns every point, and that each shortcut script leaves the listed steps failing.
- The same file runs 150 teams on the 12 challenges at once. Run with `-race` (needs a 64-bit C compiler; Docker works).
- `nano_test.go` types into the editor: save, exit questions, cut and paste, search, go to line, permissions, split escape
  sequences, replay, and fixing challenge 5 with nano.
- `sim_test.go` covers the first spike's checks (replay, idempotent Verify, seeding, denied commands).

Try one by hand: `go run ./cmd/simplay -challenge web-server-wont-start -seed 3`. In a real terminal `nano` opens full screen.
