-- Fingerprint SHA-256 da host key SSH de cada alvo Linux. Não é segredo:
-- é material público de verificação persistido para permitir retentativas e
-- retomadas sem reintroduzir aceitação cega de host key.
ALTER TABLE remote_deployment_targets ADD COLUMN ssh_host_key_sha256 TEXT NOT NULL DEFAULT '';
