-- name: CreateFileCopyJob :one
INSERT INTO file_copy_jobs (
    id, source_device_id, target_device_id, source_path, target_path,
    overwrite_existing, collision_strategy, incompatible_name_strategy, state, stage, error_message, created_by, created_ip,
    created_at, started_at, completed_at, updated_at, cancel_requested
) VALUES (
    sqlc.arg(id), sqlc.arg(source_device_id), sqlc.arg(target_device_id), sqlc.arg(source_path), sqlc.arg(target_path),
    sqlc.arg(overwrite_existing), sqlc.arg(collision_strategy), sqlc.arg(incompatible_name_strategy), sqlc.arg(state), sqlc.arg(stage), sqlc.arg(error_message), sqlc.arg(created_by), sqlc.arg(created_ip),
    sqlc.arg(created_at), sqlc.arg(started_at), sqlc.arg(completed_at), sqlc.arg(updated_at), sqlc.arg(cancel_requested)
) RETURNING *;

-- name: GetFileCopyJobByID :one
SELECT * FROM file_copy_jobs WHERE id = sqlc.arg(id);

-- name: ListFileCopyJobs :many
SELECT * FROM file_copy_jobs
ORDER BY created_at DESC
LIMIT sqlc.arg(limit_count);

-- name: ListActiveFileCopyJobs :many
SELECT * FROM file_copy_jobs
WHERE state IN ('queued', 'running')
ORDER BY created_at ASC;

-- name: UpdateFileCopyJob :exec
UPDATE file_copy_jobs
SET state = sqlc.arg(state),
    stage = sqlc.arg(stage),
    error_message = sqlc.arg(error_message),
    started_at = sqlc.arg(started_at),
    completed_at = sqlc.arg(completed_at),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: MarkFileCopyJobCancelRequested :execrows
UPDATE file_copy_jobs
SET cancel_requested = 1,
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND state IN ('queued', 'running');

-- name: CreateFileCopyItem :one
INSERT INTO file_copy_items (
    id, job_id, kind, source_path, target_path, depth, size_bytes, state,
    transfer_id, error_message, created_at, started_at, completed_at, updated_at
) VALUES (
    sqlc.arg(id), sqlc.arg(job_id), sqlc.arg(kind), sqlc.arg(source_path), sqlc.arg(target_path), sqlc.arg(depth), sqlc.arg(size_bytes), sqlc.arg(state),
    sqlc.arg(transfer_id), sqlc.arg(error_message), sqlc.arg(created_at), sqlc.arg(started_at), sqlc.arg(completed_at), sqlc.arg(updated_at)
) RETURNING *;

-- name: GetFileCopyItemByJobSourcePath :one
SELECT * FROM file_copy_items
WHERE job_id = sqlc.arg(job_id) AND source_path = sqlc.arg(source_path);

-- name: GetFileCopyItemByJobTargetPathFold :one
SELECT * FROM file_copy_items
WHERE job_id = sqlc.arg(job_id) AND lower(target_path) = lower(sqlc.arg(target_path))
LIMIT 1;

-- name: ListPendingFileCopyDirectories :many
SELECT fci.* FROM file_copy_items fci
JOIN file_copy_jobs fcj ON fcj.id = fci.job_id
LEFT JOIN devices source ON source.id = fcj.source_device_id
LEFT JOIN devices target ON target.id = fcj.target_device_id
WHERE fci.kind = 'directory'
  AND fci.state = 'pending'
  AND fcj.state IN ('queued', 'running')
  AND fcj.cancel_requested = 0
  AND (
    source.id IS NULL
    OR target.id IS NULL
    OR source.status IN ('pending', 'disabled')
    OR target.status IN ('pending', 'disabled')
    OR (source.status = 'online' AND target.status = 'online')
  )
ORDER BY fci.created_at ASC;

-- name: ClaimFileCopyDirectory :execrows
UPDATE file_copy_items
SET state = 'processing',
    started_at = sqlc.arg(started_at),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND state = 'pending';

-- name: UpdateFileCopyItem :exec
UPDATE file_copy_items
SET state = sqlc.arg(state),
    transfer_id = sqlc.arg(transfer_id),
    error_message = sqlc.arg(error_message),
    started_at = sqlc.arg(started_at),
    completed_at = sqlc.arg(completed_at),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: ResetProcessingFileCopyDirectories :exec
UPDATE file_copy_items
SET state = 'pending',
    started_at = NULL,
    updated_at = sqlc.arg(updated_at)
WHERE kind = 'directory' AND state = 'processing';

-- name: CountActiveFileCopyDirectories :one
SELECT COUNT(*) FROM file_copy_items
WHERE job_id = sqlc.arg(job_id)
  AND kind = 'directory'
  AND state IN ('pending', 'processing');

-- name: CancelPendingFileCopyDirectories :exec
UPDATE file_copy_items
SET state = 'cancelled',
    error_message = sqlc.arg(error_message),
    completed_at = sqlc.arg(completed_at),
    updated_at = sqlc.arg(updated_at)
WHERE job_id = sqlc.arg(job_id)
  AND kind = 'directory'
  AND state = 'pending';

-- name: ListActiveFileCopyJobTransfers :many
SELECT * FROM file_transfers
WHERE copy_job_id = sqlc.arg(job_id)
  AND state IN ('queued', 'running')
ORDER BY created_at ASC;

-- name: SyncFileCopyItemsFromTransfers :exec
UPDATE file_copy_items
SET target_path = (SELECT target_path FROM file_transfers WHERE file_transfers.id = file_copy_items.transfer_id),
    state = (SELECT state FROM file_transfers WHERE file_transfers.id = file_copy_items.transfer_id),
    error_message = (SELECT error_message FROM file_transfers WHERE file_transfers.id = file_copy_items.transfer_id),
    completed_at = (SELECT completed_at FROM file_transfers WHERE file_transfers.id = file_copy_items.transfer_id),
    updated_at = sqlc.arg(updated_at)
WHERE kind = 'file'
  AND transfer_id IS NOT NULL
  AND EXISTS (SELECT 1 FROM file_transfers WHERE file_transfers.id = file_copy_items.transfer_id);

-- name: GetFileCopyJobStats :one
SELECT
    (SELECT COUNT(*) FROM file_copy_items i WHERE i.job_id = sqlc.arg(job_id) AND i.kind = 'directory' AND i.state <> 'skipped') AS total_directories,
    (SELECT COUNT(*) FROM file_copy_items i WHERE i.job_id = sqlc.arg(job_id) AND i.kind = 'directory' AND i.state = 'completed') AS completed_directories,
    (SELECT COUNT(*) FROM file_copy_items i WHERE i.job_id = sqlc.arg(job_id) AND i.kind = 'directory' AND i.state = 'failed') AS failed_directories,
    (SELECT COUNT(*) FROM file_copy_items i WHERE i.job_id = sqlc.arg(job_id) AND i.kind = 'file' AND i.state <> 'skipped') AS total_files,
    (SELECT COUNT(*) FROM file_transfers ft WHERE ft.copy_job_id = sqlc.arg(job_id) AND ft.state = 'completed') AS completed_files,
    (SELECT COUNT(*) FROM file_transfers ft WHERE ft.copy_job_id = sqlc.arg(job_id) AND ft.state = 'failed') AS failed_files,
    (SELECT COUNT(*) FROM file_transfers ft WHERE ft.copy_job_id = sqlc.arg(job_id) AND ft.state = 'cancelled') AS cancelled_files,
    (SELECT COUNT(*) FROM file_transfers ft WHERE ft.copy_job_id = sqlc.arg(job_id) AND ft.state IN ('queued', 'running')) AS active_files,
    COALESCE((SELECT SUM(i.size_bytes) FROM file_copy_items i WHERE i.job_id = sqlc.arg(job_id) AND i.kind = 'file' AND i.state <> 'skipped'), 0) AS total_bytes,
    COALESCE((SELECT SUM(ft.transferred_bytes) FROM file_transfers ft WHERE ft.copy_job_id = sqlc.arg(job_id)), 0) AS transferred_bytes,
    (SELECT COUNT(*) FROM file_copy_items i WHERE i.job_id = sqlc.arg(job_id) AND i.state = 'skipped') AS skipped_entries;


-- name: ListFileCopyJobsByCreator :many
SELECT * FROM file_copy_jobs
WHERE created_by = sqlc.arg(created_by)
ORDER BY created_at DESC
LIMIT sqlc.arg(limit_count);
