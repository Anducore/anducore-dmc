CREATE TABLE device_groups (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL COLLATE NOCASE CHECK (length(trim(name)) > 0 AND length(name) <= 80),
    description TEXT NOT NULL DEFAULT '' CHECK (length(description) <= 240),
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE UNIQUE INDEX idx_device_groups_name ON device_groups(name);
CREATE INDEX idx_device_groups_created_at ON device_groups(created_at);

CREATE TABLE device_group_memberships (
    group_id TEXT NOT NULL REFERENCES device_groups(id) ON DELETE CASCADE,
    device_id TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (group_id, device_id)
);

CREATE INDEX idx_device_group_memberships_device ON device_group_memberships(device_id);
CREATE INDEX idx_device_group_memberships_created_at ON device_group_memberships(created_at);
