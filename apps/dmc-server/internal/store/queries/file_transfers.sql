-- name: CreateFileTransfer :one
INSERT INTO file_transfers (
    id, source_device_id, target_device_id, source_path, target_path,
    overwrite_existing, collision_strategy, state, stage, error_message, size_bytes, transferred_bytes, sha256,
    created_by, created_ip, created_at, started_at, completed_at, updated_at, cancel_requested, copy_job_id
) VALUES (
    sqlc.arg(id), sqlc.arg(source_device_id), sqlc.arg(target_device_id), sqlc.arg(source_path), sqlc.arg(target_path),
    sqlc.arg(overwrite_existing), sqlc.arg(collision_strategy), sqlc.arg(state), sqlc.arg(stage), sqlc.arg(error_message), sqlc.arg(size_bytes), sqlc.arg(transferred_bytes), sqlc.arg(sha256),
    sqlc.arg(created_by), sqlc.arg(created_ip), sqlc.arg(created_at), sqlc.arg(started_at), sqlc.arg(completed_at), sqlc.arg(updated_at), sqlc.arg(cancel_requested), sqlc.arg(copy_job_id)
) RETURNING *;

-- name: GetFileTransferByID :one
SELECT * FROM file_transfers WHERE id = sqlc.arg(id);

-- name: ListFileTransfers :many
SELECT * FROM file_transfers
ORDER BY created_at DESC
LIMIT sqlc.arg(limit_count);

-- name: ListQueuedFileTransfers :many
SELECT ft.*
FROM file_transfers ft
LEFT JOIN devices source ON source.id = ft.source_device_id
LEFT JOIN devices target ON target.id = ft.target_device_id
WHERE ft.state = 'queued'
  AND ft.cancel_requested = 0
  AND (
    source.id IS NULL
    OR target.id IS NULL
    OR source.status IN ('pending', 'disabled')
    OR target.status IN ('pending', 'disabled')
    OR (source.status = 'online' AND target.status = 'online')
  )
ORDER BY ft.created_at ASC;

-- name: ListInterruptedFileTransfers :many
SELECT * FROM file_transfers
WHERE state = 'running';

-- name: UpdateFileTransferProgress :exec
UPDATE file_transfers
SET target_path = sqlc.arg(target_path),
    state = sqlc.arg(state),
    stage = sqlc.arg(stage),
    error_message = sqlc.arg(error_message),
    size_bytes = sqlc.arg(size_bytes),
    transferred_bytes = sqlc.arg(transferred_bytes),
    sha256 = sqlc.arg(sha256),
    resume_sha256 = sqlc.arg(resume_sha256),
    started_at = sqlc.arg(started_at),
    completed_at = sqlc.arg(completed_at),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: MarkFileTransferCancelRequested :execrows
UPDATE file_transfers
SET cancel_requested = 1,
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND state = 'running';

-- name: RequeueRunningFileTransfer :execrows
UPDATE file_transfers
SET state = 'queued',
    stage = 'waiting_agent',
    error_message = NULL,
    size_bytes = CASE
        WHEN transferred_bytes > 0 AND size_bytes >= transferred_bytes AND length(resume_sha256) = 64 THEN size_bytes
        ELSE 0
    END,
    transferred_bytes = CASE
        WHEN transferred_bytes > 0 AND size_bytes >= transferred_bytes AND length(resume_sha256) = 64 THEN transferred_bytes
        ELSE 0
    END,
    sha256 = NULL,
    resume_sha256 = CASE
        WHEN transferred_bytes > 0 AND size_bytes >= transferred_bytes AND length(resume_sha256) = 64 THEN resume_sha256
        ELSE NULL
    END,
    started_at = NULL,
    completed_at = NULL,
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND state = 'running' AND cancel_requested = 0;

-- name: CancelFileTransferRequest :execrows
UPDATE file_transfers
SET state = 'cancelled',
    stage = 'finished',
    error_message = sqlc.arg(error_message),
    completed_at = sqlc.arg(completed_at),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND state = 'running' AND cancel_requested = 1;

-- name: ListTerminalFileTransfersForTargetCleanup :many
SELECT * FROM file_transfers
WHERE target_device_id = sqlc.arg(target_device_id)
  AND state IN ('failed', 'cancelled')
  AND transferred_bytes > 0
ORDER BY updated_at DESC
LIMIT 100;


-- name: ListFileTransfersByCreator :many
SELECT * FROM file_transfers
WHERE created_by = sqlc.arg(created_by)
ORDER BY created_at DESC
LIMIT sqlc.arg(limit_count);
