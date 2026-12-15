-- name: CreateFileAccessGrant :one
INSERT INTO file_access_grants (
    id, device_id, role, access, roots_json, created_by, created_at, updated_at
) VALUES (
    sqlc.arg(id), sqlc.arg(device_id), sqlc.arg(role), sqlc.arg(access), sqlc.arg(roots_json), sqlc.arg(created_by), sqlc.arg(created_at), sqlc.arg(updated_at)
) RETURNING *;

-- name: GetFileAccessGrantByID :one
SELECT * FROM file_access_grants WHERE id = sqlc.arg(id);

-- name: ListFileAccessGrantsForDevice :many
SELECT * FROM file_access_grants
WHERE device_id = sqlc.arg(device_id)
ORDER BY role, access, created_at;

-- name: ListFileAccessGrantsForRoleDevice :many
SELECT * FROM file_access_grants
WHERE role = sqlc.arg(role) AND device_id = sqlc.arg(device_id)
ORDER BY created_at;

-- name: DeleteFileAccessGrant :execrows
DELETE FROM file_access_grants WHERE id = sqlc.arg(id);
