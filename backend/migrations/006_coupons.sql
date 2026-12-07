CREATE TABLE IF NOT EXISTS coupons (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    code TEXT NOT NULL UNIQUE,
    token TEXT NOT NULL UNIQUE,
    max_active_hours INTEGER NOT NULL CHECK (max_active_hours > 0),
    api_key_allowance INTEGER NOT NULL DEFAULT 0 CHECK (api_key_allowance >= 0),
    sms_allowance INTEGER NOT NULL DEFAULT 0 CHECK (sms_allowance >= 0),
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_by UUID NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deactivated_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS coupon_redemptions (
    id UUID PRIMARY KEY,
    coupon_id UUID NOT NULL REFERENCES coupons(id) ON DELETE CASCADE,
    account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    redeemed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    activated_until TIMESTAMPTZ NOT NULL,
    granted_api_keys INTEGER NOT NULL CHECK (granted_api_keys >= 0),
    used_api_keys INTEGER NOT NULL DEFAULT 0 CHECK (used_api_keys >= 0),
    granted_sms INTEGER NOT NULL CHECK (granted_sms >= 0),
    used_sms INTEGER NOT NULL DEFAULT 0 CHECK (used_sms >= 0),
    last_utilized_at TIMESTAMPTZ,
    UNIQUE (coupon_id, account_id)
);

CREATE INDEX IF NOT EXISTS coupon_redemptions_account_idx
    ON coupon_redemptions (account_id, redeemed_at DESC);

CREATE INDEX IF NOT EXISTS coupon_redemptions_coupon_idx
    ON coupon_redemptions (coupon_id, redeemed_at DESC);

CREATE TABLE IF NOT EXISTS coupon_bans (
    coupon_id UUID NOT NULL REFERENCES coupons(id) ON DELETE CASCADE,
    account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    banned_by UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (coupon_id, account_id)
);

ALTER TABLE api_keys
    ADD COLUMN IF NOT EXISTS coupon_redemption_id UUID REFERENCES coupon_redemptions(id) ON DELETE SET NULL;

ALTER TABLE messages
    ADD COLUMN IF NOT EXISTS coupon_redemption_id UUID REFERENCES coupon_redemptions(id) ON DELETE SET NULL;
