CREATE TABLE remote_deployments (
    id TEXT PRIMARY KEY,
    label TEXT,
    server_url TEXT NOT NULL,
    allow_insecure_http INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL,
    total_targets INTEGER NOT NULL,
    succeeded_targets INTEGER NOT NULL DEFAULT 0,
    failed_targets INTEGER NOT NULL DEFAULT 0,
    enrollment_code_id TEXT,
    created_by TEXT,
    created_at INTEGER NOT NULL,
    started_at INTEGER,
    finished_at INTEGER
);

CREATE TABLE remote_deployment_targets (
    id TEXT PRIMARY KEY,
    deployment_id TEXT NOT NULL REFERENCES remote_deployments(id) ON DELETE CASCADE,
    host TEXT NOT NULL,
    os_type TEXT NOT NULL,
    port INTEGER NOT NULL,
    username TEXT NOT NULL,
    auth_method TEXT NOT NULL,
    status TEXT NOT NULL,
    stage TEXT NOT NULL DEFAULT '',
    detail TEXT,
    created_at INTEGER NOT NULL,
    started_at INTEGER,
    finished_at INTEGER
);

CREATE INDEX idx_remote_deployment_targets_deployment ON remote_deployment_targets(deployment_id);
CREATE INDEX idx_remote_deployments_created_at ON remote_deployments(created_at DESC);
