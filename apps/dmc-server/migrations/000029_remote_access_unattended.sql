-- Adiciona a permissão unattended à matriz RBAC granular de acesso remoto e
-- inclui desktop_control no CHECK, alinhando a tabela ao que a API já aceita.
-- SQLite não altera CHECK constraints in-place. As tabelas são recriadas com
-- a mesma forma e os dados existentes são preservados.
ALTER TABLE remote_access_grants RENAME TO remote_access_grants_old;

CREATE TABLE remote_access_grants (
    id TEXT PRIMARY KEY,
    device_id TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    role TEXT NOT NULL CHECK (role IN ('operator')),
    permission TEXT NOT NULL CHECK (permission IN ('terminal', 'command', 'desktop', 'desktop_control', 'unattended')),
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    UNIQUE (device_id, role, permission)
);

INSERT INTO remote_access_grants (id, device_id, role, permission, created_by, created_at, updated_at)
SELECT id, device_id, role, permission, created_by, created_at, updated_at FROM remote_access_grants_old;

DROP TABLE remote_access_grants_old;

CREATE INDEX idx_remote_access_grants_device ON remote_access_grants(device_id);
CREATE INDEX idx_remote_access_grants_role_device ON remote_access_grants(role, device_id);

ALTER TABLE remote_access_overrides RENAME TO remote_access_overrides_old;

CREATE TABLE remote_access_overrides (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    scope_type TEXT NOT NULL CHECK (scope_type IN ('device_group', 'device')),
    device_group_id TEXT REFERENCES device_groups(id) ON DELETE CASCADE,
    device_id TEXT REFERENCES devices(id) ON DELETE CASCADE,
    permission TEXT NOT NULL CHECK (permission IN ('terminal', 'command', 'desktop', 'desktop_control', 'unattended')),
    access TEXT NOT NULL CHECK (access IN ('deny', 'allow')),
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    CHECK (
        (scope_type = 'device_group' AND device_group_id IS NOT NULL AND device_id IS NULL)
        OR (scope_type = 'device' AND device_id IS NOT NULL AND device_group_id IS NULL)
    )
);

INSERT INTO remote_access_overrides (id, user_id, scope_type, device_group_id, device_id, permission, access, created_by, created_at, updated_at)
SELECT id, user_id, scope_type, device_group_id, device_id, permission, access, created_by, created_at, updated_at FROM remote_access_overrides_old;

DROP TABLE remote_access_overrides_old;

CREATE UNIQUE INDEX uq_remote_access_overrides_user_group_permission
ON remote_access_overrides(user_id, device_group_id, permission)
WHERE scope_type = 'device_group';

CREATE UNIQUE INDEX uq_remote_access_overrides_user_device_permission
ON remote_access_overrides(user_id, device_id, permission)
WHERE scope_type = 'device';

CREATE INDEX idx_remote_access_overrides_user ON remote_access_overrides(user_id);
CREATE INDEX idx_remote_access_overrides_device ON remote_access_overrides(device_id);
CREATE INDEX idx_remote_access_overrides_group ON remote_access_overrides(device_group_id);
