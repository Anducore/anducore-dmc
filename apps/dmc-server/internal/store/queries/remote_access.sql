-- name: CreateRemoteAccessGrant :one
INSERT INTO remote_access_grants (
    id, device_id, role, permission, created_by, created_at, updated_at
) VALUES (
    sqlc.arg(id), sqlc.arg(device_id), sqlc.arg(role), sqlc.arg(permission), sqlc.arg(created_by), sqlc.arg(created_at), sqlc.arg(updated_at)
) RETURNING *;

-- name: GetRemoteAccessGrantByID :one
SELECT * FROM remote_access_grants
WHERE id = sqlc.arg(id);

-- name: GetRemoteAccessGrantForRoleDevicePermission :one
SELECT * FROM remote_access_grants
WHERE role = sqlc.arg(role)
  AND device_id = sqlc.arg(device_id)
  AND permission = sqlc.arg(permission)
LIMIT 1;

-- name: ListRemoteAccessGrants :many
SELECT rag.*, d.name AS device_name
FROM remote_access_grants rag
JOIN devices d ON d.id = rag.device_id
ORDER BY d.name COLLATE NOCASE, rag.permission, rag.role;

-- name: ListRemoteAccessGrantsForDevice :many
SELECT rag.*, d.name AS device_name
FROM remote_access_grants rag
JOIN devices d ON d.id = rag.device_id
WHERE rag.device_id = sqlc.arg(device_id)
ORDER BY rag.permission, rag.role;

-- name: DeleteRemoteAccessGrant :execrows
DELETE FROM remote_access_grants
WHERE id = sqlc.arg(id);

-- name: CountRemoteAccessGrantsForDevice :one
SELECT COUNT(*)
FROM remote_access_grants
WHERE device_id = sqlc.arg(device_id);

-- name: CreateRemoteAccessOverride :one
INSERT INTO remote_access_overrides (
    id, user_id, scope_type, device_group_id, device_id, permission, access, created_by, created_at, updated_at
) VALUES (
    sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(scope_type), sqlc.arg(device_group_id), sqlc.arg(device_id), sqlc.arg(permission), sqlc.arg(access), sqlc.arg(created_by), sqlc.arg(created_at), sqlc.arg(updated_at)
) RETURNING *;

-- name: UpdateRemoteAccessOverrideAccess :one
UPDATE remote_access_overrides
SET access = sqlc.arg(access), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: GetRemoteAccessOverrideByID :one
SELECT * FROM remote_access_overrides
WHERE id = sqlc.arg(id);

-- name: GetRemoteAccessOverrideByUserGroupPermission :one
SELECT * FROM remote_access_overrides
WHERE user_id = sqlc.arg(user_id)
  AND scope_type = 'device_group'
  AND device_group_id = sqlc.arg(device_group_id)
  AND permission = sqlc.arg(permission)
LIMIT 1;

-- name: GetRemoteAccessOverrideByUserDevicePermission :one
SELECT * FROM remote_access_overrides
WHERE user_id = sqlc.arg(user_id)
  AND scope_type = 'device'
  AND device_id = sqlc.arg(device_id)
  AND permission = sqlc.arg(permission)
LIMIT 1;

-- name: GetRemoteAccessOverrideDetailsByID :one
SELECT rao.*, u.username, u.display_name, u.role AS user_role,
       dg.name AS device_group_name, d.name AS device_name
FROM remote_access_overrides rao
JOIN users u ON u.id = rao.user_id
LEFT JOIN device_groups dg ON dg.id = rao.device_group_id
LEFT JOIN devices d ON d.id = rao.device_id
WHERE rao.id = sqlc.arg(id)
LIMIT 1;

-- name: ListRemoteAccessOverrides :many
SELECT rao.*, u.username, u.display_name, u.role AS user_role,
       dg.name AS device_group_name, d.name AS device_name
FROM remote_access_overrides rao
JOIN users u ON u.id = rao.user_id
LEFT JOIN device_groups dg ON dg.id = rao.device_group_id
LEFT JOIN devices d ON d.id = rao.device_id
ORDER BY u.username COLLATE NOCASE, rao.permission, rao.scope_type, COALESCE(dg.name, d.name, '') COLLATE NOCASE;

-- name: ListGroupRemoteAccessOverridesForUserDevicePermission :many
SELECT rao.*
FROM remote_access_overrides rao
JOIN device_group_memberships dgm ON dgm.group_id = rao.device_group_id
WHERE rao.user_id = sqlc.arg(user_id)
  AND rao.scope_type = 'device_group'
  AND rao.permission = sqlc.arg(permission)
  AND dgm.device_id = sqlc.arg(device_id)
ORDER BY rao.updated_at DESC, rao.id;

-- name: DeleteRemoteAccessOverride :execrows
DELETE FROM remote_access_overrides
WHERE id = sqlc.arg(id);

-- name: CountRemoteAccessOverridesForGroup :one
SELECT COUNT(*)
FROM remote_access_overrides
WHERE scope_type = 'device_group'
  AND device_group_id = sqlc.arg(device_group_id);
