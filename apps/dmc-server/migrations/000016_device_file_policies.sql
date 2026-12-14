CREATE TABLE device_file_policies (
    device_id TEXT PRIMARY KEY REFERENCES devices(id) ON DELETE CASCADE,
    read_mode TEXT NOT NULL DEFAULT 'unrestricted' CHECK (read_mode IN ('unrestricted', 'allowlist', 'denylist')),
    read_roots_json TEXT NOT NULL DEFAULT '[]',
    write_mode TEXT NOT NULL DEFAULT 'unrestricted' CHECK (write_mode IN ('unrestricted', 'allowlist', 'denylist')),
    write_roots_json TEXT NOT NULL DEFAULT '[]',
    updated_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);
