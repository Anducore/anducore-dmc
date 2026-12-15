-- name: CreateDeviceNote :one
INSERT INTO device_notes (
    id, device_id, content, created_by_user_id, updated_by_user_id, created_at, updated_at
) VALUES (
    sqlc.arg(id), sqlc.arg(device_id), sqlc.arg(content), sqlc.arg(created_by_user_id), sqlc.arg(updated_by_user_id), sqlc.arg(created_at), sqlc.arg(updated_at)
)
RETURNING *;

-- name: GetDeviceNoteByID :one
SELECT * FROM device_notes
WHERE id = sqlc.arg(id) AND device_id = sqlc.arg(device_id)
LIMIT 1;


-- name: GetDeviceNoteDetailsByID :one
SELECT
    device_notes.*,
    creator.username AS created_by_username,
    creator.display_name AS created_by_display_name,
    updater.username AS updated_by_username,
    updater.display_name AS updated_by_display_name
FROM device_notes
JOIN users creator ON creator.id = device_notes.created_by_user_id
LEFT JOIN users updater ON updater.id = device_notes.updated_by_user_id
WHERE device_notes.id = sqlc.arg(id) AND device_notes.device_id = sqlc.arg(device_id)
LIMIT 1;

-- name: ListDeviceNotes :many
SELECT
    device_notes.*,
    creator.username AS created_by_username,
    creator.display_name AS created_by_display_name,
    updater.username AS updated_by_username,
    updater.display_name AS updated_by_display_name
FROM device_notes
JOIN users creator ON creator.id = device_notes.created_by_user_id
LEFT JOIN users updater ON updater.id = device_notes.updated_by_user_id
WHERE device_notes.device_id = sqlc.arg(device_id)
ORDER BY device_notes.created_at DESC, device_notes.id DESC
LIMIT sqlc.arg(limit_count);

-- name: UpdateDeviceNote :execrows
UPDATE device_notes
SET content = sqlc.arg(content), updated_by_user_id = sqlc.arg(updated_by_user_id), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND device_id = sqlc.arg(device_id);

-- name: DeleteDeviceNote :execrows
DELETE FROM device_notes
WHERE id = sqlc.arg(id) AND device_id = sqlc.arg(device_id);
