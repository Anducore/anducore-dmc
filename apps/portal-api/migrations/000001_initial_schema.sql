CREATE TABLE IF NOT EXISTS accounts (
    id TEXT PRIMARY KEY,
    email TEXT NOT NULL,
    display_name TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    totp_secret TEXT,
    totp_enabled BIGINT NOT NULL DEFAULT 0,
    is_active BIGINT NOT NULL DEFAULT 1,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_accounts_email ON accounts(email);

CREATE TABLE IF NOT EXISTS sessions (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL,
    mfa_verified BIGINT NOT NULL DEFAULT 0,
    expires_at BIGINT NOT NULL,
    created_at BIGINT NOT NULL,
    last_used_at BIGINT NOT NULL,
    ip TEXT,
    user_agent TEXT
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_sessions_token_hash ON sessions(token_hash);
CREATE INDEX IF NOT EXISTS idx_sessions_account_id ON sessions(account_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions(expires_at);

CREATE TABLE IF NOT EXISTS activation_codes (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    code_hash TEXT NOT NULL,
    label TEXT,
    expires_at BIGINT NOT NULL,
    max_uses BIGINT NOT NULL DEFAULT 1,
    use_count BIGINT NOT NULL DEFAULT 0,
    revoked_at BIGINT,
    created_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
    created_at BIGINT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_activation_codes_hash ON activation_codes(code_hash);
CREATE INDEX IF NOT EXISTS idx_activation_codes_account ON activation_codes(account_id);

CREATE TABLE IF NOT EXISTS installations (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    public_url TEXT,
    server_version TEXT,
    public_key TEXT NOT NULL,
    fingerprint TEXT NOT NULL,
    credential_hash TEXT NOT NULL,
    plan TEXT NOT NULL,
    device_limit BIGINT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    activated_at BIGINT NOT NULL,
    last_seen_at BIGINT NOT NULL,
    revoked_at BIGINT,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_installations_fingerprint ON installations(fingerprint);
CREATE UNIQUE INDEX IF NOT EXISTS idx_installations_credential_hash ON installations(credential_hash);
CREATE INDEX IF NOT EXISTS idx_installations_account ON installations(account_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_installations_one_active_free_per_account ON installations(account_id) WHERE plan='free' AND status='active';

CREATE TABLE IF NOT EXISTS licenses (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    installation_id TEXT NOT NULL REFERENCES installations(id) ON DELETE CASCADE,
    plan TEXT NOT NULL,
    device_limit BIGINT NOT NULL,
    license_version BIGINT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    issued_at BIGINT NOT NULL,
    expires_at BIGINT NOT NULL,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_licenses_installation_version ON licenses(installation_id, license_version);
CREATE INDEX IF NOT EXISTS idx_licenses_installation ON licenses(installation_id);

CREATE TABLE IF NOT EXISTS audit_events (
    id TEXT PRIMARY KEY,
    actor_account_id TEXT REFERENCES accounts(id) ON DELETE SET NULL,
    action TEXT NOT NULL,
    target_type TEXT,
    target_id TEXT,
    metadata_json TEXT NOT NULL DEFAULT '{}',
    ip TEXT,
    created_at BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_audit_events_action ON audit_events(action);
CREATE INDEX IF NOT EXISTS idx_audit_events_created_at ON audit_events(created_at);
