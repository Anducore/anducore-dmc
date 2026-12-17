-- Parâmetros de conexão WinRM por alvo de implantação remota.
-- Necessários para recriar fielmente um alvo em retentativas de instalação;
-- não são segredos e já eram implícitos na execução original.
ALTER TABLE remote_deployment_targets ADD COLUMN use_tls INTEGER NOT NULL DEFAULT 0;
ALTER TABLE remote_deployment_targets ADD COLUMN insecure_skip_verify INTEGER NOT NULL DEFAULT 0;
