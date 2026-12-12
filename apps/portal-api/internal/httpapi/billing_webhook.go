package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/superard/anducore-dmc/apps/portal-api/internal/billing"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
)

type paddleWebhookEnvelope struct {
	EventID        string          `json:"event_id"`
	EventType      string          `json:"event_type"`
	OccurredAt     string          `json:"occurred_at"`
	NotificationID string          `json:"notification_id"`
	Data           json.RawMessage `json:"data"`
}

type paddleCustomData map[string]any

func customString(data paddleCustomData, key string) string {
	if data == nil {
		return ""
	}
	value, ok := data[key].(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(value)
}

type paddleTransactionEvent struct {
	ID             string           `json:"id"`
	Status         string           `json:"status"`
	SubscriptionID string           `json:"subscription_id"`
	Origin         string           `json:"origin"`
	CustomData     paddleCustomData `json:"custom_data"`
	Items          []struct {
		Quantity int64 `json:"quantity"`
		Price    struct {
			ID string `json:"id"`
		} `json:"price"`
	} `json:"items"`
}

type paddleSubscriptionEvent struct {
	ID            string           `json:"id"`
	Status        string           `json:"status"`
	CustomerID    string           `json:"customer_id"`
	TransactionID string           `json:"transaction_id"`
	CustomData    paddleCustomData `json:"custom_data"`
	Items         []struct {
		Quantity int64 `json:"quantity"`
		Price    struct {
			ID string `json:"id"`
		} `json:"price"`
	} `json:"items"`
	CurrentBillingPeriod *struct {
		StartsAt string `json:"starts_at"`
		EndsAt   string `json:"ends_at"`
	} `json:"current_billing_period"`
	ScheduledChange *struct {
		Action      string `json:"action"`
		EffectiveAt string `json:"effective_at"`
	} `json:"scheduled_change"`
	CanceledAt string `json:"canceled_at"`
}

func parsePaddleMillis(value string) sql.NullInt64 {
	if strings.TrimSpace(value) == "" {
		return sql.NullInt64{}
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: parsed.UnixMilli(), Valid: true}
}

func (s *Server) handlePaddleWebhook(w http.ResponseWriter, r *http.Request) {
	secret, err := s.cfg.PaddleWebhookSecretValue()
	if err != nil {
		s.logger.Error("ler segredo de webhook Paddle", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if secret == "" {
		writeError(w, http.StatusServiceUnavailable, "webhook_not_configured", "webhook Paddle não configurado")
		return
	}
	rawBody, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "corpo de webhook inválido")
		return
	}
	if err := billing.VerifyPaddleSignature(rawBody, r.Header.Get("Paddle-Signature"), secret, time.Now()); err != nil {
		s.logger.Warn("webhook Paddle rejeitado por assinatura", "error", err)
		writeError(w, http.StatusUnauthorized, "invalid_signature", "assinatura de webhook inválida")
		return
	}
	var envelope paddleWebhookEnvelope
	if err := json.Unmarshal(rawBody, &envelope); err != nil || envelope.EventID == "" || envelope.EventType == "" {
		writeError(w, http.StatusBadRequest, "invalid_webhook", "evento de webhook inválido")
		return
	}
	now := time.Now().UnixMilli()
	event := store.BillingWebhookEvent{
		EventID:     envelope.EventID,
		EventType:   envelope.EventType,
		PayloadJSON: string(rawBody),
		CreatedAt:   now,
	}
	if envelope.NotificationID != "" {
		event.NotificationID = sql.NullString{String: envelope.NotificationID, Valid: true}
	}
	if occurred := parsePaddleMillis(envelope.OccurredAt); occurred.Valid {
		event.OccurredAt = occurred
	}
	if err := s.store.CreateBillingWebhookEvent(r.Context(), event); err != nil {
		if !errors.Is(err, store.ErrConflict) {
			s.logger.Error("registrar webhook Paddle", "event_id", envelope.EventID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
		existing, lookupErr := s.store.GetBillingWebhookEvent(r.Context(), envelope.EventID)
		if lookupErr != nil {
			s.logger.Error("consultar webhook Paddle duplicado", "event_id", envelope.EventID, "error", lookupErr)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
		if existing.ProcessedAt.Valid {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "duplicate": true})
			return
		}
	}
	if err := s.processPaddleWebhook(r, envelope); err != nil {
		s.logger.Error("processar webhook Paddle", "event_id", envelope.EventID, "event_type", envelope.EventType, "error", err)
		writeError(w, http.StatusInternalServerError, "webhook_processing_failed", "não foi possível processar o evento")
		return
	}
	if err := s.store.MarkBillingWebhookEventProcessed(r.Context(), envelope.EventID, "", time.Now().UnixMilli()); err != nil {
		s.logger.Error("marcar webhook Paddle como processado", "event_id", envelope.EventID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) notifyBillingSubscriptionEvent(r *http.Request, accountID string, installation store.Installation, subscription store.BillingSubscription, eventType string) {
	if accountID == "" || s.emailSender == nil {
		return
	}
	account, err := s.store.GetAccountByID(r.Context(), accountID)
	if err != nil {
		s.logger.Error("consultar conta para notificação de billing", "account_id", accountID, "error", err)
		return
	}
	product, _ := billing.FindProduct(subscription.ProductCode)
	productName := product.Name
	if productName == "" {
		productName = subscription.ProductCode
	}
	cycleLabel := billing.BillingCycleLabel(subscription.BillingCycle)
	portalURL := strings.TrimRight(s.cfg.PublicURL, "/") + "/#/conta/assinaturas"
	var subject, body string
	switch eventType {
	case "subscription.created", "subscription.activated", "subscription.trialing":
		subject = "Assinatura ativada — Anducore DMC"
		body = "Olá, " + account.DisplayName + ".\n\nA assinatura " + productName + " (" + cycleLabel + ") foi ativada para a instalação \"" + installation.Name + "\". Ela adiciona " + strconv.FormatInt(subscription.Capacity, 10) + " dispositivos à capacidade comercial enquanto estiver ativa.\n\nO servidor self-hosted refletirá a nova capacidade na próxima renovação de licença. Você pode acompanhar o estado em: " + portalURL + "\n\nO recibo fiscal da cobrança é emitido pelo Paddle separadamente."
	case "subscription.past_due":
		subject = "Falha no pagamento da assinatura — Anducore DMC"
		body = "Olá, " + account.DisplayName + ".\n\nNão foi possível cobrar a renovação da assinatura " + productName + " (" + cycleLabel + ") da instalação \"" + installation.Name + "\".\n\nA capacidade contratada permanece considerada durante a tolerância inicial de até sete dias, conforme a política comercial, enquanto o Paddle realiza as retentativas. Atualize o método de pagamento pelo link enviado pelo Paddle ou acompanhe a assinatura em: " + portalURL + "\n\nApós o fim da tolerância sem regularização, a capacidade paga poderá deixar de entrar nos próximos tokens de licença. Os dados e dispositivos do servidor não são apagados por essa redução."
	case "subscription.canceled":
		subject = "Assinatura encerrada — Anducore DMC"
		body = "Olá, " + account.DisplayName + ".\n\nA assinatura " + productName + " (" + cycleLabel + ") da instalação \"" + installation.Name + "\" foi encerrada. A capacidade paga correspondente deixará de ser incluída nos próximos tokens de licença renovados pelo servidor.\n\nVocê pode contratar novamente quando necessário em: " + portalURL
	default:
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.emailSender.Send(ctx, account.Email, subject, body); err != nil {
		s.logger.Error("enviar notificação de billing", "event_type", eventType, "subscription_id", subscription.ID, "error", err)
	}
}

func (s *Server) processPaddleWebhook(r *http.Request, envelope paddleWebhookEnvelope) error {
	switch envelope.EventType {
	case "transaction.paid", "transaction.completed", "transaction.payment_failed", "transaction.past_due", "transaction.canceled":
		var data paddleTransactionEvent
		if err := json.Unmarshal(envelope.Data, &data); err != nil {
			return err
		}
		return s.processPaddleTransactionEvent(r, envelope.EventType, data)
	case "subscription.created", "subscription.activated", "subscription.updated", "subscription.resumed", "subscription.past_due", "subscription.paused", "subscription.trialing", "subscription.canceled":
		var data paddleSubscriptionEvent
		if err := json.Unmarshal(envelope.Data, &data); err != nil {
			return err
		}
		return s.processPaddleSubscriptionEvent(r, envelope, data)
	default:
		return nil
	}
}

func (s *Server) processPaddleTransactionEvent(r *http.Request, eventType string, data paddleTransactionEvent) error {
	if data.Origin == "subscription_recurring" || data.Origin == "subscription_charge" || data.Origin == "subscription_payment_method_change" {
		return nil
	}
	orderID := customString(data.CustomData, "order_id")
	var order store.BillingOrder
	var err error
	if orderID != "" {
		order, err = s.store.GetBillingOrderByID(r.Context(), orderID)
	} else if data.ID != "" {
		order, err = s.store.GetBillingOrderByTransactionID(r.Context(), data.ID)
	} else {
		return nil
	}
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if order.ProviderTransactionID.Valid && order.ProviderTransactionID.String != data.ID {
		return nil
	}
	if !order.ProviderTransactionID.Valid && data.ID != "" {
		order.ProviderTransactionID = sql.NullString{String: data.ID, Valid: true}
	}
	if product, ok := billing.FindProduct(order.ProductCode); ok {
		expectedPriceID := s.cfg.PaddlePriceIDs()[billing.PriceKey(order.ProductCode, order.BillingCycle)]
		quantity := int64(0)
		for _, item := range data.Items {
			if item.Quantity > 0 && (item.Price.ID == expectedPriceID || (expectedPriceID == "" && len(data.Items) == 1)) {
				quantity = item.Quantity
				break
			}
		}
		if quantity == 0 && len(data.Items) == 1 && data.Items[0].Quantity > 0 {
			quantity = data.Items[0].Quantity
		}
		if quantity > 0 && quantity != order.Quantity {
			if amount, amountErr := billing.AmountCents(product, order.BillingCycle, quantity); amountErr == nil {
				order.Quantity = quantity
				order.AmountCents = amount
			}
		}
	}
	switch eventType {
	case "transaction.paid":
		if order.Status != "completed" {
			order.Status = "paid"
		}
	case "transaction.completed":
		order.Status = "completed"
	case "transaction.payment_failed", "transaction.past_due":
		if order.Status != "completed" {
			order.Status = "payment_failed"
		}
	case "transaction.canceled":
		if order.Status != "completed" {
			order.Status = "canceled"
		}
	}
	order.UpdatedAt = time.Now().UnixMilli()
	if err := s.store.SaveBillingOrder(r.Context(), order); err != nil {
		return err
	}
	s.audit(r.Context(), nullString(order.AccountID), "billing.transaction_"+strings.TrimPrefix(eventType, "transaction."), "billing_order", order.ID, map[string]any{"provider_transaction_id": data.ID, "provider_status": data.Status}, requestIP(r))
	return nil
}

func (s *Server) paddleProductCycleForPrice(priceID string) (string, string) {
	if priceID == "" {
		return "", ""
	}
	for _, product := range billing.Catalog() {
		for _, cycle := range []string{billing.CycleMonthly, billing.CycleAnnual} {
			if s.cfg.PaddlePriceIDs()[billing.PriceKey(product.Code, cycle)] == priceID {
				return product.Code, cycle
			}
		}
	}
	return "", ""
}

func subscriptionQuantity(data paddleSubscriptionEvent, priceID string) int64 {
	if len(data.Items) == 0 {
		return 1
	}
	if priceID != "" {
		for _, item := range data.Items {
			if item.Price.ID == priceID && item.Quantity > 0 {
				return item.Quantity
			}
		}
	}
	if data.Items[0].Quantity > 0 {
		return data.Items[0].Quantity
	}
	return 1
}

func (s *Server) processPaddleSubscriptionEvent(r *http.Request, envelope paddleWebhookEnvelope, data paddleSubscriptionEvent) error {
	if data.ID == "" {
		return nil
	}
	existing, existingErr := s.store.GetBillingSubscriptionByProviderID(r.Context(), data.ID)
	if existingErr != nil && !errors.Is(existingErr, store.ErrNotFound) {
		return existingErr
	}
	occurredAt := time.Now().UnixMilli()
	if parsed := parsePaddleMillis(envelope.OccurredAt); parsed.Valid {
		occurredAt = parsed.Int64
	}
	previousStatus := ""
	if existingErr == nil {
		previousStatus = existing.Status
	}
	if existingErr == nil && occurredAt <= existing.LastEventAt {
		return nil
	}
	orderID := customString(data.CustomData, "order_id")
	accountID := customString(data.CustomData, "account_id")
	installationID := customString(data.CustomData, "installation_id")
	productCode := customString(data.CustomData, "product_code")
	billingCycle := customString(data.CustomData, "billing_cycle")

	var order store.BillingOrder
	hasOrder := false
	if orderID != "" {
		var err error
		order, err = s.store.GetBillingOrderByID(r.Context(), orderID)
		if err == nil {
			hasOrder = true
		} else if !errors.Is(err, store.ErrNotFound) {
			return err
		}
	}
	if !hasOrder && data.TransactionID != "" {
		var err error
		order, err = s.store.GetBillingOrderByTransactionID(r.Context(), data.TransactionID)
		if err == nil {
			hasOrder = true
			orderID = order.ID
		} else if !errors.Is(err, store.ErrNotFound) {
			return err
		}
	}
	if hasOrder {
		accountID = order.AccountID
		installationID = order.InstallationID
		productCode = order.ProductCode
		billingCycle = order.BillingCycle
	}
	if existingErr == nil {
		if accountID == "" {
			accountID = existing.AccountID
		}
		if installationID == "" {
			installationID = existing.InstallationID
		}
		if productCode == "" {
			productCode = existing.ProductCode
		}
		if billingCycle == "" {
			billingCycle = existing.BillingCycle
		}
		if orderID == "" && existing.OrderID.Valid {
			orderID = existing.OrderID.String
		}
	}
	priceID := ""
	if len(data.Items) > 0 {
		priceID = data.Items[0].Price.ID
	}
	if priceProduct, priceCycle := s.paddleProductCycleForPrice(priceID); priceProduct != "" {
		productCode = priceProduct
		billingCycle = priceCycle
	}
	product, ok := billing.FindProduct(productCode)
	if !ok || !billing.ValidBillingCycle(billingCycle) || accountID == "" || installationID == "" {
		return nil
	}
	installation, err := s.store.GetInstallationByID(r.Context(), installationID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		return err
	}
	if installation.AccountID != accountID {
		return nil
	}
	quantity := subscriptionQuantity(data, priceID)
	now := time.Now().UnixMilli()
	subscriptionID := ""
	createdAt := occurredAt
	if existingErr == nil {
		subscriptionID = existing.ID
		createdAt = existing.CreatedAt
	} else {
		subscriptionID, err = portalauth.NewID("bsub")
		if err != nil {
			return err
		}
	}
	subscription := store.BillingSubscription{
		ID:                     subscriptionID,
		AccountID:              accountID,
		InstallationID:         installationID,
		Provider:               billing.ProviderPaddle,
		ProviderSubscriptionID: data.ID,
		ProductCode:            product.Code,
		BillingCycle:           billingCycle,
		Quantity:               quantity,
		UnitCapacity:           product.UnitCapacity,
		Capacity:               product.UnitCapacity * quantity,
		Status:                 data.Status,
		CancelAtPeriodEnd:      0,
		LastEventAt:            occurredAt,
		CreatedAt:              createdAt,
		UpdatedAt:              now,
	}
	if orderID != "" {
		subscription.OrderID = sql.NullString{String: orderID, Valid: true}
	}
	if data.CustomerID != "" {
		subscription.ProviderCustomerID = sql.NullString{String: data.CustomerID, Valid: true}
	}
	if data.CurrentBillingPeriod != nil {
		subscription.CurrentPeriodStart = parsePaddleMillis(data.CurrentBillingPeriod.StartsAt)
		subscription.CurrentPeriodEnd = parsePaddleMillis(data.CurrentBillingPeriod.EndsAt)
	}
	if data.ScheduledChange != nil && data.ScheduledChange.Action == "cancel" {
		subscription.CancelAtPeriodEnd = 1
	}
	if data.Status == "canceled" {
		subscription.CancelAtPeriodEnd = 1
	}
	if subscription.CancelAtPeriodEnd == 0 && existingErr == nil && existing.CancelAtPeriodEnd == 1 && occurredAt < existing.UpdatedAt {
		subscription.CancelAtPeriodEnd = 1
	}
	if canceledAt := parsePaddleMillis(data.CanceledAt); canceledAt.Valid {
		subscription.CanceledAt = canceledAt
	} else if data.Status == "canceled" {
		subscription.CanceledAt = sql.NullInt64{Int64: occurredAt, Valid: true}
	}
	if err := s.store.UpsertBillingSubscription(r.Context(), subscription); err != nil {
		return err
	}
	if hasOrder && data.TransactionID != "" {
		if !order.ProviderTransactionID.Valid || order.ProviderTransactionID.String == data.TransactionID {
			order.ProviderTransactionID = sql.NullString{String: data.TransactionID, Valid: true}
			if order.Quantity != quantity {
				if amount, amountErr := billing.AmountCents(product, order.BillingCycle, quantity); amountErr == nil {
					order.Quantity = quantity
					order.AmountCents = amount
				}
			}
			if order.Status == "pending_provider" || order.Status == "checkout_created" || order.Status == "paid" {
				order.Status = "completed"
			}
			order.UpdatedAt = now
			if err := s.store.SaveBillingOrder(r.Context(), order); err != nil {
				return err
			}
		}
	}
	s.audit(r.Context(), nullString(accountID), "billing.subscription_"+strings.TrimPrefix(envelope.EventType, "subscription."), "billing_subscription", subscription.ID, map[string]any{"provider_subscription_id": data.ID, "status": data.Status, "capacity": subscription.Capacity}, requestIP(r))
	activationLikeStatus := data.Status == "active" || data.Status == "trialing"
	alreadyActivationLike := previousStatus == "active" || previousStatus == "trialing"
	firstActivation := (envelope.EventType == "subscription.created" || envelope.EventType == "subscription.activated" || envelope.EventType == "subscription.trialing") && activationLikeStatus && !alreadyActivationLike
	if firstActivation {
		s.notifyBillingSubscriptionEvent(r, accountID, installation, subscription, envelope.EventType)
	} else if envelope.EventType == "subscription.past_due" || envelope.EventType == "subscription.canceled" {
		s.notifyBillingSubscriptionEvent(r, accountID, installation, subscription, envelope.EventType)
	}
	if firstActivation && product.Code == billing.ProductUnlimited {
		s.cancelInstallationSubscriptionsForUnlimited(r, accountID, installation, subscription)
	}
	return nil
}

// cancelInstallationSubscriptionsForUnlimited agenda o cancelamento ao fim do
// período de todas as demais assinaturas canceláveis da mesma instalação quando
// uma assinatura ilimitada é ativada, evitando cobranças recorrentes de pacotes
// que passam a ser redundantes. Falhas individuais são registradas sem abortar
// o processamento do webhook; o cliente pode repetir o cancelamento manualmente.
func (s *Server) cancelInstallationSubscriptionsForUnlimited(r *http.Request, accountID string, installation store.Installation, unlimitedSubscription store.BillingSubscription) {
	if !s.paymentProviderConfigured() {
		return
	}
	subscriptions, err := s.store.ListInstallationBillingSubscriptions(r.Context(), installation.ID)
	if err != nil {
		s.logger.Error("listar assinaturas para cancelamento por ilimitado", "installation_id", installation.ID, "error", err)
		return
	}
	account, accountErr := s.store.GetAccountByID(r.Context(), accountID)
	now := time.Now().UnixMilli()
	for _, other := range subscriptions {
		if other.ID == unlimitedSubscription.ID || other.CancelAtPeriodEnd == 1 || other.Status == "canceled" {
			continue
		}
		if other.Status != "active" && other.Status != "trialing" && other.Status != "past_due" {
			continue
		}
		if err := s.payments.CancelSubscription(r.Context(), other.ProviderSubscriptionID); err != nil {
			s.logger.Error("cancelar assinatura substituída por ilimitado no provedor", "subscription_id", other.ID, "provider_subscription_id", other.ProviderSubscriptionID, "error", err)
			continue
		}
		other.CancelAtPeriodEnd = 1
		other.UpdatedAt = now
		if err := s.store.UpsertBillingSubscription(r.Context(), other); err != nil {
			s.logger.Error("registrar cancelamento local de assinatura substituída", "subscription_id", other.ID, "error", err)
		}
		s.audit(r.Context(), nullString(accountID), "billing.subscription_auto_canceled_unlimited", "billing_subscription", other.ID, map[string]any{"provider_subscription_id": other.ProviderSubscriptionID, "unlimited_subscription_id": unlimitedSubscription.ID}, requestIP(r))
		if accountErr == nil && s.emailSender != nil {
			product, _ := billing.FindProduct(other.ProductCode)
			productName := product.Name
			if productName == "" {
				productName = other.ProductCode
			}
			portalURL := strings.TrimRight(s.cfg.PublicURL, "/") + "/#/conta/assinaturas"
			body := "Olá, " + account.DisplayName + ".\n\nComo a assinatura Ilimitado foi ativada para a instalação \"" + installation.Name + "\", a assinatura " + productName + " (" + billing.BillingCycleLabel(other.BillingCycle) + ") da mesma instalação foi agendada para cancelamento ao fim do período já pago, conforme o aviso apresentado antes da compra. Não haverá novas cobranças dessa assinatura após o período vigente.\n\nA capacidade da instalação passa a ser ilimitada e não depende mais dos pacotes anteriores. Você pode acompanhar o estado em: " + portalURL
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			if err := s.emailSender.Send(ctx, account.Email, "Assinatura substituída pelo plano Ilimitado — Anducore DMC", body); err != nil {
				s.logger.Error("enviar notificação de substituição por ilimitado", "subscription_id", other.ID, "error", err)
			}
			cancel()
		}
	}
}
