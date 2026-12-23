ALTER TABLE accounts
    ADD COLUMN IF NOT EXISTS preferred_language TEXT NOT NULL DEFAULT 'pt-BR'
    CHECK (preferred_language IN ('pt-BR', 'en'));
