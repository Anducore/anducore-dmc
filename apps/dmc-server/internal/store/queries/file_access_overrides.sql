-- name: CreateFileAccessOverride :one
INSERT INTO file_access_overrides (
    id, user_id, scope_type, device_group_id, device_id, access, created_by, created_at, updated_at
) VALUES (
    sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(scope_type), sqlc.arg(device_group_id), sqlc.arg(device_id), sqlc.arg(access), sqlc.arg(created_by), sqlc.arg(created_at), sqlc.arg(updated_at)
) RETURNING *;

-- name: UpdateFileAccessOverrideAccess :one
UPDATE file_access_overrides
SET access = sqlc.arg(access), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: GetFileAccessOverrideByID :one
SELECT * FROM file_access_overrides
WHERE id = sqlc.arg(id);

-- name: GetFileAccessOverrideByUserGroup :one
SELECT * FROM file_access_overrides
WHERE user_id = sqlc.arg(user_id)
  AND scope_type = 'device_group'
  AND device_group_id = sqlc.arg(device_group_id)
LIMIT 1;

-- name: GetFileAccessOverrideByUserDevice :one
SELECT * FROM file_access_overrides
WHERE user_id = sqlc.arg(user_id)
  AND scope_type = 'device'
  AND device_id = sqlc.arg(device_id)
LIMIT 1;

-- name: GetFileAccessOverrideDetailsByID :one
SELECT fao.*, u.username, u.display_name, u.role AS user_role,
       dg.name AS device_group_name, d.name AS device_name
FROM file_access_overrides fao
JOIN users u ON u.id = fao.user_id
LEFT JOIN device_groups dg ON dg.id = fao.device_group_id
LEFT JOIN devices d ON d.id = fao.device_id
WHERE fao.id = sqlc.arg(id)
LIMIT 1;

-- name: ListFileAccessOverrides :many
SELECT fao.*, u.username, u.display_name, u.role AS user_role,
       dg.name AS device_group_name, d.name AS device_name
FROM file_access_overrides fao
JOIN users u ON u.id = fao.user_id
LEFT JOIN device_groups dg ON dg.id = fao.device_group_id
LEFT JOIN devices d ON d.id = fao.device_id
ORDER BY u.username COLLATE NOCASE, fao.scope_type, COALESCE(dg.name, d.name, '') COLLATE NOCASE;

-- name: ListFileAccessOverridesForUser :many
SELECT fao.*, u.username, u.display_name, u.role AS user_role,
       dg.name AS device_group_name, d.name AS device_name
FROM file_access_overrides fao
JOIN users u ON u.id = fao.user_id
LEFT JOIN device_groups dg ON dg.id = fao.device_group_id
LEFT JOIN devices d ON d.id = fao.device_id
WHERE fao.user_id = sqlc.arg(user_id)
ORDER BY fao.scope_type, COALESCE(dg.name, d.name, '') COLLATE NOCASE;

-- name: ListGroupFileAccessOverridesForUserDevice :many
SELECT fao.*
FROM file_access_overrides fao
JOIN device_group_memberships dgm ON dgm.group_id = fao.device_group_id
WHERE fao.user_id = sqlc.arg(user_id)
  AND fao.scope_type = 'device_group'
  AND dgm.device_id = sqlc.arg(device_id)
ORDER BY fao.updated_at DESC, fao.id;

-- name: DeleteFileAccessOverride :execrows
DELETE FROM file_access_overrides
WHERE id = sqlc.arg(id);

-- name: CountFileAccessOverridesForGroup :one
SELECT COUNT(*)
FROM file_access_overrides
WHERE scope_type = 'device_group'
  AND device_group_id = sqlc.arg(device_group_id);
