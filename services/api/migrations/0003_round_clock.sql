-- The round clock: how long a round has been paused, so the time left can be shown to everyone.
-- Starting, pausing and ending are still organiser actions. Nothing here is a timer that changes a round by itself.
ALTER TABLE round_state
    ADD COLUMN paused_at      timestamptz,
    ADD COLUMN paused_seconds integer NOT NULL DEFAULT 0;
