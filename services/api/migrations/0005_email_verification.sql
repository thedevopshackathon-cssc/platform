-- Email verification. A new team stays "pending" until its leader enters the 6 digit code that was emailed to them; the
-- right code sets the team to "approved" by itself, so organisers no longer approve teams by hand. Only a keyed hash of
-- the code is stored.
ALTER TABLE teams
    ADD COLUMN email_verified_at timestamptz;

CREATE TABLE email_verifications (
    team_id      uuid PRIMARY KEY REFERENCES teams (id) ON DELETE CASCADE,
    code_hash    bytea       NOT NULL,
    expires_at   timestamptz NOT NULL,
    attempts     integer     NOT NULL DEFAULT 0,   -- wrong guesses on this code; the code is dead after 5
    sent_at      timestamptz NOT NULL DEFAULT now(),
    send_count   integer     NOT NULL DEFAULT 1,   -- emails sent in the current hour, to cap resends
    window_start timestamptz NOT NULL DEFAULT now()
);
