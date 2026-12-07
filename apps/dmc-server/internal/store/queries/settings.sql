-- name: UpsertServerSetting :exec
INSERT INTO server_settings (key, value_json, updated_at)
VALUES (sqlc.arg(key), sqlc.arg(value_json), sqlc.arg(updated_at))
ON CONFLICT(key) DO UPDATE SET
    value_json = excluded.value_json,
    updated_at = excluded.updated_at;

-- name: GetServerSetting :one
SELECT * FROM server_settings
WHERE key = sqlc.arg(key)
LIMIT 1;
