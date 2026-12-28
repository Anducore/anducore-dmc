package store

import (
	"context"
	"sort"
	"strconv"
	"strings"
)

// Implementações em memória do sistema de tickets — espelham postgres_tickets.

func sortTicketsQueue(tickets []SupportTicket) {
	sort.Slice(tickets, func(i, j int) bool {
		iClosed := tickets[i].Status == TicketStatusClosed
		jClosed := tickets[j].Status == TicketStatusClosed
		if iClosed != jClosed {
			return !iClosed
		}
		if tickets[i].Priority != tickets[j].Priority {
			return tickets[i].Priority < tickets[j].Priority
		}
		return tickets[i].LastActivityAt > tickets[j].LastActivityAt
	})
}

func (m *Memory) CreateSupportTicket(_ context.Context, ticket SupportTicket) (SupportTicket, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ticketSeq++
	ticket.PublicNumber = m.ticketSeq
	m.supportTickets[ticket.ID] = ticket
	return ticket, nil
}

func (m *Memory) GetSupportTicketByID(_ context.Context, id string) (SupportTicket, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ticket, ok := m.supportTickets[id]
	if !ok {
		return SupportTicket{}, ErrNotFound
	}
	return ticket, nil
}

func (m *Memory) ListSupportTicketsByAccount(_ context.Context, accountID string, limit int64) ([]SupportTicket, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	tickets := make([]SupportTicket, 0)
	for _, ticket := range m.supportTickets {
		if ticket.AccountID.Valid && ticket.AccountID.String == accountID {
			tickets = append(tickets, ticket)
		}
	}
	sort.Slice(tickets, func(i, j int) bool { return tickets[i].LastActivityAt > tickets[j].LastActivityAt })
	if limit > 0 && int64(len(tickets)) > limit {
		tickets = tickets[:limit]
	}
	return tickets, nil
}

func (m *Memory) AdminListSupportTickets(_ context.Context, filter SupportTicketFilter) ([]SupportTicket, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	query := strings.ToLower(filter.Query)
	accountEmails := map[string]string{}
	for id, account := range m.accounts {
		accountEmails[id] = strings.ToLower(account.Email)
	}
	tickets := make([]SupportTicket, 0)
	for _, ticket := range m.supportTickets {
		if filter.Status != "" && filter.Status != "all" && ticket.Status != filter.Status {
			continue
		}
		if filter.Priority > 0 && ticket.Priority != filter.Priority {
			continue
		}
		if query != "" {
			matches := strings.Contains(strings.ToLower(ticket.Subject), query) ||
				(ticket.ContactEmail.Valid && strings.Contains(strings.ToLower(ticket.ContactEmail.String), query)) ||
				strconv.FormatInt(ticket.PublicNumber, 10) == filter.Query
			if !matches && ticket.AccountID.Valid {
				if email, ok := accountEmails[ticket.AccountID.String]; ok {
					matches = strings.Contains(email, query)
				}
			}
			if !matches {
				continue
			}
		}
		tickets = append(tickets, ticket)
	}
	sortTicketsQueue(tickets)
	limit := filter.Limit
	if limit <= 0 {
		limit = 100
	}
	if int64(len(tickets)) > limit {
		tickets = tickets[:limit]
	}
	return tickets, nil
}

func (m *Memory) UpdateSupportTicket(_ context.Context, ticket SupportTicket) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.supportTickets[ticket.ID]
	if !ok {
		return ErrNotFound
	}
	existing.ContactEmail = ticket.ContactEmail
	existing.Status = ticket.Status
	existing.Priority = ticket.Priority
	existing.AssignedTo = ticket.AssignedTo
	existing.FirstResponseAt = ticket.FirstResponseAt
	existing.ResolvedAt = ticket.ResolvedAt
	existing.ClosedAt = ticket.ClosedAt
	existing.ClosedReason = ticket.ClosedReason
	existing.AnonymizedAt = ticket.AnonymizedAt
	existing.LastCustomerMessageAt = ticket.LastCustomerMessageAt
	existing.LastInternalMessageAt = ticket.LastInternalMessageAt
	existing.LastActivityAt = ticket.LastActivityAt
	existing.UpdatedAt = ticket.UpdatedAt
	m.supportTickets[ticket.ID] = existing
	return nil
}

func (m *Memory) CreateSupportTicketMessage(_ context.Context, message SupportTicketMessage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.supportMessages == nil {
		m.supportMessages = map[string]SupportTicketMessage{}
	}
	m.supportMessages[message.ID] = message
	return nil
}

func (m *Memory) ListSupportTicketMessages(_ context.Context, ticketID string, includeInternal bool) ([]SupportTicketMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	messages := make([]SupportTicketMessage, 0)
	for _, message := range m.supportMessages {
		if message.TicketID != ticketID {
			continue
		}
		if !includeInternal && message.InternalOnly == 1 {
			continue
		}
		messages = append(messages, message)
	}
	sort.Slice(messages, func(i, j int) bool { return messages[i].CreatedAt < messages[j].CreatedAt })
	return messages, nil
}

func (m *Memory) CreateSupportAttachment(_ context.Context, attachment SupportAttachment) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.supportAttachments == nil {
		m.supportAttachments = map[string]SupportAttachment{}
	}
	m.supportAttachments[attachment.ID] = attachment
	return nil
}

func (m *Memory) GetSupportAttachment(_ context.Context, id string) (SupportAttachment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	attachment, ok := m.supportAttachments[id]
	if !ok {
		return SupportAttachment{}, ErrNotFound
	}
	return attachment, nil
}

func (m *Memory) ListSupportTicketAttachments(_ context.Context, ticketID string) ([]SupportAttachment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	attachments := make([]SupportAttachment, 0)
	for _, attachment := range m.supportAttachments {
		if attachment.TicketID.Valid && attachment.TicketID.String == ticketID {
			attachment.Data = nil
			attachments = append(attachments, attachment)
		}
	}
	sort.Slice(attachments, func(i, j int) bool { return attachments[i].CreatedAt < attachments[j].CreatedAt })
	return attachments, nil
}

func (m *Memory) BindSupportAttachment(_ context.Context, attachmentID, ticketID, messageID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	attachment, ok := m.supportAttachments[attachmentID]
	if !ok {
		return ErrNotFound
	}
	if attachment.MessageID.Valid {
		return ErrConflict
	}
	attachment.TicketID = stringNull(ticketID)
	attachment.MessageID = stringNull(messageID)
	m.supportAttachments[attachmentID] = attachment
	return nil
}

func (m *Memory) ListSupportTicketsForAutoClose(_ context.Context, resolvedCutoff, abandonedCutoff int64) ([]SupportTicket, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	tickets := make([]SupportTicket, 0)
	for _, ticket := range m.supportTickets {
		if ticket.Status == TicketStatusResolved && ticket.LastActivityAt <= resolvedCutoff {
			tickets = append(tickets, ticket)
		} else if ticket.Status == TicketStatusWaitingCustomer && ticket.LastActivityAt <= abandonedCutoff {
			tickets = append(tickets, ticket)
		}
	}
	sort.Slice(tickets, func(i, j int) bool { return tickets[i].LastActivityAt < tickets[j].LastActivityAt })
	if len(tickets) > 200 {
		tickets = tickets[:200]
	}
	return tickets, nil
}

func (m *Memory) AnonymizeAccountSupportTickets(_ context.Context, accountID string, now int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, ticket := range m.supportTickets {
		if ticket.AccountID.Valid && ticket.AccountID.String == accountID {
			ticket.AccountID.Valid = false
			ticket.ContactEmail.Valid = false
			ticket.AnonymizedAt = int64Null(now, true)
			ticket.UpdatedAt = now
			m.supportTickets[id] = ticket
		}
	}
	for id, message := range m.supportMessages {
		if message.AuthorAccountID.Valid && message.AuthorAccountID.String == accountID {
			message.AuthorAccountID.Valid = false
			m.supportMessages[id] = message
		}
	}
	for id, attachment := range m.supportAttachments {
		if attachment.OwnerAccountID.Valid && attachment.OwnerAccountID.String == accountID {
			attachment.OwnerAccountID.Valid = false
			m.supportAttachments[id] = attachment
		}
	}
	return nil
}

func (m *Memory) AdminSupportTicketStats(_ context.Context, now int64) (SupportTicketStats, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	stats := SupportTicketStats{ByStatus: map[string]int64{}, ActiveByPriority: map[string]int64{}}
	thirtyDaysAgo := now - 30*24*60*60*1000
	stats.Total = int64(len(m.supportTickets))
	var firstResponseSum, firstResponseCount, oldestActive int64
	for _, ticket := range m.supportTickets {
		stats.ByStatus[ticket.Status]++
		if ticket.Status != TicketStatusClosed {
			stats.ActiveByPriority[strconv.FormatInt(ticket.Priority, 10)]++
			if age := now - ticket.LastActivityAt; age > oldestActive {
				oldestActive = age
			}
		}
		if ticket.CreatedAt >= thirtyDaysAgo {
			stats.Opened30d++
			if ticket.FirstResponseAt.Valid {
				firstResponseSum += ticket.FirstResponseAt.Int64 - ticket.CreatedAt
				firstResponseCount++
			}
		}
		if ticket.ClosedAt.Valid && ticket.ClosedAt.Int64 >= thirtyDaysAgo {
			stats.Closed30d++
		}
	}
	if firstResponseCount > 0 {
		stats.AvgFirstResponseMs = firstResponseSum / firstResponseCount
	}
	stats.OldestActiveSeconds = oldestActive / 1000
	return stats, nil
}
