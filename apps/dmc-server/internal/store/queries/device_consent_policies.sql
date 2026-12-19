-- name: GetDeviceConsentPolicy :one
SELECT * FROM device_consent_policies
WHERE device_id = sqlc.arg(device_id)
LIMIT 1;

-- name: UpsertDeviceConsentPolicy :exec
INSERT INTO device_consent_policies (
    device_id, consent_mode, consent_timeout_seconds, created_by, created_at, updated_at
) VALUES (
    sqlc.arg(device_id), sqlc.arg(consent_mode), sqlc.arg(consent_timeout_seconds),
    sqlc.arg(created_by), sqlc.arg(created_at), sqlc.arg(updated_at)
)
ON CONFLICT (device_id) DO UPDATE SET
    consent_mode = excluded.consent_mode,
    consent_timeout_seconds = excluded.consent_timeout_seconds,
    updated_at = excluded.updated_at;

-- name: DeleteDeviceConsentPolicy :exec
DELETE FROM device_consent_policies
WHERE device_id = sqlc.arg(device_id);
