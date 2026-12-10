ALTER TABLE installations
    ADD COLUMN activation_code_id TEXT REFERENCES activation_codes(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_installations_activation_code ON installations(activation_code_id);
