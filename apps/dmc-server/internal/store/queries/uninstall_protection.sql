-- name: GetUninstallProtectionGlobal :one
SELECT * FROM uninstall_protection_global
WHERE id = 1
LIMIT 1;

-- name: UpsertUninstallProtectionGlobal :exec
INSERT INTO uninstall_protection_global (id, password_hash, created_by, created_at, updated_at)
VALUES (1, sqlc.arg(password_hash), sqlc.arg(created_by), sqlc.arg(created_at), sqlc.arg(updated_at))
ON CONFLICT (id) DO UPDATE SET
    password_hash = excluded.password_hash,
    updated_at = excluded.updated_at;

-- name: DeleteUninstallProtectionGlobal :exec
DELETE FROM uninstall_protection_global
WHERE id = 1;

-- name: GetDeviceGroupUninstallPassword :one
SELECT * FROM device_group_uninstall_passwords
WHERE group_id = sqlc.arg(group_id)
LIMIT 1;

-- name: UpsertDeviceGroupUninstallPassword :exec
INSERT INTO device_group_uninstall_passwords (group_id, password_hash, created_by, created_at, updated_at)
VALUES (sqlc.arg(group_id), sqlc.arg(password_hash), sqlc.arg(created_by), sqlc.arg(created_at), sqlc.arg(updated_at))
ON CONFLICT (group_id) DO UPDATE SET
    password_hash = excluded.password_hash,
    updated_at = excluded.updated_at;

-- name: DeleteDeviceGroupUninstallPassword :exec
DELETE FROM device_group_uninstall_passwords
WHERE group_id = sqlc.arg(group_id);

-- name: ListDeviceGroupUninstallPasswords :many
SELECT * FROM device_group_uninstall_passwords;

-- name: GetDeviceUninstallPassword :one
SELECT * FROM device_uninstall_passwords
WHERE device_id = sqlc.arg(device_id)
LIMIT 1;

-- name: UpsertDeviceUninstallPassword :exec
INSERT INTO device_uninstall_passwords (device_id, password_hash, created_by, created_at, updated_at)
VALUES (sqlc.arg(device_id), sqlc.arg(password_hash), sqlc.arg(created_by), sqlc.arg(created_at), sqlc.arg(updated_at))
ON CONFLICT (device_id) DO UPDATE SET
    password_hash = excluded.password_hash,
    updated_at = excluded.updated_at;

-- name: DeleteDeviceUninstallPassword :exec
DELETE FROM device_uninstall_passwords
WHERE device_id = sqlc.arg(device_id);

-- name: ListDeviceGroupUninstallPasswordsForGroups :many
SELECT * FROM device_group_uninstall_passwords
WHERE group_id IN (sqlc.slice('group_ids'));
