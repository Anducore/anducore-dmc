CREATE TABLE installation_identity (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    public_key TEXT NOT NULL,
    private_key TEXT NOT NULL,
    fingerprint TEXT NOT NULL,
    created_at INTEGER NOT NULL
);

CREATE TABLE license_state (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    installation_id TEXT,
    account_id TEXT,
    license_id TEXT,
    plan TEXT,
    device_limit INTEGER NOT NULL DEFAULT 0,
    license_version INTEGER NOT NULL DEFAULT 0,
    token TEXT,
    installation_credential TEXT,
    issued_at INTEGER,
    expires_at INTEGER,
    last_validated_at INTEGER,
    last_renewal_at INTEGER,
    last_error TEXT,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);
