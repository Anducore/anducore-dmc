CREATE TABLE file_transfers (
    id TEXT PRIMARY KEY,
    source_device_id TEXT NOT NULL,
    target_device_id TEXT NOT NULL,
    source_path TEXT NOT NULL,
    target_path TEXT NOT NULL,
    overwrite_existing INTEGER NOT NULL DEFAULT 0,
    state TEXT NOT NULL,
    stage TEXT NOT NULL,
    error_message TEXT,
    size_bytes INTEGER NOT NULL DEFAULT 0,
    transferred_bytes INTEGER NOT NULL DEFAULT 0,
    sha256 TEXT,
    created_by TEXT,
    created_ip TEXT,
    created_at INTEGER NOT NULL,
    started_at INTEGER,
    completed_at INTEGER,
    updated_at INTEGER NOT NULL,
    cancel_requested INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX idx_file_transfers_state_created_at ON file_transfers(state, created_at);
CREATE INDEX idx_file_transfers_created_at ON file_transfers(created_at DESC);
CREATE INDEX idx_file_transfers_source_device ON file_transfers(source_device_id, created_at DESC);
CREATE INDEX idx_file_transfers_target_device ON file_transfers(target_device_id, created_at DESC);
