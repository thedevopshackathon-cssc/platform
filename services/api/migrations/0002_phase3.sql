-- Phase 3: what the walking skeleton needs beyond the first contract.

BEGIN;

-- One row per team and challenge once the team has opened it; lets the challenge list be answered quickly.
CREATE TABLE team_challenges (
    team_id      uuid NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    challenge_id text NOT NULL,
    opened_at    timestamptz NOT NULL DEFAULT now(),
    completed_at timestamptz,
    PRIMARY KEY (team_id, challenge_id)
);

-- Event wide settings an admin can change while the event runs (leaderboard freeze time and so on).
CREATE TABLE app_settings (
    key        text PRIMARY KEY,
    value      jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

COMMIT;
