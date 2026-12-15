-- name: CreateFileDeleteJob :one
INSERT INTO file_delete_jobs (
    id, device_id, path, operation_request_id, state, stage, error_message,
    entries_processed, entries_discovered, current_path, created_by, created_ip,
    created_at, started_at, completed_at, updated_at, cancel_requested
) VALUES (
    sqlc.arg(id), sqlc.arg(device_id), sqlc.arg(path), sqlc.arg(operation_request_id), sqlc.arg(state), sqlc.arg(stage), sqlc.arg(error_message),
    sqlc.arg(entries_processed), sqlc.arg(entries_discovered), sqlc.arg(current_path), sqlc.arg(created_by), sqlc.arg(created_ip),
    sqlc.arg(created_at), sqlc.arg(started_at), sqlc.arg(completed_at), sqlc.arg(updated_at), sqlc.arg(cancel_requested)
) RETURNING *;

-- name: GetFileDeleteJobByID :one
SELECT * FROM file_delete_jobs WHERE id = sqlc.arg(id);

-- name: GetFileDeleteJobByOperationRequestID :one
SELECT * FROM file_delete_jobs WHERE operation_request_id = sqlc.arg(operation_request_id);

-- name: ListFileDeleteJobs :many
SELECT * FROM file_delete_jobs
ORDER BY created_at DESC
LIMIT sqlc.arg(limit_count);

-- name: ListActiveFileDeleteJobs :many
SELECT * FROM file_delete_jobs
WHERE state IN ('queued', 'running')
ORDER BY created_at ASC;

-- name: CountRunningFileDeleteJobsForDevice :one
SELECT COUNT(*) FROM file_delete_jobs
WHERE device_id = sqlc.arg(device_id) AND state = 'running';

-- name: StartFileDeleteJob :execrows
UPDATE file_delete_jobs
SET state = 'running',
    stage = 'deleting',
    started_at = sqlc.arg(started_at),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND state = 'queued' AND cancel_requested = 0;

-- name: UpdateFileDeleteJobProgress :exec
UPDATE file_delete_jobs
SET entries_processed = sqlc.arg(entries_processed),
    entries_discovered = sqlc.arg(entries_discovered),
    current_path = sqlc.arg(current_path),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND state = 'running';

-- name: UpdateFileDeleteJobStage :exec
UPDATE file_delete_jobs
SET stage = sqlc.arg(stage),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND state IN ('queued', 'running');

-- name: FinishFileDeleteJob :execrows
UPDATE file_delete_jobs
SET state = sqlc.arg(state),
    stage = sqlc.arg(stage),
    error_message = sqlc.arg(error_message),
    completed_at = sqlc.arg(completed_at),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND state IN ('queued', 'running');

-- name: MarkFileDeleteJobCancelRequested :execrows
UPDATE file_delete_jobs
SET cancel_requested = 1,
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND state IN ('queued', 'running');


-- name: ListFileDeleteJobsByCreator :many
SELECT * FROM file_delete_jobs
WHERE created_by = sqlc.arg(created_by)
ORDER BY created_at DESC
LIMIT sqlc.arg(limit_count);
