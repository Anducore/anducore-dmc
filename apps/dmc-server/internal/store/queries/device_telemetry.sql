-- name: UpsertDeviceInventory :exec
INSERT INTO device_inventory (device_id, report_json, created_at, updated_at)
VALUES (sqlc.arg(device_id), sqlc.arg(report_json), sqlc.arg(created_at), sqlc.arg(updated_at))
ON CONFLICT(device_id) DO UPDATE SET
    report_json = excluded.report_json,
    updated_at = excluded.updated_at;

-- name: GetDeviceInventory :one
SELECT * FROM device_inventory
WHERE device_id = sqlc.arg(device_id)
LIMIT 1;

-- name: InsertDeviceMetricsSample :exec
INSERT INTO device_metrics_samples (id, device_id, report_json, created_at)
VALUES (sqlc.arg(id), sqlc.arg(device_id), sqlc.arg(report_json), sqlc.arg(created_at));

-- name: ListDeviceMetricsSamples :many
SELECT * FROM device_metrics_samples
WHERE device_id = sqlc.arg(device_id)
ORDER BY created_at DESC
LIMIT sqlc.arg(limit_count);

-- name: DeleteOldDeviceMetricsSamples :exec
DELETE FROM device_metrics_samples
WHERE created_at < sqlc.arg(cutoff);

-- name: DeleteExcessDeviceMetricsSamples :exec
DELETE FROM device_metrics_samples AS target
WHERE target.device_id = sqlc.arg(device_id)
  AND target.id NOT IN (
      SELECT samples.id
      FROM device_metrics_samples AS samples
      WHERE samples.device_id = sqlc.arg(device_id)
      ORDER BY samples.created_at DESC, samples.id DESC
      LIMIT sqlc.arg(keep_count)
  );

-- name: UpsertDeviceUserSessions :exec
INSERT INTO device_user_sessions (device_id, report_json, created_at, updated_at)
VALUES (sqlc.arg(device_id), sqlc.arg(report_json), sqlc.arg(created_at), sqlc.arg(updated_at))
ON CONFLICT(device_id) DO UPDATE SET
    report_json = excluded.report_json,
    updated_at = excluded.updated_at;

-- name: GetDeviceUserSessions :one
SELECT * FROM device_user_sessions
WHERE device_id = sqlc.arg(device_id)
LIMIT 1;

-- name: UpdateDeviceLastLoggedInUser :exec
UPDATE devices
SET last_logged_in_user = sqlc.arg(last_logged_in_user)
WHERE id = sqlc.arg(id);
