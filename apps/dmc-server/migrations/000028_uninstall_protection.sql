-- Proteção contra desinstalação do agente por senha.
-- As senhas existem em três níveis independentes e opcionais — global, grupo
-- de dispositivos e dispositivo individual — e somente verificadores bcrypt
-- são persistidos, nunca o texto claro. A presença da linha ativa o nível;
-- a remoção da linha o desativa. A proteção efetiva de um dispositivo é a
-- união dos três níveis: protegido quando qualquer nível possui senha e a
-- desinstalação local aceita qualquer senha válida dos níveis aplicáveis.
-- O conjunto efetivo é propagado ao agente pelo canal autenticado e a última
-- configuração recebida permanece vigente com o agente offline.
CREATE TABLE uninstall_protection_global (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    password_hash TEXT NOT NULL,
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE device_group_uninstall_passwords (
    group_id TEXT PRIMARY KEY REFERENCES device_groups(id) ON DELETE CASCADE,
    password_hash TEXT NOT NULL,
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE device_uninstall_passwords (
    device_id TEXT PRIMARY KEY REFERENCES devices(id) ON DELETE CASCADE,
    password_hash TEXT NOT NULL,
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);
