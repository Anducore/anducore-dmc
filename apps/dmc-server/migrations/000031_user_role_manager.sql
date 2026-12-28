-- Adiciona o papel manager aos usuários locais: acesso administrativo completo
-- aos dispositivos e à instalação, exceto a administração de usuários locais
-- (criar, alterar papel/ativação, redefinir senha ou MFA de outras contas).
-- SQLite não altera CHECK constraints in-place. A tabela é recriada com a
-- mesma forma e os dados existentes são preservados. A reconstrução usa uma
-- tabela auxiliar sem renomear a original: ALTER TABLE ... RENAME reescreveria
-- as cláusulas REFERENCES users(id) das demais tabelas para o nome temporário,
-- deixando referências quebradas após o DROP. defer_foreign_keys adia a
-- verificação das FKs até o COMMIT, quando users já existe novamente.
PRAGMA defer_foreign_keys=ON;

CREATE TABLE users_new (
    id TEXT PRIMARY KEY,
    username TEXT NOT NULL COLLATE NOCASE,
    email TEXT NOT NULL COLLATE NOCASE,
    display_name TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('admin', 'manager', 'operator', 'viewer')),
    totp_secret TEXT,
    totp_enabled INTEGER NOT NULL DEFAULT 0,
    is_active INTEGER NOT NULL DEFAULT 1,
    failed_login_attempts INTEGER NOT NULL DEFAULT 0,
    locked_until INTEGER,
    last_login_at INTEGER,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

INSERT INTO users_new (id, username, email, display_name, password_hash, role, totp_secret, totp_enabled, is_active, failed_login_attempts, locked_until, last_login_at, created_at, updated_at)
SELECT id, username, email, display_name, password_hash, role, totp_secret, totp_enabled, is_active, failed_login_attempts, locked_until, last_login_at, created_at, updated_at FROM users;

DROP TABLE users;

ALTER TABLE users_new RENAME TO users;

CREATE UNIQUE INDEX idx_users_username ON users(username);
CREATE UNIQUE INDEX idx_users_email ON users(email) WHERE email <> '';
