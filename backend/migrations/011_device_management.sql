ALTER TABLE devices
    ADD COLUMN IF NOT EXISTS configured_phone_number TEXT,
    ADD COLUMN IF NOT EXISTS carrier TEXT;

ALTER TABLE apps
    ADD COLUMN IF NOT EXISTS pinned_device_id TEXT REFERENCES devices(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS apps_pinned_device_idx ON apps(pinned_device_id);
