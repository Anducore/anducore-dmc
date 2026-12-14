-- name: CreateTrustedBrowser :exec
INSERT INTO trusted_browsers (
    id, user_id, token_hash, expires_at,
    created_at, last_used_at, ip, user_agent
) VALUES (
    sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(token_hash), sqlc.arg(expires_at),
    sqlc.arg(created_at), sqlc.arg(last_used_at), sqlc.arg(ip), sqlc.arg(user_agent)
);

-- name: GetTrustedBrowserByTokenHash :one
SELECT * FROM trusted_browsers WHERE token_hash = sqlc.arg(token_hash) LIMIT 1;

-- name: TouchTrustedBrowser :exec
UPDATE trusted_browsers
SET last_used_at = sqlc.arg(last_used_at)
WHERE id = sqlc.arg(id);

-- name: DeleteTrustedBrowser :exec
DELETE FROM trusted_browsers WHERE id = sqlc.arg(id);

-- name: DeleteExpiredTrustedBrowsers :exec
DELETE FROM trusted_browsers WHERE expires_at < sqlc.arg(now);

-- name: DeleteTrustedBrowsersByUser :exec
DELETE FROM trusted_browsers WHERE user_id = sqlc.arg(user_id);
