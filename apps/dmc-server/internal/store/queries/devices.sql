-- name: ListDevices :many
SELECT * FROM devices
ORDER BY created_at DESC
LIMIT sqlc.arg(limit_count);

-- name: CountDevices :one
SELECT COUNT(*) FROM devices;


-- name: CountManagedDevices :one
SELECT COUNT(*) FROM devices
WHERE status IN ('online', 'offline', 'disabled');

-- name: CreateDevice :one
INSERT INTO devices (
    id, name, status, hostname, os_type, os_version, os_arch, agent_version,
    enrollment_code_id, public_key, fingerprint, group_key, created_at, updated_at
) VALUES (
    sqlc.arg(id), sqlc.arg(name), sqlc.arg(status), sqlc.arg(hostname), sqlc.arg(os_type),
    sqlc.arg(os_version), sqlc.arg(os_arch), sqlc.arg(agent_version), sqlc.arg(enrollment_code_id),
    sqlc.arg(public_key), sqlc.arg(fingerprint), sqlc.arg(group_key), sqlc.arg(created_at), sqlc.arg(updated_at)
)
RETURNING *;

-- name: GetDeviceByID :one
SELECT * FROM devices
WHERE id = sqlc.arg(id)
LIMIT 1;

-- name: UpdateDeviceHeartbeat :exec
UPDATE devices
SET last_seen_at = sqlc.arg(last_seen_at), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: UpdateDeviceAgentInfo :exec
UPDATE devices
SET hostname = sqlc.arg(hostname), os_type = sqlc.arg(os_type), os_version = sqlc.arg(os_version),
    os_arch = sqlc.arg(os_arch), agent_version = sqlc.arg(agent_version), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: MarkDeviceOnline :execrows
UPDATE devices
SET status = 'online', last_seen_at = sqlc.arg(last_seen_at), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id)
  AND status IN ('online', 'offline');

-- name: MarkDeviceOffline :execrows
UPDATE devices
SET status = 'offline', updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id)
  AND status IN ('online', 'offline');

-- name: MarkOnlineDevicesOffline :execrows
UPDATE devices
SET status = 'offline', updated_at = sqlc.arg(updated_at)
WHERE status = 'online';

-- name: ApproveDevice :execrows
UPDATE devices
SET status = 'offline', group_key = 'DEFAULT', approved_at = sqlc.arg(approved_at), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id)
  AND status = 'pending';

-- name: DeleteDevice :execrows
DELETE FROM devices
WHERE id = sqlc.arg(id);

-- name: RenameDevice :execrows
UPDATE devices
SET name = sqlc.arg(name), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);
