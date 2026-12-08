CREATE TABLE device_inventory (
    device_id TEXT PRIMARY KEY REFERENCES devices(id) ON DELETE CASCADE,
    report_json TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE device_metrics_samples (
    id TEXT PRIMARY KEY,
    device_id TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    report_json TEXT NOT NULL,
    created_at INTEGER NOT NULL
);

CREATE INDEX idx_device_metrics_samples_device_created ON device_metrics_samples(device_id, created_at DESC);
CREATE INDEX idx_device_metrics_samples_created ON device_metrics_samples(created_at);
