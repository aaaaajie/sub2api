ALTER TABLE users
    ADD COLUMN affiliate_guide_step integer NOT NULL DEFAULT 0
        CHECK (affiliate_guide_step BETWEEN 0 AND 2);
