ALTER TABLE installations
    ADD COLUMN IF NOT EXISTS reported_device_count BIGINT,
    ADD COLUMN IF NOT EXISTS devices_reported_at BIGINT;
