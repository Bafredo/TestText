CREATE TABLE IF NOT EXISTS app_wallets (
    app_id UUID PRIMARY KEY REFERENCES apps(id) ON DELETE CASCADE,
    balance_kes INTEGER NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS wallet_transactions (
    id UUID PRIMARY KEY,
    app_id UUID NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    payment_id UUID REFERENCES payments(id) ON DELETE SET NULL,
    type TEXT NOT NULL CHECK (type IN ('refill', 'manual_adjustment')),
    amount_kes INTEGER NOT NULL,
    balance_after_kes INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO app_wallets (app_id, balance_kes, updated_at)
SELECT id, 0, NOW()
FROM apps
ON CONFLICT (app_id) DO NOTHING;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM information_schema.table_constraints
        WHERE constraint_name = 'payments_purpose_check'
          AND table_name = 'payments'
    ) THEN
        ALTER TABLE payments DROP CONSTRAINT payments_purpose_check;
    END IF;
END $$;

ALTER TABLE payments
    ADD CONSTRAINT payments_purpose_check
    CHECK (purpose IN ('api_key_purchase', 'api_key_renewal', 'wallet_topup'));

CREATE INDEX IF NOT EXISTS wallet_transactions_app_created_idx
    ON wallet_transactions(app_id, created_at DESC);
