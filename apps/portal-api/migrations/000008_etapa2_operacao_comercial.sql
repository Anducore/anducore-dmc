-- Etapa 2 do portal: operação comercial completa.
--
-- billing_subscriptions: mudanças agendadas ao fim do ciclo (downgrade e
-- redução de quantidade, por decisão comercial) e rastreamento do ciclo de
-- inadimplência para a cadência de notificações (falha, +3d, +7d). O Paddle
-- não agenda troca de itens — o agendamento é local e um job de manutenção
-- aplica o PATCH antes da próxima cobrança.
ALTER TABLE billing_subscriptions
    ADD COLUMN pending_product_code TEXT,
    ADD COLUMN pending_billing_cycle TEXT,
    ADD COLUMN pending_quantity INTEGER,
    ADD COLUMN pending_effective_at BIGINT,
    ADD COLUMN past_due_since BIGINT,
    ADD COLUMN last_dunning_reminder_at BIGINT;

-- accounts: encerramento de conta com retenção legal de um ano. A anonimização
-- dos dados pessoais acontece no pedido — dados fiscais mínimos (pedidos,
-- assinaturas, eventos de auditoria) são retidos até retention_until e depois
-- removidos por cascade no purge agendado.
ALTER TABLE accounts
    ADD COLUMN deletion_requested_at BIGINT,
    ADD COLUMN anonymized_at BIGINT,
    ADD COLUMN retention_until BIGINT;

-- Notas internas de suporte vinculadas à conta (e opcionalmente à instalação).
CREATE TABLE IF NOT EXISTS support_notes (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    installation_id TEXT REFERENCES installations(id) ON DELETE SET NULL,
    internal_user_id TEXT NOT NULL REFERENCES internal_users(id) ON DELETE CASCADE,
    note TEXT NOT NULL,
    created_at BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_support_notes_account ON support_notes(account_id, created_at DESC);
