-- name: ListDevices :many
SELECT * FROM devices
ORDER BY created_at DESC
LIMIT sqlc.arg(limit_count);

-- name: CountDevices :one
SELECT COUNT(*) FROM devices;
