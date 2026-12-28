package store

import (
	"context"
	"strconv"
)

// Implementações Postgres do sistema de tickets de suporte.

const supportTicketColumns = `id, public_number, account_id, contact_email, type, subject, status, priority, locale, assigned_to, first_response_at, resolved_at, closed_at, closed_reason, anonymized_at, created_ip, user_agent, last_customer_message_at, last_internal_message_at, last_activity_at, created_at, updated_at`

func scanSupportTicket(row interface {
	Scan(...any) error
}) (SupportTicket, error) {
	var ticket SupportTicket
	err := row.Scan(&ticket.ID, &ticket.PublicNumber, &ticket.AccountID, &ticket.ContactEmail, &ticket.Type, &ticket.Subject, &ticket.Status, &ticket.Priority, &ticket.Locale, &ticket.AssignedTo, &ticket.FirstResponseAt, &ticket.ResolvedAt, &ticket.ClosedAt, &ticket.ClosedReason, &ticket.AnonymizedAt, &ticket.CreatedIP, &ticket.UserAgent, &ticket.LastCustomerMessageAt, &ticket.LastInternalMessageAt, &ticket.LastActivityAt, &ticket.CreatedAt, &ticket.UpdatedAt)
	return ticket, err
}

func (p *Postgres) CreateSupportTicket(ctx context.Context, ticket SupportTicket) (SupportTicket, error) {
	err := p.db.QueryRowContext(ctx, `INSERT INTO support_tickets (id, account_id, contact_email, type, subject, status, priority, locale, assigned_to, first_response_at, resolved_at, closed_at, closed_reason, anonymized_at, created_ip, user_agent, last_customer_message_at, last_internal_message_at, last_activity_at, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21) RETURNING public_number`,
		ticket.ID, ticket.AccountID, ticket.ContactEmail, ticket.Type, ticket.Subject, ticket.Status, ticket.Priority, ticket.Locale, ticket.AssignedTo, ticket.FirstResponseAt, ticket.ResolvedAt, ticket.ClosedAt, ticket.ClosedReason, ticket.AnonymizedAt, ticket.CreatedIP, ticket.UserAgent, ticket.LastCustomerMessageAt, ticket.LastInternalMessageAt, ticket.LastActivityAt, ticket.CreatedAt, ticket.UpdatedAt).Scan(&ticket.PublicNumber)
	return ticket, translateErr(err)
}

func (p *Postgres) GetSupportTicketByID(ctx context.Context, id string) (SupportTicket, error) {
	return scanSupportTicket(p.db.QueryRowContext(ctx, `SELECT `+supportTicketColumns+` FROM support_tickets WHERE id=$1`, id))
}

func (p *Postgres) ListSupportTicketsByAccount(ctx context.Context, accountID string, limit int64) ([]SupportTicket, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT `+supportTicketColumns+` FROM support_tickets WHERE account_id=$1 ORDER BY last_activity_at DESC LIMIT $2`, accountID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSupportTickets(rows)
}

func scanSupportTickets(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
	Close() error
}) ([]SupportTicket, error) {
	tickets := make([]SupportTicket, 0)
	for rows.Next() {
		ticket, err := scanSupportTicket(rows)
		if err != nil {
			return nil, err
		}
		tickets = append(tickets, ticket)
	}
	return tickets, rows.Err()
}

func (p *Postgres) AdminListSupportTickets(ctx context.Context, filter SupportTicketFilter) ([]SupportTicket, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 100
	}
	where := "WHERE 1=1"
	args := make([]any, 0, 4)
	next := 1
	if filter.Status != "" && filter.Status != "all" {
		where += ` AND status=$` + strconv.Itoa(next)
		args = append(args, filter.Status)
		next++
	}
	if filter.Priority > 0 {
		where += ` AND priority=$` + strconv.Itoa(next)
		args = append(args, filter.Priority)
		next++
	}
	if filter.Query != "" {
		term := "%" + filter.Query + "%"
		where += ` AND (subject ILIKE $` + strconv.Itoa(next) + ` OR contact_email ILIKE $` + strconv.Itoa(next) + ` OR CAST(public_number AS TEXT)=$` + strconv.Itoa(next+1) + ` OR account_id IN (SELECT id FROM accounts WHERE email ILIKE $` + strconv.Itoa(next) + `))`
		args = append(args, term, filter.Query)
		next += 2
	}
	args = append(args, limit)
	// Fila priorizada: chamados ativos primeiro por prioridade e atividade
	// recente; fechados por último, também por atividade.
	rows, err := p.db.QueryContext(ctx, `SELECT `+supportTicketColumns+` FROM support_tickets `+where+` ORDER BY (status='closed') ASC, priority ASC, last_activity_at DESC LIMIT $`+strconv.Itoa(next), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSupportTickets(rows)
}

func (p *Postgres) UpdateSupportTicket(ctx context.Context, ticket SupportTicket) error {
	result, err := p.db.ExecContext(ctx, `UPDATE support_tickets SET contact_email=$2, status=$3, priority=$4, assigned_to=$5, first_response_at=$6, resolved_at=$7, closed_at=$8, closed_reason=$9, anonymized_at=$10, last_customer_message_at=$11, last_internal_message_at=$12, last_activity_at=$13, updated_at=$14 WHERE id=$1`,
		ticket.ID, ticket.ContactEmail, ticket.Status, ticket.Priority, ticket.AssignedTo, ticket.FirstResponseAt, ticket.ResolvedAt, ticket.ClosedAt, ticket.ClosedReason, ticket.AnonymizedAt, ticket.LastCustomerMessageAt, ticket.LastInternalMessageAt, ticket.LastActivityAt, ticket.UpdatedAt)
	if err != nil {
		return translateErr(err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *Postgres) CreateSupportTicketMessage(ctx context.Context, message SupportTicketMessage) error {
	_, err := p.db.ExecContext(ctx, `INSERT INTO support_ticket_messages (id, ticket_id, author_kind, author_account_id, author_internal_user_id, internal_only, body, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		message.ID, message.TicketID, message.AuthorKind, message.AuthorAccountID, message.AuthorInternalUserID, message.InternalOnly, message.Body, message.CreatedAt)
	return translateErr(err)
}

func (p *Postgres) ListSupportTicketMessages(ctx context.Context, ticketID string, includeInternal bool) ([]SupportTicketMessage, error) {
	where := ` WHERE ticket_id=$1`
	if !includeInternal {
		where += ` AND internal_only=0`
	}
	rows, err := p.db.QueryContext(ctx, `SELECT id, ticket_id, author_kind, author_account_id, author_internal_user_id, internal_only, body, created_at FROM support_ticket_messages`+where+` ORDER BY created_at`, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	messages := make([]SupportTicketMessage, 0)
	for rows.Next() {
		var message SupportTicketMessage
		if err := rows.Scan(&message.ID, &message.TicketID, &message.AuthorKind, &message.AuthorAccountID, &message.AuthorInternalUserID, &message.InternalOnly, &message.Body, &message.CreatedAt); err != nil {
			return nil, err
		}
		messages = append(messages, message)
	}
	return messages, rows.Err()
}

func (p *Postgres) CreateSupportAttachment(ctx context.Context, attachment SupportAttachment) error {
	_, err := p.db.ExecContext(ctx, `INSERT INTO support_ticket_attachments (id, ticket_id, message_id, owner_account_id, internal_user_id, mime, file_name, size_bytes, data, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		attachment.ID, attachment.TicketID, attachment.MessageID, attachment.OwnerAccountID, attachment.InternalUserID, attachment.Mime, attachment.FileName, attachment.SizeBytes, attachment.Data, attachment.CreatedAt)
	return translateErr(err)
}

func (p *Postgres) GetSupportAttachment(ctx context.Context, id string) (SupportAttachment, error) {
	var attachment SupportAttachment
	err := p.db.QueryRowContext(ctx, `SELECT id, ticket_id, message_id, owner_account_id, internal_user_id, mime, file_name, size_bytes, data, created_at FROM support_ticket_attachments WHERE id=$1`, id).
		Scan(&attachment.ID, &attachment.TicketID, &attachment.MessageID, &attachment.OwnerAccountID, &attachment.InternalUserID, &attachment.Mime, &attachment.FileName, &attachment.SizeBytes, &attachment.Data, &attachment.CreatedAt)
	return attachment, translateErr(err)
}

func (p *Postgres) ListSupportTicketAttachments(ctx context.Context, ticketID string) ([]SupportAttachment, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT id, ticket_id, message_id, owner_account_id, internal_user_id, mime, file_name, size_bytes, created_at FROM support_ticket_attachments WHERE ticket_id=$1 ORDER BY created_at`, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	attachments := make([]SupportAttachment, 0)
	for rows.Next() {
		var attachment SupportAttachment
		if err := rows.Scan(&attachment.ID, &attachment.TicketID, &attachment.MessageID, &attachment.OwnerAccountID, &attachment.InternalUserID, &attachment.Mime, &attachment.FileName, &attachment.SizeBytes, &attachment.CreatedAt); err != nil {
			return nil, err
		}
		attachments = append(attachments, attachment)
	}
	return attachments, rows.Err()
}

func (p *Postgres) BindSupportAttachment(ctx context.Context, attachmentID, ticketID, messageID string) error {
	result, err := p.db.ExecContext(ctx, `UPDATE support_ticket_attachments SET ticket_id=$2, message_id=$3 WHERE id=$1 AND message_id IS NULL`, attachmentID, ticketID, messageID)
	if err != nil {
		return translateErr(err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return ErrConflict
	}
	return nil
}

func (p *Postgres) ListSupportTicketsForAutoClose(ctx context.Context, resolvedCutoff, abandonedCutoff int64) ([]SupportTicket, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT `+supportTicketColumns+` FROM support_tickets WHERE (status='resolved' AND last_activity_at <= $1) OR (status='waiting_customer' AND last_activity_at <= $2) ORDER BY last_activity_at LIMIT 200`, resolvedCutoff, abandonedCutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSupportTickets(rows)
}

func (p *Postgres) AnonymizeAccountSupportTickets(ctx context.Context, accountID string, now int64) error {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return translateErr(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE support_tickets SET account_id=NULL, contact_email=NULL, anonymized_at=$2, updated_at=$2 WHERE account_id=$1`, accountID, now); err != nil {
		return translateErr(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE support_ticket_messages SET author_account_id=NULL WHERE author_account_id=$1`, accountID); err != nil {
		return translateErr(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE support_ticket_attachments SET owner_account_id=NULL WHERE owner_account_id=$1`, accountID); err != nil {
		return translateErr(err)
	}
	return translateErr(tx.Commit())
}

func (p *Postgres) AdminSupportTicketStats(ctx context.Context, now int64) (SupportTicketStats, error) {
	stats := SupportTicketStats{ByStatus: map[string]int64{}, ActiveByPriority: map[string]int64{}}
	thirtyDaysAgo := now - 30*24*60*60*1000
	if err := p.db.QueryRowContext(ctx, `SELECT COUNT(*),
		(SELECT COUNT(*) FROM support_tickets WHERE created_at >= $1),
		(SELECT COUNT(*) FROM support_tickets WHERE closed_at IS NOT NULL AND closed_at >= $1),
		(SELECT COALESCE(AVG(first_response_at - created_at),0) FROM support_tickets WHERE first_response_at IS NOT NULL AND created_at >= $1),
		(SELECT COALESCE(MAX($2 - last_activity_at),0) FROM support_tickets WHERE status <> 'closed')
		FROM support_tickets`, thirtyDaysAgo, now).Scan(&stats.Total, &stats.Opened30d, &stats.Closed30d, &stats.AvgFirstResponseMs, &stats.OldestActiveSeconds); err != nil {
		return stats, err
	}
	stats.OldestActiveSeconds /= 1000
	rows, err := p.db.QueryContext(ctx, `SELECT status, COUNT(*) FROM support_tickets GROUP BY status`)
	if err != nil {
		return stats, err
	}
	for rows.Next() {
		var status string
		var count int64
		if err := rows.Scan(&status, &count); err != nil {
			rows.Close()
			return stats, err
		}
		stats.ByStatus[status] = count
	}
	rows.Close()
	rows, err = p.db.QueryContext(ctx, `SELECT priority, COUNT(*) FROM support_tickets WHERE status <> 'closed' GROUP BY priority`)
	if err != nil {
		return stats, err
	}
	defer rows.Close()
	for rows.Next() {
		var priority, count int64
		if err := rows.Scan(&priority, &count); err != nil {
			return stats, err
		}
		stats.ActiveByPriority[strconv.FormatInt(priority, 10)] = count
	}
	return stats, rows.Err()
}
