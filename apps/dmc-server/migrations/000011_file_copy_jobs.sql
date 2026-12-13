CREATE TABLE file_copy_jobs (
    id TEXT PRIMARY KEY,
    source_device_id TEXT NOT NULL,
    target_device_id TEXT NOT NULL,
    source_path TEXT NOT NULL,
    target_path TEXT NOT NULL,
    overwrite_existing INTEGER NOT NULL DEFAULT 0,
    state TEXT NOT NULL,
    stage TEXT NOT NULL,
    error_message TEXT,
    created_by TEXT,
    created_ip TEXT,
    created_at INTEGER NOT NULL,
    started_at INTEGER,
    completed_at INTEGER,
    updated_at INTEGER NOT NULL,
    cancel_requested INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX idx_file_copy_jobs_state_created_at ON file_copy_jobs(state, created_at);
CREATE INDEX idx_file_copy_jobs_created_at ON file_copy_jobs(created_at DESC);
CREATE INDEX idx_file_copy_jobs_source_device ON file_copy_jobs(source_device_id, created_at DESC);
CREATE INDEX idx_file_copy_jobs_target_device ON file_copy_jobs(target_device_id, created_at DESC);

CREATE TABLE file_copy_items (
    id TEXT PRIMARY KEY,
    job_id TEXT NOT NULL,
    kind TEXT NOT NULL,
    source_path TEXT NOT NULL,
    target_path TEXT NOT NULL,
    depth INTEGER NOT NULL DEFAULT 0,
    size_bytes INTEGER NOT NULL DEFAULT 0,
    state TEXT NOT NULL,
    transfer_id TEXT,
    error_message TEXT,
    created_at INTEGER NOT NULL,
    started_at INTEGER,
    completed_at INTEGER,
    updated_at INTEGER NOT NULL,
    UNIQUE(job_id, source_path)
);

CREATE INDEX idx_file_copy_items_job ON file_copy_items(job_id, kind, state);
CREATE INDEX idx_file_copy_items_state_created_at ON file_copy_items(state, created_at);
CREATE INDEX idx_file_copy_items_transfer ON file_copy_items(transfer_id);
CREATE INDEX idx_file_copy_items_job_target_lower ON file_copy_items(job_id, lower(target_path));

ALTER TABLE file_transfers ADD COLUMN copy_job_id TEXT;
CREATE INDEX idx_file_transfers_copy_job ON file_transfers(copy_job_id, state);
