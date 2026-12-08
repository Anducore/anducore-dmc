-- name: CreateEnrollmentCode :one
INSERT INTO enrollment_codes (
    id, code_hash, label, expires_at, max_uses, use_count, created_by, created_at
) VALUES (
    sqlc.arg(id), sqlc.arg(code_hash), sqlc.arg(label), sqlc.arg(expires_at),
    sqlc.arg(max_uses), 0, sqlc.arg(created_by), sqlc.arg(created_at)
)
RETURNING *;

-- name: GetEnrollmentCodeByHash :one
SELECT * FROM enrollment_codes
WHERE code_hash = sqlc.arg(code_hash)
LIMIT 1;

-- name: IncrementEnrollmentCodeUse :execrows
UPDATE enrollment_codes
SET use_count = use_count + 1
WHERE id = sqlc.arg(id)
  AND use_count < max_uses
  AND revoked_at IS NULL
  AND expires_at > sqlc.arg(now);
