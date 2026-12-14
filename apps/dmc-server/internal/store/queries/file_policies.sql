-- name: GetDeviceFilePolicy :one
SELECT * FROM device_file_policies WHERE device_id = ?;

-- name: UpsertDeviceFilePolicy :exec
INSERT INTO device_file_policies (
    device_id, read_mode, read_roots_json, write_mode, write_roots_json,
    updated_by, created_at, updated_at
) VALUES (
    sqlc.arg(device_id), sqlc.arg(read_mode), sqlc.arg(read_roots_json), sqlc.arg(write_mode), sqlc.arg(write_roots_json),
    sqlc.arg(updated_by), sqlc.arg(created_at), sqlc.arg(updated_at)
)
ON CONFLICT(device_id) DO UPDATE SET
    read_mode = excluded.read_mode,
    read_roots_json = excluded.read_roots_json,
    write_mode = excluded.write_mode,
    write_roots_json = excluded.write_roots_json,
    updated_by = excluded.updated_by,
    updated_at = excluded.updated_at;

-- name: DeleteDeviceFilePolicy :exec
DELETE FROM device_file_policies WHERE device_id = ?;
