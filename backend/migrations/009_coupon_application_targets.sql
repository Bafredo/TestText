ALTER TABLE coupon_redemptions
    ADD COLUMN IF NOT EXISTS application_method TEXT NOT NULL DEFAULT 'redeem'
        CHECK (application_method IN ('redeem', 'admin_apply'));

ALTER TABLE coupon_redemptions
    ADD COLUMN IF NOT EXISTS applied_by UUID REFERENCES accounts(id) ON DELETE SET NULL;

ALTER TABLE coupon_redemptions
    ADD COLUMN IF NOT EXISTS application_note TEXT;
