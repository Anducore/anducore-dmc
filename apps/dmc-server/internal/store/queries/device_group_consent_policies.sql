-- name: GetDeviceGroupConsentPolicy :one
SELECT * FROM device_group_consent_policies
WHERE group_id = sqlc.arg(group_id)
LIMIT 1;

-- name: UpsertDeviceGroupConsentPolicy :exec
INSERT INTO device_group_consent_policies (
    group_id, consent_mode, consent_timeout_seconds, created_by, created_at, updated_at
) VALUES (
    sqlc.arg(group_id), sqlc.arg(consent_mode), sqlc.arg(consent_timeout_seconds),
    sqlc.arg(created_by), sqlc.arg(created_at), sqlc.arg(updated_at)
)
ON CONFLICT (group_id) DO UPDATE SET
    consent_mode = excluded.consent_mode,
    consent_timeout_seconds = excluded.consent_timeout_seconds,
    updated_at = excluded.updated_at;

-- name: DeleteDeviceGroupConsentPolicy :execrows
DELETE FROM device_group_consent_policies
WHERE group_id = sqlc.arg(group_id);

-- name: ListDeviceGroupConsentPoliciesForDevice :many
SELECT dgcp.*, dg.name AS group_name
FROM device_group_consent_policies dgcp
JOIN device_group_memberships dgm ON dgm.group_id = dgcp.group_id
JOIN device_groups dg ON dg.id = dgcp.group_id
WHERE dgm.device_id = sqlc.arg(device_id)
ORDER BY dg.name COLLATE NOCASE;
