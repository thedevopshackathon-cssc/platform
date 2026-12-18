# Simulator test report (19 December 2026)

Scope: the round 1 simulator (`services/api/internal/sim`) running the 12 Linux challenges, the nano editor, and the contracts
and website checks around it. The owner will test from the website once the portal exists, so this is the full pre-portal pass.

## Result

All checks pass. Nothing known is failing.

| Check | Result |
| --- | --- |
| Challenge play, 200 team seeds per challenge (2,400 full playthroughs) | pass |
| Every do step fails on the starting machine, every wrong answer rejected | pass |
| Reference solution passes every step, 25 of 25 points, all 12 | pass |
| 33 shortcut scripts (chmod 777, ufw disable, kill only, rm of an open log, and so on) leave their steps failing | pass |
| 71 alternative valid fixes (other flags, long options, other commands, nano) pass their steps | pass |
| Random input: about 17 million inputs (70 fuzz seeds) over all 12 challenges, nano keystrokes included | no crash, no hang, no oversized output |
| Replay: 72 machines rebuilt from seed plus command log are identical to the original | pass |
| 150 teams playing the 12 challenges at once | pass, no data race (Go race detector, in Docker) |
| Real terminal: challenge 5 played through `simplay` in a Linux pseudo-terminal, fixed with nano | pass |
| Builds for Windows, Linux and macOS | pass |
| Website, theme packs, contracts, schema, private challenge files (`pnpm check`) | pass |
| Tests tell good from bad: a broken solution, a wrong shortcut and an injected panic were each caught | pass |

## Bugs found by this pass, all fixed

1. `usermod -a -G group user` (flags given separately) did not add the group. A very common way to type it.
2. `gpasswd -a user group` had its arguments in the wrong order.
3. Three crashes found by random input: the root folder deleted by `rm -rf /` (now refused as on a real system), dangling
   symlinks in `du`, `find`, `tar` and `chmod -R`, and negative counts in `head -n -9` and `tail -n -9`.
4. Missing things a learner or an AI would reasonably try, now supported: `service`, `adduser`, `passwd -l`, `usermod -L`, `tr -d`,
   `export`, `<` input redirect, `chmod +X`, cron `PATH=` lines, `tar` with absolute paths, `ls -l /proc/PID/fd`,
   `systemctl mask`, `sshd` as an alias of `ssh`, `listen *:80`, long options (`--remove`, `--create-home`, ...), and POSIX
   basic regular expressions in `sed` and `grep` (`\?`, `\+`, `\|`, literal parentheses).
5. Challenge 12 only accepted a `nologin` shell to stop the intruder; a locked account is now accepted too.
6. Safety added: a panic in one input is caught and reported as an error line, an input over 16 KB is refused, and a challenge id
   that is a path is rejected.

## Not covered, and why

- **The website.** The portal, the API and the web terminal do not exist yet (Phase 3 onward). Nothing was tested through a browser.
- **A real Windows console.** nano was tested with unit tests and in a Linux pseudo-terminal. It was not run in Windows PowerShell.
- **Humans.** Difficulty, hint quality, timing and wording have not been tried by a person. The tests prove each challenge
  is solvable, fixable in more than one way, and not trivially bypassed. They do not prove it is fun or fair.
- **Fixes nobody thought of.** Alternatives and shortcuts are written by the author. A learner will find ones that are not
  listed. The dress rehearsal with volunteers (Phase 8) is the test for that.
- **Wall-clock time.** The simulator clock is virtual (one second per command, `sleep` jumps ahead). Behaviour tied to real elapsed
  time is a portal concern.
- **Scale beyond 150 sessions, and long uptime.** Memory per session is about 20 KB, but no soak test over hours was run.
- **The other tracks.** Docker, Kubernetes, CI/CD, networking-tool and incident challenges do not exist yet.

## How to repeat it

From `platform/services/api` (needs `challenges-private` checked out beside `platform`):

```
go test ./...                                  # everything, default settings
SIM_SEEDS=200 go test ./internal/sim/          # 200 seeds per challenge
SIM_FUZZ=1 SIM_FUZZ_SEED=7 go test ./internal/sim/ -run RandomInput   # heavy random input, any seed number
```

Race detector (needs a 64-bit C compiler, so it runs in Docker on Windows):

```
docker run --rm -v "D:/Projects/The_DevOps_Hack:/w" -w /w/platform/services/api golang:1.26 sh -c "CGO_ENABLED=1 go test -race ./internal/sim/"
```

From `platform`: `pnpm check`.
