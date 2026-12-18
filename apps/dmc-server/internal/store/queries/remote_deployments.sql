-- name: CreateRemoteDeployment :one
INSERT INTO remote_deployments (
    id, label, server_url, allow_insecure_http, status, total_targets,
    enrollment_code_id, created_by, created_at
) VALUES (
    sqlc.arg(id), sqlc.arg(label), sqlc.arg(server_url), sqlc.arg(allow_insecure_http), sqlc.arg(status), sqlc.arg(total_targets),
    sqlc.arg(enrollment_code_id), sqlc.arg(created_by), sqlc.arg(created_at)
) RETURNING *;

-- name: GetRemoteDeploymentByID :one
SELECT * FROM remote_deployments WHERE id = sqlc.arg(id);

-- name: ListRemoteDeployments :many
SELECT * FROM remote_deployments
ORDER BY created_at DESC
LIMIT sqlc.arg(limit_count);

-- name: UpdateRemoteDeploymentStatus :exec
UPDATE remote_deployments
SET status = sqlc.arg(status),
    started_at = sqlc.arg(started_at),
    finished_at = sqlc.arg(finished_at),
    succeeded_targets = sqlc.arg(succeeded_targets),
    failed_targets = sqlc.arg(failed_targets)
WHERE id = sqlc.arg(id);

-- name: CreateRemoteDeploymentTarget :exec
INSERT INTO remote_deployment_targets (
    id, deployment_id, host, os_type, port, username, auth_method, protocol, use_tls, insecure_skip_verify, ssh_host_key_sha256, status, created_at
) VALUES (
    sqlc.arg(id), sqlc.arg(deployment_id), sqlc.arg(host), sqlc.arg(os_type), sqlc.arg(port), sqlc.arg(username), sqlc.arg(auth_method), sqlc.arg(protocol), sqlc.arg(use_tls), sqlc.arg(insecure_skip_verify), sqlc.arg(ssh_host_key_sha256), sqlc.arg(status), sqlc.arg(created_at)
);

-- name: ListRemoteDeploymentTargets :many
SELECT * FROM remote_deployment_targets
WHERE deployment_id = sqlc.arg(deployment_id)
ORDER BY created_at ASC;

-- name: UpdateRemoteDeploymentTargetProgress :exec
UPDATE remote_deployment_targets
SET status = sqlc.arg(status),
    stage = sqlc.arg(stage),
    detail = sqlc.arg(detail),
    started_at = sqlc.arg(started_at),
    finished_at = sqlc.arg(finished_at)
WHERE id = sqlc.arg(id);

-- name: ListInterruptedRemoteDeploymentTargets :many
SELECT * FROM remote_deployment_targets
WHERE status IN ('pending', 'running');

-- name: MarkRemoteDeploymentTargetsCanceled :exec
UPDATE remote_deployment_targets
SET status = 'canceled',
    stage = '',
    detail = sqlc.arg(detail),
    finished_at = sqlc.arg(finished_at)
WHERE deployment_id = sqlc.arg(deployment_id)
  AND status IN ('pending', 'running');

-- name: ResetInterruptedRemoteDeploymentTargetsForResume :execrows
UPDATE remote_deployment_targets
SET status = 'pending',
    stage = '',
    detail = NULL,
    started_at = NULL,
    finished_at = NULL
WHERE deployment_id = sqlc.arg(deployment_id)
  AND status = 'interrupted';

-- name: MarkRemoteDeploymentResuming :execrows
UPDATE remote_deployments
SET status = 'running',
    finished_at = NULL
WHERE id = sqlc.arg(id)
  AND status = 'interrupted';
