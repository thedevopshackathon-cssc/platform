-- Clears everything that was created while testing, so the real contest starts clean. Run by fresh-start.sh, which takes a backup first.
--
-- Kept:    the admin account(s), the challenge list, the event settings snapshots, and the database structure.
-- Cleared: teams and members, every score, all progress, hints and attempts, terminals and command logs, sessions (everyone logs in
--          again, admins too), releases, announcements, the audit log, and the saved leaderboard snapshot.
-- Reset:   both rounds go back to "not started", and registration is closed until an organiser opens it.
BEGIN;

-- The score ledger and the audit log refuse changes on purpose. This is the one place that is allowed to clear them, and the
-- protection is put back before the transaction ends.
ALTER TABLE score_entries DISABLE TRIGGER score_entries_no_update;
ALTER TABLE score_entries DISABLE TRIGGER score_entries_no_truncate;
ALTER TABLE audit_log DISABLE TRIGGER audit_log_no_update;

-- One statement lists every table, so it fails loudly if a new table points at one of these and was forgotten here. There is
-- deliberately no CASCADE.
TRUNCATE
    teams,
    members,
    step_progress,
    hint_uses,
    verify_attempts,
    score_entries,
    team_challenges,
    email_verifications,
    terminal_sessions,
    command_log,
    auth_sessions,
    releases,
    release_items,
    announcements,
    audit_log,
    app_settings;

UPDATE round_state
SET status = 'not_started', started_at = NULL, ended_at = NULL, frozen = false, preparing = false,
    paused_at = NULL, paused_seconds = 0, next_release_note = NULL;

INSERT INTO settings (key, value) VALUES ('registration_open', 'false')
ON CONFLICT (key) DO UPDATE SET value = 'false';

ALTER TABLE score_entries ENABLE TRIGGER score_entries_no_update;
ALTER TABLE score_entries ENABLE TRIGGER score_entries_no_truncate;
ALTER TABLE audit_log ENABLE TRIGGER audit_log_no_update;

-- The first line of the new audit log says when and why it starts here.
INSERT INTO audit_log (admin_id, action, target, detail)
VALUES (NULL, 'event.fresh_start', 'database', '{"note":"the database was cleared for the contest"}');

COMMIT;
