CREATE TABLE device_notes (
    id TEXT PRIMARY KEY,
    device_id TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    content TEXT NOT NULL,
    created_by_user_id TEXT NOT NULL REFERENCES users(id),
    updated_by_user_id TEXT REFERENCES users(id),
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE INDEX idx_device_notes_device_created ON device_notes(device_id, created_at DESC);
CREATE INDEX idx_device_notes_created_by ON device_notes(created_by_user_id);
