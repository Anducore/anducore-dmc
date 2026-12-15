-- name: CountUsers :one
SELECT COUNT(*) FROM users;

-- name: CreateUser :exec
INSERT INTO users (
    id, username, email, display_name, password_hash, role,
    totp_secret, totp_enabled, is_active, failed_login_attempts,
    locked_until, last_login_at, created_at, updated_at
) VALUES (
    sqlc.arg(id), sqlc.arg(username), sqlc.arg(email), sqlc.arg(display_name), sqlc.arg(password_hash), sqlc.arg(role),
    sqlc.arg(totp_secret), sqlc.arg(totp_enabled), sqlc.arg(is_active), sqlc.arg(failed_login_attempts),
    sqlc.arg(locked_until), sqlc.arg(last_login_at), sqlc.arg(created_at), sqlc.arg(updated_at)
);

-- name: GetUserByUsername :one
SELECT * FROM users WHERE username = sqlc.arg(username) LIMIT 1;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = sqlc.arg(id) LIMIT 1;

-- name: UpdateLoginState :exec
UPDATE users
SET failed_login_attempts = sqlc.arg(failed_login_attempts),
    locked_until = sqlc.arg(locked_until),
    last_login_at = sqlc.arg(last_login_at),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: SetTOTPSecret :exec
UPDATE users
SET totp_secret = sqlc.arg(totp_secret),
    totp_enabled = 0,
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: EnableTOTP :exec
UPDATE users
SET totp_enabled = 1,
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = sqlc.arg(email) LIMIT 1;

-- name: UpdateUserProfile :exec
UPDATE users
SET email = sqlc.arg(email),
    display_name = sqlc.arg(display_name),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: UpdateUserPassword :exec
UPDATE users
SET password_hash = sqlc.arg(password_hash),
    failed_login_attempts = 0,
    locked_until = NULL,
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: ListUsers :many
SELECT * FROM users
ORDER BY username COLLATE NOCASE;

-- name: CountActiveAdmins :one
SELECT COUNT(*) FROM users
WHERE role = 'admin' AND is_active = 1;

-- name: UpdateUserAdministration :exec
UPDATE users
SET email = sqlc.arg(email),
    display_name = sqlc.arg(display_name),
    role = sqlc.arg(role),
    is_active = sqlc.arg(is_active),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: ResetUserMFA :exec
UPDATE users
SET totp_secret = NULL,
    totp_enabled = 0,
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);
