ALTER TABLE devices ADD COLUMN public_key TEXT;
ALTER TABLE devices ADD COLUMN fingerprint TEXT;
ALTER TABLE devices ADD COLUMN group_key TEXT NOT NULL DEFAULT 'PENDING_APPROVAL';
ALTER TABLE devices ADD COLUMN approved_at INTEGER;

CREATE UNIQUE INDEX idx_devices_fingerprint ON devices(fingerprint) WHERE fingerprint IS NOT NULL;
CREATE INDEX idx_devices_group_key ON devices(group_key);
