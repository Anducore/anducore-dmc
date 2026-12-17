-- name: CreateDeviceGroup :one
INSERT INTO device_groups (
    id, name, description, created_by, created_at, updated_at
) VALUES (
    sqlc.arg(id), sqlc.arg(name), sqlc.arg(description), sqlc.arg(created_by), sqlc.arg(created_at), sqlc.arg(updated_at)
) RETURNING *;

-- name: GetDeviceGroupByID :one
SELECT * FROM device_groups
WHERE id = sqlc.arg(id)
LIMIT 1;

-- name: GetDeviceGroupByName :one
SELECT * FROM device_groups
WHERE name = sqlc.arg(name) COLLATE NOCASE
LIMIT 1;

-- name: ListDeviceGroups :many
SELECT dg.*, COUNT(dgm.device_id) AS member_count
FROM device_groups dg
LEFT JOIN device_group_memberships dgm ON dgm.group_id = dg.id
GROUP BY dg.id
ORDER BY dg.name COLLATE NOCASE;

-- name: UpdateDeviceGroup :execrows
UPDATE device_groups
SET name = sqlc.arg(name), description = sqlc.arg(description), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: TouchDeviceGroup :exec
UPDATE device_groups
SET updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: DeleteDeviceGroup :execrows
DELETE FROM device_groups
WHERE id = sqlc.arg(id);

-- name: ListDeviceGroupMemberships :many
SELECT dgm.group_id, dgm.device_id, dgm.created_at, dg.name AS group_name
FROM device_group_memberships dgm
JOIN device_groups dg ON dg.id = dgm.group_id
ORDER BY dg.name COLLATE NOCASE, dgm.device_id;

-- name: ListDeviceGroupMembershipsForDevice :many
SELECT dgm.group_id, dgm.device_id, dgm.created_at, dg.name AS group_name
FROM device_group_memberships dgm
JOIN device_groups dg ON dg.id = dgm.group_id
WHERE dgm.device_id = sqlc.arg(device_id)
ORDER BY dg.name COLLATE NOCASE;

-- name: ListDeviceGroupMemberIDs :many
SELECT device_id
FROM device_group_memberships
WHERE group_id = sqlc.arg(group_id)
ORDER BY device_id;

-- name: CreateDeviceGroupMembership :exec
INSERT INTO device_group_memberships (
    group_id, device_id, created_by, created_at
) VALUES (
    sqlc.arg(group_id), sqlc.arg(device_id), sqlc.arg(created_by), sqlc.arg(created_at)
);

-- name: DeleteDeviceGroupMembership :execrows
DELETE FROM device_group_memberships
WHERE group_id = sqlc.arg(group_id)
  AND device_id = sqlc.arg(device_id);
