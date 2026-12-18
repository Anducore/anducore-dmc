-- Matriz RBAC granular para terminal remoto e execução de comandos.
-- A concessão base é por papel/dispositivo/recurso. A exceção por usuário pode
-- permitir ou negar em grupo/dispositivo e segue a precedência individual >
-- grupo > base, com a exceção mais restritiva vencendo entre grupos.
CREATE TABLE remote_access_grants (
    id TEXT PRIMARY KEY,
    device_id TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    role TEXT NOT NULL CHECK (role IN ('operator')),
    permission TEXT NOT NULL CHECK (permission IN ('terminal', 'command')),
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    UNIQUE (device_id, role, permission)
);

CREATE INDEX idx_remote_access_grants_device ON remote_access_grants(device_id);
CREATE INDEX idx_remote_access_grants_role_device ON remote_access_grants(role, device_id);

CREATE TABLE remote_access_overrides (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    scope_type TEXT NOT NULL CHECK (scope_type IN ('device_group', 'device')),
    device_group_id TEXT REFERENCES device_groups(id) ON DELETE CASCADE,
    device_id TEXT REFERENCES devices(id) ON DELETE CASCADE,
    permission TEXT NOT NULL CHECK (permission IN ('terminal', 'command')),
    access TEXT NOT NULL CHECK (access IN ('deny', 'allow')),
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    CHECK (
        (scope_type = 'device_group' AND device_group_id IS NOT NULL AND device_id IS NULL)
        OR (scope_type = 'device' AND device_id IS NOT NULL AND device_group_id IS NULL)
    )
);

CREATE UNIQUE INDEX uq_remote_access_overrides_user_group_permission
ON remote_access_overrides(user_id, device_group_id, permission)
WHERE scope_type = 'device_group';

CREATE UNIQUE INDEX uq_remote_access_overrides_user_device_permission
ON remote_access_overrides(user_id, device_id, permission)
WHERE scope_type = 'device';

CREATE INDEX idx_remote_access_overrides_user ON remote_access_overrides(user_id);
CREATE INDEX idx_remote_access_overrides_device ON remote_access_overrides(device_id);
CREATE INDEX idx_remote_access_overrides_group ON remote_access_overrides(device_group_id);
