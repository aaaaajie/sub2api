ALTER TABLE groups
    ADD COLUMN subscription_concurrency INTEGER NOT NULL DEFAULT 0
        CHECK (subscription_concurrency >= 0);
