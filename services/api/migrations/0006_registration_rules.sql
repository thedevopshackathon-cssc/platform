-- Registration rules from the pre-launch review.
-- * Consent: a team can only register after the leader confirms the privacy notice, and the moment is stored.
-- * One email, one person: a member's email can appear on only one team in the whole event.
-- * Settings: small organiser switches, starting with "registration is open" (closed until an organiser opens it).
-- * A code can be for verifying a new team's email or for resetting a forgotten password, one of each per team at a time.
ALTER TABLE teams
    ADD COLUMN consented_at timestamptz;

CREATE UNIQUE INDEX members_email_unique ON members (lower(email));

CREATE TABLE settings (
    key        text PRIMARY KEY,
    value      text        NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO settings (key, value) VALUES ('registration_open', 'false');

ALTER TABLE email_verifications
    ADD COLUMN purpose text NOT NULL DEFAULT 'verify' CHECK (purpose IN ('verify', 'reset'));
ALTER TABLE email_verifications DROP CONSTRAINT email_verifications_pkey;
ALTER TABLE email_verifications ADD PRIMARY KEY (team_id, purpose);
