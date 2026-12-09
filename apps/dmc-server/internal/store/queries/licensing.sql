-- name: GetInstallationIdentity :one
SELECT * FROM installation_identity
WHERE id = 1
LIMIT 1;

-- name: CreateInstallationIdentityIfAbsent :exec
INSERT OR IGNORE INTO installation_identity (
    id, public_key, private_key, fingerprint, created_at
) VALUES (
    1, sqlc.arg(public_key), sqlc.arg(private_key), sqlc.arg(fingerprint), sqlc.arg(created_at)
);

-- name: GetLicenseState :one
SELECT * FROM license_state
WHERE id = 1
LIMIT 1;

-- name: UpsertLicenseState :exec
INSERT INTO license_state (
    id, installation_id, account_id, license_id, plan, device_limit, license_version,
    token, installation_credential, issued_at, expires_at, last_validated_at,
    last_renewal_at, last_error, created_at, updated_at
) VALUES (
    1, sqlc.arg(installation_id), sqlc.arg(account_id), sqlc.arg(license_id), sqlc.arg(plan),
    sqlc.arg(device_limit), sqlc.arg(license_version), sqlc.arg(token), sqlc.arg(installation_credential),
    sqlc.arg(issued_at), sqlc.arg(expires_at), sqlc.arg(last_validated_at), sqlc.arg(last_renewal_at),
    sqlc.arg(last_error), sqlc.arg(created_at), sqlc.arg(updated_at)
)
ON CONFLICT(id) DO UPDATE SET
    installation_id = excluded.installation_id,
    account_id = excluded.account_id,
    license_id = excluded.license_id,
    plan = excluded.plan,
    device_limit = excluded.device_limit,
    license_version = excluded.license_version,
    token = excluded.token,
    installation_credential = excluded.installation_credential,
    issued_at = excluded.issued_at,
    expires_at = excluded.expires_at,
    last_validated_at = excluded.last_validated_at,
    last_renewal_at = excluded.last_renewal_at,
    last_error = excluded.last_error,
    updated_at = excluded.updated_at;
