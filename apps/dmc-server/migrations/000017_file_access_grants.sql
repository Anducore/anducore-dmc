CREATE TABLE file_access_grants (
    id TEXT PRIMARY KEY,
    device_id TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    role TEXT NOT NULL CHECK (role IN ('operator', 'viewer')),
    access TEXT NOT NULL CHECK (access IN ('read', 'write')),
    roots_json TEXT NOT NULL DEFAULT '[]',
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE INDEX idx_file_access_grants_device ON file_access_grants(device_id);
CREATE INDEX idx_file_access_grants_role_device ON file_access_grants(role, device_id);
