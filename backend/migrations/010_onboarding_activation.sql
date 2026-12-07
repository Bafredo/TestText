ALTER TABLE accounts
    ADD COLUMN IF NOT EXISTS onboarding_app_id UUID REFERENCES apps(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS onboarding_api_key_id UUID REFERENCES api_keys(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS onboarding_granted_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS onboarding_completed_at TIMESTAMPTZ;
