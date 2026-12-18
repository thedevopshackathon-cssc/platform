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
