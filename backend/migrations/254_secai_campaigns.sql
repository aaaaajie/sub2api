CREATE TABLE IF NOT EXISTS secai_campaigns (
    id BIGSERIAL PRIMARY KEY,
    type VARCHAR(64) NOT NULL,
    name VARCHAR(100) NOT NULL,
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    published_at TIMESTAMPTZ,
    stopped_at TIMESTAMPTZ,
    CHECK (ends_at > starts_at),
    CHECK (stopped_at IS NULL OR (published_at IS NOT NULL AND stopped_at < ends_at))
);

CREATE INDEX IF NOT EXISTS secai_campaigns_published_window_idx
    ON secai_campaigns (type, starts_at, ends_at) WHERE published_at IS NOT NULL;

CREATE TABLE IF NOT EXISTS secai_campaign_claims (
    id BIGSERIAL PRIMARY KEY,
    campaign_id BIGINT NOT NULL REFERENCES secai_campaigns(id),
    subject_user_id BIGINT NOT NULL,
    order_id BIGINT NOT NULL,
    credited_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    recovery_queued_at TIMESTAMPTZ,
    recovered_at TIMESTAMPTZ,
    UNIQUE (campaign_id, subject_user_id),
    UNIQUE (campaign_id, order_id),
    CHECK (recovered_at IS NULL OR recovery_queued_at IS NOT NULL)
);

CREATE INDEX IF NOT EXISTS secai_campaign_claims_order_idx ON secai_campaign_claims (order_id);
CREATE INDEX IF NOT EXISTS secai_campaign_claims_pending_recovery_idx
    ON secai_campaign_claims (recovery_queued_at, id)
    WHERE recovery_queued_at IS NOT NULL AND recovered_at IS NULL;

CREATE TABLE IF NOT EXISTS secai_campaign_reward_entries (
    id BIGSERIAL PRIMARY KEY,
    claim_id BIGINT NOT NULL REFERENCES secai_campaign_claims(id),
    user_id BIGINT NOT NULL,
    role VARCHAR(32) NOT NULL,
    amount_usd NUMERIC(20,8) NOT NULL CHECK (amount_usd > 0),
    recovered_usd NUMERIC(20,8) NOT NULL DEFAULT 0 CHECK (recovered_usd >= 0 AND recovered_usd <= amount_usd),
    UNIQUE (claim_id, user_id)
);

CREATE INDEX IF NOT EXISTS secai_campaign_reward_entries_user_idx ON secai_campaign_reward_entries (user_id, id DESC);
