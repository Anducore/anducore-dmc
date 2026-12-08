-- name: GetUserSetting :one
SELECT * FROM user_settings
WHERE user_id = sqlc.arg(user_id)
  AND key = sqlc.arg(key)
LIMIT 1;

-- name: UpsertUserSetting :exec
INSERT INTO user_settings (user_id, key, value_json, updated_at)
VALUES (sqlc.arg(user_id), sqlc.arg(key), sqlc.arg(value_json), sqlc.arg(updated_at))
ON CONFLICT(user_id, key) DO UPDATE SET
    value_json = excluded.value_json,
    updated_at = excluded.updated_at;
