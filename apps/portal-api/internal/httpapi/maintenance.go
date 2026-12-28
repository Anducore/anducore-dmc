package httpapi

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/superard/anducore-dmc/apps/portal-api/internal/billing"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
)

// Manutenção periódica da Etapa 2: aplica mudanças de assinatura agendadas ao
// fim do ciclo (downgrades — o Paddle não agenda troca de itens), envia os
// lembretes de inadimplência na cadência decidida (falha imediata via webhook,
// +3d e +7d por este job) e remove contas cujo prazo de retenção legal de um
// ano expirou após a anonimização do encerramento.

const (
	dunningReminder3d = 3 * 24 * time.Hour
	dunningReminder7d = 7 * 24 * time.Hour
)

// RunMaintenanceLoop executa a manutenção em intervalos regulares até o
// contexto ser cancelado. Falhas individuais são registradas e retentadas no
// próximo ciclo — o job nunca derruba o processo.
func (s *Server) RunMaintenanceLoop(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	s.runMaintenanceOnce(ctx, time.Now())
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.runMaintenanceOnce(ctx, now)
		}
	}
}

func (s *Server) runMaintenanceOnce(ctx context.Context, now time.Time) {
	nowMillis := now.UnixMilli()
	subscriptions, err := s.store.ListBillingSubscriptionsForMaintenance(ctx, nowMillis)
	if err != nil {
		s.logger.Error("listar assinaturas para manutenção", "error", err)
	} else {
		for _, subscription := range subscriptions {
			s.maintainSubscription(ctx, subscription, now)
		}
	}
	s.purgeExpiredRetention(ctx, nowMillis)
	s.autocloseStaleTickets(ctx, now)
}

// autocloseStaleTickets encerra tickets resolved sem retorno do cliente em 7
// dias (encerramento natural) e waiting_customer sem resposta em 14 dias
// (abandono). Uma mensagem de sistema fecha a linha do tempo e o cliente é
// notificado por e-mail.
func (s *Server) autocloseStaleTickets(ctx context.Context, now time.Time) {
	resolvedCutoff := now.Add(-ticketResolvedAutoCloseDays * 24 * time.Hour).UnixMilli()
	abandonedCutoff := now.Add(-ticketAbandonedAutoCloseDays * 24 * time.Hour).UnixMilli()
	tickets, err := s.store.ListSupportTicketsForAutoClose(ctx, resolvedCutoff, abandonedCutoff)
	if err != nil {
		s.logger.Error("listar tickets para fechamento automático", "error", err)
		return
	}
	nowMillis := now.UnixMilli()
	for _, ticket := range tickets {
		reason := "resolved"
		if ticket.Status == store.TicketStatusWaitingCustomer {
			reason = "abandoned"
		}
		ticket.Status = store.TicketStatusClosed
		ticket.ClosedAt = sql.NullInt64{Int64: nowMillis, Valid: true}
		ticket.ClosedReason = sql.NullString{String: reason, Valid: true}
		ticket.LastActivityAt = nowMillis
		ticket.UpdatedAt = nowMillis
		if err := s.store.UpdateSupportTicket(ctx, ticket); err != nil {
			s.logger.Error("fechar ticket por inatividade", "ticket_id", ticket.ID, "error", err)
			continue
		}
		if reason == "abandoned" {
			s.addSystemTicketMessage(ctx, ticket.ID, "Ticket encerrado automaticamente por ausência de retorno do cliente.", nowMillis)
		} else {
			s.addSystemTicketMessage(ctx, ticket.ID, "Ticket encerrado automaticamente após período resolvido sem retorno.", nowMillis)
		}
		s.notifyCustomerTicketStatus(ctx, ticket)
		s.logger.Info("ticket encerrado por inatividade", "ticket_id", ticket.ID, "public_number", ticket.PublicNumber, "reason", reason)
	}
}

// maintainSubscription aplica a mudança agendada vencida e dispara os
// lembretes de inadimplência devidos.
func (s *Server) maintainSubscription(ctx context.Context, subscription store.BillingSubscription, now time.Time) {
	nowMillis := now.UnixMilli()
	if subscription.PendingEffectiveAt.Valid && subscription.PendingEffectiveAt.Int64 <= nowMillis {
		s.applyScheduledSubscriptionChange(ctx, subscription, now)
	}
	if subscription.Status == "past_due" {
		s.sendDunningReminders(ctx, subscription, now)
	}
}

func (s *Server) applyScheduledSubscriptionChange(ctx context.Context, subscription store.BillingSubscription, now time.Time) {
	if !subscription.PendingProductCode.Valid || !subscription.PendingBillingCycle.Valid || !subscription.PendingQuantity.Valid {
		return
	}
	pendingProductCode := subscription.PendingProductCode.String
	pendingCycle := subscription.PendingBillingCycle.String
	pendingQuantity := subscription.PendingQuantity.Int64
	clearPending := func() {
		subscription.PendingProductCode = sql.NullString{}
		subscription.PendingBillingCycle = sql.NullString{}
		subscription.PendingQuantity = sql.NullInt64{}
		subscription.PendingEffectiveAt = sql.NullInt64{}
	}
	// Já aplicada (webhook confirmou antes do job) ou assinatura saiu do
	// estado alterável — só limpa o agendamento.
	alreadyCurrent := pendingProductCode == subscription.ProductCode && pendingCycle == subscription.BillingCycle && pendingQuantity == subscription.Quantity
	if alreadyCurrent || (subscription.Status != "active" && subscription.Status != "trialing") || subscription.CancelAtPeriodEnd == 1 {
		clearPending()
		subscription.UpdatedAt = now.UnixMilli()
		if err := s.store.UpsertBillingSubscription(ctx, subscription); err != nil {
			s.logger.Error("limpar mudança agendada obsoleta", "subscription_id", subscription.ID, "error", err)
		}
		if !alreadyCurrent {
			s.audit(ctx, sql.NullString{String: subscription.AccountID, Valid: true}, "billing.subscription_change_dropped", "billing_subscription", subscription.ID, map[string]any{"reason": "subscription_no_longer_changeable", "status": subscription.Status}, "")
		}
		return
	}
	if !s.paymentProviderConfigured() {
		return // sem provedor configurado, retenta no próximo ciclo
	}
	product, ok := billing.FindProduct(pendingProductCode)
	priceID := s.cfg.PaddlePriceIDs()[billing.PriceKey(pendingProductCode, pendingCycle)]
	if !ok || priceID == "" {
		s.logger.Error("mudança agendada com configuração inválida", "subscription_id", subscription.ID, "product_code", pendingProductCode, "billing_cycle", pendingCycle)
		clearPending()
		subscription.UpdatedAt = now.UnixMilli()
		_ = s.store.UpsertBillingSubscription(ctx, subscription)
		return
	}
	// do_not_bill: a mudança vigora imediatamente sem cobrança proporcional —
	// o próximo período já cobra o valor reduzido (decisão comercial).
	if err := s.payments.UpdateSubscription(ctx, subscription.ProviderSubscriptionID, billing.SubscriptionUpdateRequest{
		PriceID:              priceID,
		Quantity:             pendingQuantity,
		ProrationBillingMode: "do_not_bill",
	}); err != nil {
		// Falha transitória ou janela de cobrança do Paddle — retenta no
		// próximo tick; o webhook de renovação reconcilia o estado.
		s.logger.Error("aplicar mudança agendada no provedor", "subscription_id", subscription.ID, "provider_subscription_id", subscription.ProviderSubscriptionID, "error", err)
		return
	}
	clearPending()
	subscription.ProductCode = product.Code
	subscription.BillingCycle = pendingCycle
	subscription.Quantity = pendingQuantity
	subscription.UnitCapacity = product.UnitCapacity
	subscription.Capacity = product.UnitCapacity * pendingQuantity
	subscription.UpdatedAt = now.UnixMilli()
	if err := s.store.UpsertBillingSubscription(ctx, subscription); err != nil {
		s.logger.Error("registrar mudança agendada aplicada", "subscription_id", subscription.ID, "error", err)
	}
	s.audit(ctx, sql.NullString{String: subscription.AccountID, Valid: true}, "billing.subscription_change_applied", "billing_subscription", subscription.ID, map[string]any{"provider_subscription_id": subscription.ProviderSubscriptionID, "product_code": product.Code, "billing_cycle": pendingCycle, "quantity": pendingQuantity, "proration": "do_not_bill", "scheduled": true}, "")
	if account, err := s.store.GetAccountByID(ctx, subscription.AccountID); err == nil {
		installation, instErr := s.store.GetInstallationByID(ctx, subscription.InstallationID)
		installationName := subscription.InstallationID
		if instErr == nil {
			installationName = installation.Name
		}
		portalURL := strings.TrimRight(s.cfg.PublicURL, "/") + "/#/conta/assinaturas"
		subject, body := mailSubscriptionChanged(account, product.Name, mailCycleLabel(pendingCycle, accountLanguage(account)), installationName, portalURL, true)
		if s.emailSender != nil {
			if err := s.emailSender.Send(ctx, account.Email, subject, body); err != nil {
				s.logger.Error("notificar mudança agendada aplicada", "subscription_id", subscription.ID, "error", err)
			}
		}
	}
}

// sendDunningReminders implementa a cadência decidida: a falha inicial já foi
// notificada pelo webhook subscription.past_due; este job envia o lembrete de
// +3 dias e o aviso final de +7 dias (fim da tolerância).
func (s *Server) sendDunningReminders(ctx context.Context, subscription store.BillingSubscription, now time.Time) {
	since := subscription.LastEventAt
	if subscription.PastDueSince.Valid {
		since = subscription.PastDueSince.Int64
	}
	nowMillis := now.UnixMilli()
	lastReminder := int64(0)
	if subscription.LastDunningReminderAt.Valid {
		lastReminder = subscription.LastDunningReminderAt.Int64
	}
	due3d := since + dunningReminder3d.Milliseconds()
	due7d := since + dunningReminder7d.Milliseconds()
	stage := 0
	switch {
	case nowMillis >= due7d && lastReminder < due7d:
		stage = 2
	case nowMillis >= due3d && lastReminder < due3d:
		stage = 1
	default:
		return
	}
	account, err := s.store.GetAccountByID(ctx, subscription.AccountID)
	if err != nil {
		s.logger.Error("consultar conta para lembrete de inadimplência", "account_id", subscription.AccountID, "error", err)
		return
	}
	if account.DeletionRequestedAt.Valid {
		return
	}
	installation, _ := s.store.GetInstallationByID(ctx, subscription.InstallationID)
	installationName := subscription.InstallationID
	if installation.ID != "" {
		installationName = installation.Name
	}
	product, _ := billing.FindProduct(subscription.ProductCode)
	productName := product.Name
	if productName == "" {
		productName = subscription.ProductCode
	}
	portalURL := strings.TrimRight(s.cfg.PublicURL, "/") + "/#/conta/assinaturas"
	subject, body := mailDunningReminder(account, productName, mailCycleLabel(subscription.BillingCycle, accountLanguage(account)), installationName, portalURL, stage)
	if s.emailSender != nil {
		if err := s.emailSender.Send(ctx, account.Email, subject, body); err != nil {
			s.logger.Error("enviar lembrete de inadimplência", "subscription_id", subscription.ID, "stage", stage, "error", err)
			return
		}
	}
	subscription.LastDunningReminderAt = sql.NullInt64{Int64: nowMillis, Valid: true}
	subscription.UpdatedAt = nowMillis
	if err := s.store.UpsertBillingSubscription(ctx, subscription); err != nil {
		s.logger.Error("registrar lembrete de inadimplência enviado", "subscription_id", subscription.ID, "error", err)
	}
	s.audit(ctx, sql.NullString{String: subscription.AccountID, Valid: true}, "billing.dunning_reminder_sent", "billing_subscription", subscription.ID, map[string]any{"stage": stage, "past_due_since": since}, "")
}

// purgeExpiredRetention remove definitivamente contas cuja retenção legal de
// um ano expirou — pedidos, assinaturas e demais linhas saem em cascata.
func (s *Server) purgeExpiredRetention(ctx context.Context, nowMillis int64) {
	accounts, err := s.store.ListAccountsPastRetention(ctx, nowMillis, 50)
	if err != nil {
		s.logger.Error("listar contas com retenção expirada", "error", err)
		return
	}
	for _, account := range accounts {
		if err := s.store.DeleteAccount(ctx, account.ID); err != nil {
			s.logger.Error("remover conta após retenção", "account_id", account.ID, "error", err)
			continue
		}
		s.audit(ctx, sql.NullString{}, "account.purged_after_retention", "account", account.ID, map[string]any{"retention_until": account.RetentionUntil.Int64}, "")
	}
}
