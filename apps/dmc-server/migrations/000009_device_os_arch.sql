ALTER TABLE devices ADD COLUMN os_arch TEXT;

CREATE INDEX idx_devices_os_arch ON devices(os_arch);
