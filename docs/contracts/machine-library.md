# Machine description

The `machine` block of a challenge file describes the starting state in plain data. The simulator builds its virtual
filesystem and process table from it; the round 2 runner turns the same data into a container setup script. Authors do
not write shell scripts for the simulator.

| Section | Meaning |
| --- | --- |
| `hostname` | machine name, often seeded |
| `users` | accounts (name, shell, groups, home). `repeat` makes copies, with `{{i}}` in the name replaced by 1, 2, 3 |
| `groups` | extra groups |
| `files` | files and folders by absolute path (content, owner, group, mode, `dir`, `size_mb`) |
| `services` | systemd style units (state, enabled, exec, listens, user, restart, description) |
| `processes` | background processes (cpu_percent, ignores signals, zombie_children, holds_open, holds_deleted, respawned_by, unit) |
| `mounts` | small separate filesystems with a size and optionally an inode limit |
| `fill` | fill a folder with filler space or empty files |
| `archives` | tar.gz backups with members and an age |
| `firewall` | ufw state and allowed ports |
| `resolver` | `/etc/resolv.conf` nameservers and a local DNS server with records |
| `ssh_keypair` | a key pair for a user, public key placed in authorized_keys |

Every string may use `{{seed_var}}` and `{{vocab.key}}` placeholders. Seeded values come from the team seed, so replay
produces the same machine. Paths that start with a placeholder are allowed as keys.

## Sections added on 20 December 2026

All of them are optional parts of `machine:` and need no change to the Linux challenges.

- **`docker:`** `images` (ref, size, user, workdir, env, cmd, expose, `files` with the program lines), `containers` (name, image, ports,
  mounts, restart, env, `running: false` with `exit_code` and `logs`, `state: created`, `project` and `service` for compose), `volumes`,
  `networks`, `compose_dir`. A program file begins with `# sim: key=value; key=value`. Keys: `needs_env`, `needs_msg`, `listens`, `banner`,
  `writes` (a folder it writes to: permission and `needs_free_mb` decide whether it starts), `connects` (HOSTVAR:PORT:USERVAR:PASSVAR),
  `ready_after`, `auth`, `mem_mb`, `log`.
- **`kubernetes:`** `images`, `namespaces`, `node_memory_mb`, and `steps` that replay what happened, oldest first (`apply` a manifest,
  `set_image`, `set_config`, each `minutes_ago`). Pods get their state from the template and their age. Program keys add `health_path`,
  `oom_after` and `banner_env`.
- **`repo:`** a git repository (`root`, `org`, `name`, `message`, `secrets`, `push_minutes_ago`, `push_runs`). The files of the folder
  become the first commit, already on origin main. Workflows in `.github/workflows` run when something is pushed.
- **`world:`** other machines (`ip`, ports with `state` open, closed or filtered, `banner`, `routes`, `tls` with `names` and `days_left`,
  negative when expired). Names reach them through `/etc/hosts` or the name server of `resolver:`.
- **`services` and `processes` entries** may carry `routes` (path to status, body, `delay_seconds`) and `banner`, which makes them a small
  web application that nginx can proxy to.
- Challenge files are found in any track folder next to the one named by `HK_CHALLENGES_DIR` (linux, docker, kubernetes, cicd,
  networking, incident).
