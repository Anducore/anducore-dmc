CREATE TABLE file_access_overrides (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    scope_type TEXT NOT NULL CHECK (scope_type IN ('device_group', 'device')),
    device_group_id TEXT REFERENCES device_groups(id) ON DELETE CASCADE,
    device_id TEXT REFERENCES devices(id) ON DELETE CASCADE,
    access TEXT NOT NULL CHECK (access IN ('deny', 'read', 'write')),
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    CHECK (
        (scope_type = 'device_group' AND device_group_id IS NOT NULL AND device_id IS NULL)
        OR (scope_type = 'device' AND device_id IS NOT NULL AND device_group_id IS NULL)
    )
);

CREATE UNIQUE INDEX uq_file_access_overrides_user_group
ON file_access_overrides(user_id, device_group_id)
WHERE scope_type = 'device_group';

CREATE UNIQUE INDEX uq_file_access_overrides_user_device
ON file_access_overrides(user_id, device_id)
WHERE scope_type = 'device';

CREATE INDEX idx_file_access_overrides_user ON file_access_overrides(user_id);
CREATE INDEX idx_file_access_overrides_device ON file_access_overrides(device_id);
CREATE INDEX idx_file_access_overrides_group ON file_access_overrides(device_group_id);
