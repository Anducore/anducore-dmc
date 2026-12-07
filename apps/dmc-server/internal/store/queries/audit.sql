-- name: CreateAuditEvent :exec
INSERT INTO audit_events (
    id, actor_user_id, action, target_type, target_id,
    metadata_json, ip, created_at
) VALUES (
    sqlc.arg(id), sqlc.arg(actor_user_id), sqlc.arg(action), sqlc.arg(target_type), sqlc.arg(target_id),
    sqlc.arg(metadata_json), sqlc.arg(ip), sqlc.arg(created_at)
);

-- name: ListAuditEvents :many
SELECT * FROM audit_events
ORDER BY created_at DESC
LIMIT sqlc.arg(limit_count);
