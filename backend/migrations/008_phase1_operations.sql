ALTER TABLE messages
    ADD COLUMN IF NOT EXISTS correlation_id TEXT;

CREATE INDEX IF NOT EXISTS messages_app_correlation_idx
    ON messages (app_id, correlation_id)
    WHERE correlation_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS message_events (
    id UUID PRIMARY KEY,
    message_id UUID NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    app_id UUID REFERENCES apps(id) ON DELETE CASCADE,
    event TEXT NOT NULL,
    status TEXT NOT NULL,
    detail JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS message_events_message_created_idx
    ON message_events (message_id, created_at ASC);

CREATE INDEX IF NOT EXISTS message_events_app_created_idx
    ON message_events (app_id, created_at DESC);

CREATE TABLE IF NOT EXISTS support_issues (
    id UUID PRIMARY KEY,
    account_id UUID REFERENCES accounts(id) ON DELETE SET NULL,
    app_id UUID REFERENCES apps(id) ON DELETE SET NULL,
    message_id UUID REFERENCES messages(id) ON DELETE SET NULL,
    category TEXT NOT NULL CHECK (
        category IN (
            'delivery_failure',
            'latency',
            'invalid_number',
            'route_issue',
            'billing',
            'compliance',
            'wallet',
            'api_integration',
            'device',
            'onboarding',
            'other'
        )
    ),
    priority TEXT NOT NULL CHECK (priority IN ('low', 'medium', 'high', 'urgent')),
    status TEXT NOT NULL CHECK (
        status IN ('open', 'investigating', 'waiting_client', 'resolved', 'closed')
    ),
    assigned_team TEXT NOT NULL CHECK (
        assigned_team IN ('support', 'operations', 'finance', 'compliance', 'product')
    ),
    summary TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    root_cause TEXT,
    resolution_notes TEXT,
    created_by UUID NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
    updated_by UUID REFERENCES accounts(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    resolved_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS support_issues_status_created_idx
    ON support_issues (status, priority, created_at DESC);

CREATE INDEX IF NOT EXISTS support_issues_account_created_idx
    ON support_issues (account_id, created_at DESC);

CREATE INDEX IF NOT EXISTS support_issues_app_created_idx
    ON support_issues (app_id, created_at DESC);

CREATE INDEX IF NOT EXISTS support_issues_message_idx
    ON support_issues (message_id);
