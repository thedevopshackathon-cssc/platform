-- Data model, Phase 2 contract (docs/BRIEF.md section 15).
-- PostgreSQL 15 or newer. Applied by the api at start-up, in file order.
-- Times are timestamptz and come from the SERVER clock (now()); clients never supply them.

BEGIN;

-- ---------------------------------------------------------------------------
-- Accounts
-- ---------------------------------------------------------------------------

CREATE TABLE teams (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name               text        NOT NULL CHECK (length(name) BETWEEN 2 AND 60),
    leader_email       text        NOT NULL,
    password_hash      text        NOT NULL,                       -- argon2id
    status             text        NOT NULL DEFAULT 'pending'
                       CHECK (status IN ('pending', 'approved', 'rejected', 'disqualified')),
    round2_eligible    boolean     NOT NULL DEFAULT false,
    assigned_runner_id text,                                       -- round 2 failover: change this to move a team
    must_change_password boolean   NOT NULL DEFAULT false,         -- set after an organiser reset
    created_at         timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX teams_name_unique ON teams (lower(name));
CREATE UNIQUE INDEX teams_leader_email_unique ON teams (lower(leader_email));

CREATE TABLE members (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    team_id    uuid NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    name       text NOT NULL,
    email      text NOT NULL,
    university text NOT NULL,
    year       smallint NOT NULL CHECK (year BETWEEN 1 AND 8),
    phone      text,                                                -- optional
    is_leader  boolean NOT NULL DEFAULT false
);
CREATE INDEX members_team_idx ON members (team_id);
-- At most one leader per team.
CREATE UNIQUE INDEX members_one_leader ON members (team_id) WHERE is_leader;
-- The "up to 4 members" rule comes from config/event.yaml, so it is enforced in code, not here.

CREATE TABLE admin_users (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email         text NOT NULL,
    password_hash text NOT NULL,
    role          text NOT NULL DEFAULT 'organiser' CHECK (role IN ('owner', 'organiser', 'viewer')),
    disabled      boolean NOT NULL DEFAULT false,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX admin_users_email_unique ON admin_users (lower(email));

-- Login sessions (httpOnly cookie holds the random token; only its hash is stored).
CREATE TABLE auth_sessions (
    token_hash bytea PRIMARY KEY,
    kind       text NOT NULL CHECK (kind IN ('team', 'admin')),
    team_id    uuid REFERENCES teams (id) ON DELETE CASCADE,
    admin_id   uuid REFERENCES admin_users (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    CHECK ((kind = 'team' AND team_id IS NOT NULL AND admin_id IS NULL)
        OR (kind = 'admin' AND admin_id IS NOT NULL AND team_id IS NULL))
);

-- ---------------------------------------------------------------------------
-- Challenges and releases
-- ---------------------------------------------------------------------------

-- Loaded from the YAML packs at start-up. The full file is kept as jsonb so a replay
-- can use the exact version a team started with (pack_version).
CREATE TABLE challenges (
    id           text NOT NULL,
    pack_version integer NOT NULL DEFAULT 1,
    track        text NOT NULL CHECK (track IN ('linux', 'docker', 'kubernetes', 'cicd', 'networking', 'incident')),
    difficulty   text NOT NULL CHECK (difficulty IN ('easy', 'medium', 'hard')),
    points       integer NOT NULL CHECK (points > 0),
    round        smallint NOT NULL CHECK (round IN (1, 2)),
    wave         smallint,                                          -- grouping only; never drives release
    step_count   smallint NOT NULL CHECK (step_count BETWEEN 1 AND 15),
    body         jsonb NOT NULL,                                    -- the validated challenge file
    PRIMARY KEY (id, pack_version)
);
CREATE INDEX challenges_round_track_idx ON challenges (round, track);

-- One row per release ACTION. Nothing is ever released by a timer (Amendment 2).
CREATE TABLE releases (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    round           smallint NOT NULL CHECK (round IN (1, 2)),
    idempotency_key text NOT NULL UNIQUE,                           -- same key twice = same release, no duplicate
    released_by     uuid NOT NULL REFERENCES admin_users (id),
    released_at     timestamptz NOT NULL DEFAULT now(),             -- server clock; starts the bonus window
    label           text                                            -- e.g. "Wave 3"
);

-- A challenge is open when it has a row here. One-way: a challenge can be released once.
CREATE TABLE release_items (
    release_id   uuid NOT NULL REFERENCES releases (id),
    round        smallint NOT NULL CHECK (round IN (1, 2)),
    challenge_id text NOT NULL,
    PRIMARY KEY (release_id, challenge_id),
    UNIQUE (round, challenge_id)
);

-- Round control is also an admin action, never a timer.
CREATE TABLE round_state (
    round        smallint PRIMARY KEY CHECK (round IN (1, 2)),
    status       text NOT NULL DEFAULT 'not_started'
                 CHECK (status IN ('not_started', 'running', 'paused', 'ended')),
    started_at   timestamptz,
    ended_at     timestamptz,
    frozen       boolean NOT NULL DEFAULT false,                    -- leaderboard freeze
    next_release_note text                                          -- informational "next release planned" text
);
INSERT INTO round_state (round) VALUES (1), (2);

-- ---------------------------------------------------------------------------
-- Progress, hints and the score ledger
-- ---------------------------------------------------------------------------

CREATE TABLE step_progress (
    team_id      uuid NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    challenge_id text NOT NULL,
    step_number  smallint NOT NULL CHECK (step_number >= 1),
    state        text NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'passed', 'skipped')),
    attempts     integer NOT NULL DEFAULT 0,
    updated_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (team_id, challenge_id, step_number)
);

CREATE TABLE hint_uses (
    team_id      uuid NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    challenge_id text NOT NULL,
    step_number  smallint NOT NULL,
    cost         integer NOT NULL CHECK (cost >= 0),
    used_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (team_id, challenge_id, step_number)                -- a hint is bought once
);

-- Every Verify attempt, for AI-use review (brief section 12). Never edited.
CREATE TABLE verify_attempts (
    id           bigserial PRIMARY KEY,
    team_id      uuid NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    challenge_id text NOT NULL,
    step_number  smallint NOT NULL,
    passed       boolean NOT NULL,
    answer       text,                                              -- answer steps only
    evidence     text,                                              -- organiser review only
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX verify_attempts_team_time_idx ON verify_attempts (team_id, created_at);

-- Append-only ledger. The leaderboard is derived from it. Corrections are NEW rows with a reason.
CREATE TABLE score_entries (
    id           bigserial PRIMARY KEY,
    team_id      uuid NOT NULL REFERENCES teams (id),
    challenge_id text,
    step_number  smallint,
    kind         text NOT NULL
                 CHECK (kind IN ('step_award', 'first_solver_bonus', 'hint_cost', 'skip_forfeit', 'correction')),
    points       integer NOT NULL,                                  -- negative for costs
    reason       text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),                -- server clock
    created_by   uuid REFERENCES admin_users (id),                  -- set for corrections
    CHECK (kind = 'correction' OR challenge_id IS NOT NULL),
    CHECK (kind IN ('first_solver_bonus', 'correction') OR step_number IS NOT NULL)
);
CREATE INDEX score_entries_team_idx ON score_entries (team_id, created_at, id);

-- One award per (team, challenge, step); one hint cost per step; one skip forfeit per step.
CREATE UNIQUE INDEX score_one_per_step ON score_entries (team_id, challenge_id, step_number, kind)
    WHERE kind IN ('step_award', 'hint_cost', 'skip_forfeit');
-- One first-solver bonus per challenge, awarded to whoever the scoring transaction sees first.
CREATE UNIQUE INDEX score_one_bonus_per_challenge ON score_entries (challenge_id)
    WHERE kind = 'first_solver_bonus';

-- Ledger rows are never updated or deleted.
CREATE FUNCTION forbid_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION '% is append only', TG_TABLE_NAME;
END;
$$;
CREATE TRIGGER score_entries_no_update BEFORE UPDATE OR DELETE ON score_entries
    FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER score_entries_no_truncate BEFORE TRUNCATE ON score_entries
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();

-- Ranking: total points, then the earliest time the team reached that total.
CREATE VIEW leaderboard AS
WITH running AS (
    SELECT team_id,
           created_at,
           sum(points) OVER (PARTITION BY team_id ORDER BY created_at, id) AS running_total
    FROM score_entries
), totals AS (
    SELECT team_id, sum(points)::integer AS total_points
    FROM score_entries
    GROUP BY team_id
), reached AS (
    SELECT r.team_id, min(r.created_at) AS reached_at
    FROM running r
    JOIN totals t ON t.team_id = r.team_id AND t.total_points = r.running_total
    GROUP BY r.team_id
)
SELECT rank() OVER (ORDER BY t.total_points DESC, d.reached_at ASC) AS rank,
       t.team_id,
       tm.name AS team_name,
       t.total_points,
       d.reached_at
FROM totals t
JOIN reached d ON d.team_id = t.team_id
JOIN teams tm ON tm.id = t.team_id
WHERE tm.status = 'approved';

-- ---------------------------------------------------------------------------
-- Terminal sessions and replay
-- ---------------------------------------------------------------------------

CREATE TABLE terminal_sessions (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    team_id      uuid NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    challenge_id text NOT NULL,
    pack_version integer NOT NULL,
    backend      text NOT NULL CHECK (backend IN ('simulator', 'runner')),
    runner_id    text,
    seed         bigint NOT NULL,
    state        text NOT NULL DEFAULT 'live' CHECK (state IN ('live', 'destroyed', 'failed')),
    started_at   timestamptz NOT NULL DEFAULT now()
);
-- Start is idempotent: one live session per (team, challenge).
CREATE UNIQUE INDEX terminal_one_live ON terminal_sessions (team_id, challenge_id) WHERE state = 'live';

-- Replay rebuilds a machine from seed + this log after a restart.
CREATE TABLE command_log (
    session_id uuid NOT NULL REFERENCES terminal_sessions (id) ON DELETE CASCADE,
    sequence   integer NOT NULL,
    input      bytea NOT NULL,
    at         timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (session_id, sequence)
);

-- ---------------------------------------------------------------------------
-- Announcements, audit and config snapshots
-- ---------------------------------------------------------------------------

CREATE TABLE announcements (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    body       text NOT NULL,
    created_by uuid NOT NULL REFERENCES admin_users (id),
    created_at timestamptz NOT NULL DEFAULT now()
);

-- Every admin action and every release. Append only, like the ledger.
CREATE TABLE audit_log (
    id          bigserial PRIMARY KEY,
    admin_id    uuid REFERENCES admin_users (id),
    action      text NOT NULL,                                      -- e.g. release.create, team.approve, round.pause
    target      text,
    detail      jsonb NOT NULL DEFAULT '{}'::jsonb,
    ip          inet,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_log_time_idx ON audit_log (created_at);
CREATE TRIGGER audit_log_no_update BEFORE UPDATE OR DELETE ON audit_log
    FOR EACH ROW EXECUTE FUNCTION forbid_change();

-- The event.yaml in force when the api started, so results can be explained afterwards.
CREATE TABLE event_config_snapshots (
    id         bigserial PRIMARY KEY,
    config     jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

COMMIT;
