-- Política de consentimento local por dispositivo.
-- A ausência de linha significa herdar a política global do servidor. Quando
-- presente, o modo do dispositivo prevalece sobre o global e o tempo limite nulo
-- herda o tempo limite global. Destinada a servidores não supervisionados e
-- terminais de monitoração sem usuário local disponível.
CREATE TABLE device_consent_policies (
    device_id TEXT PRIMARY KEY REFERENCES devices(id) ON DELETE CASCADE,
    consent_mode TEXT NOT NULL CHECK (consent_mode IN ('disabled', 'notify', 'consent')),
    consent_timeout_seconds INTEGER,
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);
