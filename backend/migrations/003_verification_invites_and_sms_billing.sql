ALTER TABLE accounts
    ADD COLUMN IF NOT EXISTS email_verified BOOLEAN NOT NULL DEFAULT TRUE;

CREATE TABLE IF NOT EXISTS pending_registrations (
    id UUID PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    full_name TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    otp_hash TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE app_invitations
    ADD COLUMN IF NOT EXISTS accepted_by_account_id UUID REFERENCES accounts(id) ON DELETE SET NULL;

ALTER TABLE messages
    ADD COLUMN IF NOT EXISTS cost_kes NUMERIC(12,2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS refunded_at TIMESTAMPTZ;

ALTER TABLE app_wallets
    ALTER COLUMN balance_kes TYPE NUMERIC(12,2) USING balance_kes::numeric;

ALTER TABLE wallet_transactions
    ALTER COLUMN amount_kes TYPE NUMERIC(12,2) USING amount_kes::numeric,
    ALTER COLUMN balance_after_kes TYPE NUMERIC(12,2) USING balance_after_kes::numeric;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM information_schema.table_constraints
        WHERE constraint_name = 'wallet_transactions_type_check'
          AND table_name = 'wallet_transactions'
    ) THEN
        ALTER TABLE wallet_transactions DROP CONSTRAINT wallet_transactions_type_check;
    END IF;
END $$;

ALTER TABLE wallet_transactions
    ADD CONSTRAINT wallet_transactions_type_check
    CHECK (type IN ('refill', 'manual_adjustment', 'api_key_purchase', 'api_key_renewal', 'sms_charge', 'sms_refund'));
