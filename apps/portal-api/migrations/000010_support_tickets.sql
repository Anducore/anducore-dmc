-- Sistema de tickets de suporte do portal.
--
-- support_tickets: chamado com número público sequencial amigável, vínculo
-- opcional à conta comercial (tickets anônimos seguem apenas por e-mail),
-- workflow de status, prioridade de triagem 1–5 e carimbos usados por métricas
-- e pelo fechamento automático de inatividade.
--
-- support_ticket_messages: linha do tempo do chamado. author_kind distingue
-- cliente, equipe interna e eventos de sistema; internal_only marca notas
-- técnicas privadas da equipe Anducore, nunca expostas na API do cliente.
--
-- support_ticket_attachments: imagens coladas no composer (captura de tela),
-- armazenadas no banco para ficarem cobertas pelo backup pg_dump. O vínculo
-- com ticket/mensagem é preenchido quando a mensagem é criada — antes disso
-- o upload pertence apenas a quem o enviou.

CREATE SEQUENCE IF NOT EXISTS support_ticket_number_seq;

CREATE TABLE IF NOT EXISTS support_tickets (
    id TEXT PRIMARY KEY,
    public_number BIGINT NOT NULL DEFAULT nextval('support_ticket_number_seq') UNIQUE,
    account_id TEXT REFERENCES accounts(id) ON DELETE SET NULL,
    contact_email TEXT,
    type TEXT NOT NULL,
    subject TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'open',
    priority INTEGER NOT NULL DEFAULT 3,
    locale TEXT,
    assigned_to TEXT REFERENCES internal_users(id) ON DELETE SET NULL,
    first_response_at BIGINT,
    resolved_at BIGINT,
    closed_at BIGINT,
    closed_reason TEXT,
    anonymized_at BIGINT,
    created_ip TEXT,
    user_agent TEXT,
    last_customer_message_at BIGINT,
    last_internal_message_at BIGINT,
    last_activity_at BIGINT NOT NULL,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_support_tickets_account ON support_tickets(account_id, last_activity_at DESC);
CREATE INDEX IF NOT EXISTS idx_support_tickets_status ON support_tickets(status, priority, last_activity_at DESC);
CREATE INDEX IF NOT EXISTS idx_support_tickets_autoclose ON support_tickets(status, last_activity_at) WHERE status IN ('resolved', 'waiting_customer');

CREATE TABLE IF NOT EXISTS support_ticket_messages (
    id TEXT PRIMARY KEY,
    ticket_id TEXT NOT NULL REFERENCES support_tickets(id) ON DELETE CASCADE,
    author_kind TEXT NOT NULL,
    author_account_id TEXT REFERENCES accounts(id) ON DELETE SET NULL,
    author_internal_user_id TEXT REFERENCES internal_users(id) ON DELETE SET NULL,
    internal_only INTEGER NOT NULL DEFAULT 0,
    body TEXT NOT NULL,
    created_at BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_support_ticket_messages_ticket ON support_ticket_messages(ticket_id, created_at);

CREATE TABLE IF NOT EXISTS support_ticket_attachments (
    id TEXT PRIMARY KEY,
    ticket_id TEXT REFERENCES support_tickets(id) ON DELETE CASCADE,
    message_id TEXT REFERENCES support_ticket_messages(id) ON DELETE SET NULL,
    owner_account_id TEXT REFERENCES accounts(id) ON DELETE SET NULL,
    internal_user_id TEXT REFERENCES internal_users(id) ON DELETE SET NULL,
    mime TEXT NOT NULL,
    file_name TEXT,
    size_bytes BIGINT NOT NULL,
    data BYTEA NOT NULL,
    created_at BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_support_ticket_attachments_ticket ON support_ticket_attachments(ticket_id);
CREATE INDEX IF NOT EXISTS idx_support_ticket_attachments_message ON support_ticket_attachments(message_id) WHERE message_id IS NOT NULL;
