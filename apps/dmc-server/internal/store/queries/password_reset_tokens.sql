-- name: CreatePasswordResetToken :exec
INSERT INTO password_reset_tokens (
    id, user_id, token_hash, expires_at, used_at, created_ip, created_at
) VALUES (
    sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(token_hash), sqlc.arg(expires_at), sqlc.arg(used_at), sqlc.arg(created_ip), sqlc.arg(created_at)
);

-- name: GetPasswordResetTokenByHash :one
SELECT * FROM password_reset_tokens WHERE token_hash = sqlc.arg(token_hash) LIMIT 1;

-- name: GetLatestPasswordResetTokenByUser :one
SELECT * FROM password_reset_tokens WHERE user_id = sqlc.arg(user_id) ORDER BY created_at DESC LIMIT 1;

-- name: InvalidatePasswordResetTokensByUser :exec
UPDATE password_reset_tokens
SET used_at = sqlc.arg(used_at)
WHERE user_id = sqlc.arg(user_id) AND used_at IS NULL;

-- name: ConsumePasswordResetToken :execrows
UPDATE password_reset_tokens
SET used_at = sqlc.arg(used_at)
WHERE id = sqlc.arg(id) AND used_at IS NULL AND expires_at > sqlc.arg(now);

-- name: DeleteExpiredPasswordResetTokens :exec
DELETE FROM password_reset_tokens WHERE expires_at < sqlc.arg(now);
