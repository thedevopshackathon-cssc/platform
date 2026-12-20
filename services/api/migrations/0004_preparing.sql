-- The "next case is being prepared" switch: while it is on, the portal shows only the waiting scene and no challenges, even the
-- ones that were released. An organiser turns it on and off by hand. Unlike a release it can be undone.
ALTER TABLE round_state
    ADD COLUMN preparing boolean NOT NULL DEFAULT false;
