-- name: CreateSession :exec
INSERT INTO sessions (
    id, user_id, token_hash, mfa_verified, expires_at,
    created_at, last_used_at, ip, user_agent
) VALUES (
    sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(token_hash), sqlc.arg(mfa_verified), sqlc.arg(expires_at),
    sqlc.arg(created_at), sqlc.arg(last_used_at), sqlc.arg(ip), sqlc.arg(user_agent)
);

-- name: GetSessionByTokenHash :one
SELECT * FROM sessions WHERE token_hash = sqlc.arg(token_hash) LIMIT 1;

-- name: TouchSession :exec
UPDATE sessions
SET last_used_at = sqlc.arg(last_used_at)
WHERE id = sqlc.arg(id);

-- name: MarkSessionMFAVerified :exec
UPDATE sessions
SET mfa_verified = 1,
    last_used_at = sqlc.arg(last_used_at)
WHERE id = sqlc.arg(id);

-- name: DeleteSession :exec
DELETE FROM sessions WHERE id = sqlc.arg(id);

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE expires_at < sqlc.arg(now);

-- name: DeleteSessionsByUser :exec
DELETE FROM sessions WHERE user_id = sqlc.arg(user_id);

-- name: DeleteOtherSessionsByUser :exec
DELETE FROM sessions WHERE user_id = sqlc.arg(user_id) AND id != sqlc.arg(current_session_id);
