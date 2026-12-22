-- A grant is stable across pause, revoke and reassignment. Daily counters are
-- created on first use, never by a midnight job or by mutating cash balances.
CREATE TABLE IF NOT EXISTS credit_benefits (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL CHECK (btrim(name) <> ''),
    daily_usd NUMERIC(20,8) NOT NULL CHECK (daily_usd > 0),
    group_ids BIGINT[] NOT NULL CHECK (cardinality(group_ids) > 0),
    models TEXT[] NOT NULL DEFAULT '{}',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS credit_grants (
    user_id BIGINT NOT NULL REFERENCES users(id),
    benefit_id BIGINT NOT NULL REFERENCES credit_benefits(id),
    active BOOLEAN NOT NULL DEFAULT TRUE,
    PRIMARY KEY (user_id, benefit_id)
);
CREATE INDEX IF NOT EXISTS credit_grants_members ON credit_grants(benefit_id, user_id) WHERE active;

CREATE TABLE IF NOT EXISTS credit_usage_daily (
    user_id BIGINT NOT NULL,
    benefit_id BIGINT NOT NULL,
    usage_day DATE NOT NULL,
    used_usd NUMERIC(20,8) NOT NULL CHECK (used_usd >= 0),
    PRIMARY KEY (user_id, benefit_id, usage_day),
    FOREIGN KEY (user_id, benefit_id) REFERENCES credit_grants(user_id, benefit_id)
);

CREATE TABLE IF NOT EXISTS credit_deductions (
    api_key_id BIGINT NOT NULL,
    request_id TEXT NOT NULL,
    benefit_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    usage_day DATE NOT NULL,
    benefit_name TEXT NOT NULL,
    amount NUMERIC(20,8) NOT NULL CHECK (amount > 0),
    PRIMARY KEY (api_key_id, request_id, benefit_id),
    FOREIGN KEY (user_id, benefit_id, usage_day) REFERENCES credit_usage_daily(user_id, benefit_id, usage_day)
);
