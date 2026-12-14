CREATE TABLE file_delete_jobs (
    id TEXT PRIMARY KEY,
    device_id TEXT NOT NULL,
    path TEXT NOT NULL,
    operation_request_id TEXT NOT NULL UNIQUE,
    state TEXT NOT NULL,
    stage TEXT NOT NULL,
    error_message TEXT,
    entries_processed INTEGER NOT NULL DEFAULT 0,
    entries_discovered INTEGER NOT NULL DEFAULT 0,
    current_path TEXT,
    created_by TEXT,
    created_ip TEXT,
    created_at INTEGER NOT NULL,
    started_at INTEGER,
    completed_at INTEGER,
    updated_at INTEGER NOT NULL,
    cancel_requested INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX idx_file_delete_jobs_state_created_at ON file_delete_jobs(state, created_at);
CREATE INDEX idx_file_delete_jobs_created_at ON file_delete_jobs(created_at DESC);
CREATE INDEX idx_file_delete_jobs_device ON file_delete_jobs(device_id, created_at DESC);
CREATE INDEX idx_file_delete_jobs_operation_request ON file_delete_jobs(operation_request_id);
