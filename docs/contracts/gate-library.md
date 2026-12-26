# Gate library

A gate decides whether a **do step** passed. Gates are written in the challenge file as `all`, `any`, `not`
and one leaf check. A leaf is a single key, the check name, with its argument. The simulator and the round 2
runner check script both implement every check here, so a challenge written once works in both rounds.

Rules for every check:

- It looks at **results or evidence** on the machine, never at what the team typed.
- It must be safe to run many times (Verify is idempotent).
- Process checks use anchored patterns or a pidfile, never a bare substring (a past bug matched its own wrapper).
- Lazy fixes are rejected by adding a `not` clause (for example `not: { path_mode: { path, mode: "777" } }`)
  or `process_alive` for something the team must not kill.

| Check | Argument | Passes when |
| --- | --- | --- |
| `service_active` | service name | the service state is active |
| `service_enabled` | service name | the service is enabled at boot |
| `stays_active_for` | `{ service, seconds }` | the service has been active for that long (an injected fault cannot be skipped) |
| `port_owner` | `{ port, process }` | that process owns the port |
| `port_listening` | port | something listens on the port |
| `file_contains` | `{ path, pattern }` | the file matches the anchored pattern |
| `file_exists` / `file_absent` | path | the file is present or gone |
| `path_owner` | `{ path, owner, group? }` | owner (and group) match |
| `path_mode` | `{ path, mode }` | permission bits equal the mode |
| `process_alive` / `process_absent` | process name | the process is running or not |
| `process_user` | `{ process, user }` | the process runs as that user |
| `container_running` / `container_healthy` | container name | state is running or healthy |
| `image_tag` | `{ container, tag }` | the container uses that image tag |
| `pod_ready` / `deployment_available` | `{ namespace, name }` | Kubernetes object is ready |
| `pipeline_green` | pipeline name | the last simulated run succeeded |
| `http_status` | `{ url, status, host? }` | the request returns that status |
| `dns_answer` | `{ name, type, value }` | the resolver answers with that value (`/etc/hosts` does not count) |
| `cert_valid_for` | `{ host, days }` | the certificate covers the host for at least that many days |
| `config_valid` | `{ tool, path }` | the tool's own config test passes (`nginx -t`) |

### Checks added for the Linux pack (18 December 2026)

| Check | Argument | Passes when |
| --- | --- | --- |
| `user_exists` | `{ name, shell?, home? }` or name | the account exists, with that shell and a home folder if given |
| `user_absent` | name | the account is gone |
| `user_in_group` | `{ user, group }` | the user is a member of the group |
| `user_has_sudo` | name | the user can run any command through sudo |
| `user_sudo_limited` | `{ user, command }` | the user may run only that command through sudo |
| `user_sudo_none` | name | no sudo rule at all applies to the user, directly or through a group |
| `user_locked` | name | the password is locked (usermod -L or passwd -l) |
| `sudoers_valid` | true | `visudo -c` passes |
| `path_executable` | path | the file has the execute bit |
| `path_absent` | path | nothing exists at the path |
| `line_endings` | `{ path, style: lf }` | the file has no CR characters |
| `command_on_path` | command | `command -v` finds it for a normal user |
| `command_output` | `{ run, contains }` | the command's output contains the text |
| `no_world_writable` | path | nothing below the path is writable by others (rejects chmod 777) |
| `file_unchanged` | path | the file's stored hash still matches |
| `file_contains` | `{ path, pattern }` or `{ path, contains_all }` | regex matches, or every token appears. Tokens `$hostname`, `$ip`, `$bash_user_count` expand from the live machine |
| `archive_contains` | `{ path, member }` | the tar.gz lists that member |
| `disk_free` | `{ path, min_mb }` | at least that many megabytes are free on that filesystem |
| `inodes_free` | `{ path, min }` | at least that many inodes are free |
| `can_create_file` | `{ as_user, path }` | that user can create a file in the folder |
| `cron_ran_within` | `{ log, marker, minutes }` | a cron-run line with the marker was written recently (a hand run does not count) |
| `firewall_active` | true | ufw reports active |
| `firewall_allows` | `{ port, proto }` | an allow rule exists for it |
| `ssh_login_works` | `{ user, key }` | a key login to localhost succeeds |
| `name_resolves` | `{ name, ip }` | `getent hosts` returns that address |
| `listens_on` | `{ port, process }` | that process listens on the port |
| `reachable_from_outside` | `{ port, contains? }` | a probe from outside the machine gets an answer (loopback does not count) |
| `no_zombies` | true | no process is in state Z |
| `config_valid` | `{ tool, file? }` | the tool's config test passes (nginx -t, sshd -t) |

Token `$pid(name)` in a literal answer expands to the live process id.

### Answer templates

An answer step reads the live machine when it is verified. Add `freeze: true` to read the starting machine instead, for facts the learner
changes later (for example how full a disk was before cleaning it).

When an answer step has `options` and the template reads a yes or no fact (`service_state`, `service_enabled`,
`firewall_state`), the simulator returns yes or no so the options match. Otherwise it returns the real value, for
example `failed`. Typed answers are compared with the step's `accept` rule.

| Template | Returns |
| --- | --- |
| `hostname`, `os_version`, `nameserver` | those facts as the machine reports them |
| `count_users_with_shell(shell)` | number of accounts using that shell |
| `group_members(group)`, `user_groups(user)`, `user_exists(name)` | membership facts |
| `service_state(svc)`, `service_enabled(svc)`, `service_port(svc)` | systemd facts |
| `port_owner(port)`, `port_owner_unit(port)`, `listen_address(port)` | who listens on a port, which unit started it, on which address |
| `process_user(name)`, `process_state(name)`, `top_cpu_process()`, `holder_process(path)` | process facts |
| `signal_ignored(name)`, `respawner(name)` | the signal a process ignores, what restarts it (cron or systemd) |
| `path_owner`, `path_group`, `path_mode` | file facts |
| `http_status(url)` | status code of a request from this machine |
| `log_last_error(svc)`, `log_cause(svc)`, `log_file_in_error(svc)`, `config_error_file(tool)` | the newest error line, its stated reason, the file it names, the file a config test blames |
| `archive_count(dir)`, `archive_newest(dir)`, `archive_member(path)` | backup facts; newest is by the date in the name |
| `fs_use_percent(path)`, `inode_use_percent(path)`, `biggest_dir(path)`, `file_count(path)` | disk facts |
| `dig_answer(server, name)` | the first address a DNS server returns, or none |
| `firewall_state()`, `firewall_ports()` | ufw active, number of allowed ports |
| `ssh_error(target)`, `auth_log_reason(unit)`, `sudo_actor(command)` | login error text, the SSH log reason, the user who ran a sudo command |
| `line_endings_state(path)`, `cron_missing_field(path)`, `cron_failure_reason(job)`, `run_error(path)` | script and cron facts |
| `sudoers_commands(user)`, `seed(name)` | allowed sudo commands, a seeded value |

Adding a check means: add its name to `gateLeaf.propertyNames` in `content/challenges/challenge.schema.json`,
document it here, implement it in the simulator and the runner script, and give it a test.

## Answer templates

An answer step's `answer_from` names a template and its arguments, for example `port_owner(api_port)`. The
simulator computes the answer from machine state, so authors never type it. Templates share names with the
checks above where they read the same fact (`service_state`, `service_port`, `port_owner`, `process_user`,
`path_owner`, `log_last_error`, `log_path_in_error`). Incident triage uses a literal `answer`.

### Checks added for the Docker, Kubernetes, CI/CD, networking and incident tracks (20 December 2026)

Docker (a name argument is the container name, or a map with `name`):

| Check | Argument | Passes when |
| --- | --- | --- |
| `container_running` / `container_exists` / `container_absent` | name | the container is running, exists in any state, or is gone |
| `container_stays_running` | `{ name, seconds }` | it has been running for that many seconds |
| `container_healthy` | name | running, and healthy when it has a health check |
| `container_state_is` | `{ name, state }` | the state is created, running, exited or restarting |
| `container_env` | `{ name, var, value? }` | the variable is set (to the value) |
| `container_port_published` / `container_has_port` | `{ name, host, container? }` | the port mapping is active (running) or configured (any state) |
| `container_image_tag` | `{ name, tag }` | the container's image has that tag |
| `container_on_current_image` | name | it was started from the image that now has its tag (not an old build) |
| `container_restart_policy` | `{ name, policy }` | the restart policy matches |
| `container_mount` | `{ name, target, volume?, source? }` | a mount exists |
| `container_can_write` | `{ name, path }` | the container's user may write there |
| `container_host_folder_writable` | `{ path, uid }` | that user id may write to the folder on the server |
| `container_user_not_root` | name | it does not run as root |
| `container_logs_contain` | `{ name, pattern }` | its log matches |
| `image_exists`, `image_has_file`, `image_lacks_file`, `image_size_below`, `image_cmd_contains` | ref and details | facts about a local image |
| `image_builds_past_line` | `{ context, copy }` or `{ context, line }` | a dry build gets past the COPY line that names `copy`, or past that line number |
| `volume_exists`, `volume_has_data` | name, `{ name, file? }` | a named volume exists and holds data |

Kubernetes (`ns` and `name` in every argument):

`k8s_deployment_available` (every pod of the current revision ready, none old), `k8s_deployment_image_tag`, `k8s_deployment_env`,
`k8s_deployment_label`, `k8s_memory_request_between`, `k8s_memory_limit_between`, `k8s_no_pod_status`, `k8s_no_oom`, `k8s_pods_ready`,
`k8s_service_selector`, `k8s_service_target_port`, `k8s_endpoints_ready`, `k8s_configmap_value`, `k8s_probe_path`, `k8s_pod_exists`,
`k8s_rollout_complete`, `k8s_object_unchanged` (`kind` deployment, service or configmap: still as at the start).

CI/CD (`branch` names a branch of origin):

`git_remote_has_file`, `git_remote_lacks_file`, `git_branch_pushed`, `ci_remote_file_matches`, `ci_remote_file_valid_yaml`,
`ci_workflow_triggers` (`{ branch, file, event, on_branch }`), `ci_latest_run`, `ci_latest_run_valid`, `ci_run_for_pushed_commit`,
`ci_job_conclusion`, `ci_remote_lock_in_sync`, `repo_file_unchanged`, `repo_secret_exists`.

### New answer templates

`docker_running_count`, `docker_container_count`, `container_exit_code`, `container_state`, `container_image`, `container_published_port`,
`container_log_match` (`NAME|REGEX`, first group), `container_env` (`NAME|VAR`), `container_status_word`, `image_exposed_port`, `port_container`,
`k8s_pod_count`, `k8s_pod_status`, `k8s_pod_ready`, `k8s_new_pods`, `k8s_new_pod_status`, `k8s_event_match`, `k8s_log_match`,
`k8s_revision_count`, `k8s_current_revision`, `k8s_last_reason`, `k8s_memory_limit`, `k8s_selector_value`, `k8s_label_value`,
`k8s_target_port`, `k8s_listen_port`, `k8s_endpoints_text`, `k8s_configmap_key_with` (arguments `NAMESPACE|NAME|EXTRA`),
`ci_run_count`, `ci_workflow_error_line`, `ci_latest_conclusion`, `ci_job_conclusion`, `ci_failed_job`, `ci_failed_step`, `ci_log_match`,
`ci_secret_names`, `file_match` (`PATH|REGEX`, last matching line), `hosts_ip`, `cert_days_expired`, `cert_expiry_date`, `biggest_file`.
