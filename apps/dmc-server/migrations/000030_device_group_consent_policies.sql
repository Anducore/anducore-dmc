-- Política de consentimento local por grupo de dispositivos.
-- A ausência de linha significa que o grupo não participa da resolução. Quando
-- presente, o modo do grupo prevalece sobre o global e o tempo limite nulo
-- herda o tempo limite global. Um dispositivo pode pertencer a vários grupos
-- com política: nesse caso vale a política mais protetiva do usuário local
-- (consent > notify > disabled) e, em empate de modo, o menor tempo limite
-- não nulo. A exceção individual do dispositivo segue prevalecendo sobre todos
-- os grupos (precedência dispositivo > grupo > global).
CREATE TABLE device_group_consent_policies (
    group_id TEXT PRIMARY KEY REFERENCES device_groups(id) ON DELETE CASCADE,
    consent_mode TEXT NOT NULL CHECK (consent_mode IN ('disabled', 'notify', 'consent')),
    consent_timeout_seconds INTEGER,
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);
