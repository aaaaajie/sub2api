-- A committed row is a permanent receipt. Keep it independent of user and
-- balance-history cleanup so a late retry can never become a new credit.
CREATE TABLE IF NOT EXISTS secai_balance_transfers (
    transfer_id VARCHAR(32) PRIMARY KEY CHECK (transfer_id ~ '^[0-9a-f]{32}$'),
    user_id BIGINT NOT NULL CHECK (user_id > 0),
    amount_usd NUMERIC(20,8) NOT NULL CHECK (amount_usd > 0 AND amount_usd < 'Infinity'::numeric),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
