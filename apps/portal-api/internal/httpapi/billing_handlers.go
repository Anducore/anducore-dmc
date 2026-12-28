package httpapi

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/billing"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
)

func (s *Server) paymentProviderConfigured() bool {
	configured, ok := s.payments.(interface{ Configured() bool })
	return s.payments != nil && ok && configured.Configured()
}

func subscriptionContributesCapacity(subscription store.BillingSubscription, now int64) bool {
	switch subscription.Status {
	case "active", "trialing":
		if subscription.CancelAtPeriodEnd == 1 && subscription.CurrentPeriodEnd.Valid && now > subscription.CurrentPeriodEnd.Int64 {
			return false
		}
		return true
	case "past_due":
		graceStart := subscription.LastEventAt
		if subscription.CurrentPeriodStart.Valid {
			graceStart = subscription.CurrentPeriodStart.Int64
		}
		return now <= graceStart+7*24*time.Hour.Milliseconds()
	default:
		return false
	}
}

// subscriptionCapacityEnd devolve o término comercial conhecido de uma
// assinatura que contribui capacidade: o fim do período pago vigente ou, em
// inadimplência, o fim da tolerância — mesma régua de
// subscriptionContributesCapacity. Retorna 0 quando não há data conhecida.
func subscriptionCapacityEnd(subscription store.BillingSubscription) int64 {
	switch subscription.Status {
	case "active", "trialing":
		if subscription.CurrentPeriodEnd.Valid {
			return subscription.CurrentPeriodEnd.Int64
		}
	case "past_due":
		graceStart := subscription.LastEventAt
		if subscription.CurrentPeriodStart.Valid {
			graceStart = subscription.CurrentPeriodStart.Int64
		}
		return graceStart + 7*24*time.Hour.Milliseconds()
	}
	return 0
}

// installationCapacity devolve a composição de capacidade da instalação e,
// em endsAt, o término comercial mais distante entre assinaturas e concessões
// vigentes — 0 quando não há capacidade comercial com data de término.
func (s *Server) installationCapacity(r *http.Request, installation store.Installation, now time.Time) (int64, int64, int64, bool, int64, error) {
	freeCapacity := int64(0)
	if installation.Plan == "free" {
		freeCapacity = installation.DeviceLimit
		if freeCapacity < 5 {
			freeCapacity = 5
		}
	}
	subscriptions, err := s.store.ListInstallationBillingSubscriptions(r.Context(), installation.ID)
	if err != nil {
		return 0, 0, 0, false, 0, err
	}
	commercialCapacity := int64(0)
	unlimited := false
	endsAt := int64(0)
	nowMillis := now.UnixMilli()
	for _, subscription := range subscriptions {
		if subscriptionContributesCapacity(subscription, nowMillis) {
			commercialCapacity += subscription.Capacity
			if subscription.ProductCode == billing.ProductUnlimited {
				unlimited = true
			}
			if end := subscriptionCapacityEnd(subscription); end > endsAt {
				endsAt = end
			}
		}
	}
	// Concessões promocionais resgatadas entram na mesma capacidade comercial
	// enquanto vigentes — composição explícita no token de licença, sem que o
	// servidor self-hosted precise interpretar regras promocionais.
	grants, err := s.store.ListInstallationPromoGrants(r.Context(), installation.ID, nowMillis)
	if err != nil {
		return 0, 0, 0, false, 0, err
	}
	for _, grant := range grants {
		commercialCapacity += grant.Capacity
		if grant.ProductCode == billing.ProductUnlimited {
			unlimited = true
		}
		if grant.ExpiresAt > endsAt {
			endsAt = grant.ExpiresAt
		}
	}
	totalCapacity := freeCapacity + commercialCapacity
	if unlimited && totalCapacity > billing.UnlimitedUnitCapacity {
		// Com assinatura ilimitada elegível, o total é fixado exatamente na
		// capacidade sentinela: pacotes ainda vigentes não inflam o número e o
		// token permanece estável enquanto eles expiram ao fim do período pago.
		totalCapacity = billing.UnlimitedUnitCapacity
	}
	return freeCapacity, commercialCapacity, totalCapacity, unlimited, endsAt, nil
}

// licensePlanForCapacity resolve o plano dinâmico emitido no token de licença:
// unlimited quando há assinatura ilimitada elegível, commercial quando há
// capacidade paga, e caso contrário a classe de ativação da instalação.
func licensePlanForCapacity(installation store.Installation, paidCapacity int64, unlimited bool) string {
	if unlimited {
		return "unlimited"
	}
	if paidCapacity > 0 {
		return "commercial"
	}
	return installation.Plan
}

func (s *Server) billingCheckoutConfigured() bool {
	webhookSecret, err := s.cfg.PaddleWebhookSecretValue()
	return s.paymentProviderConfigured() && strings.TrimSpace(s.cfg.PaddleClientToken) != "" && err == nil && webhookSecret != ""
}

func (s *Server) handleBillingCheckoutConfig(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"provider":                    billing.ProviderPaddle,
		"provider_environment":        s.cfg.PaddleEnvironment,
		"checkout_available":          s.billingCheckoutConfigured(),
		"checkout_unavailable_reason": map[bool]string{true: "", false: "integração Paddle não configurada neste ambiente"}[s.billingCheckoutConfigured()],
		"paddle_client_token":         s.cfg.PaddleClientToken,
	})
}

func (s *Server) handleBillingCatalog(w http.ResponseWriter, r *http.Request) {
	available := s.billingCheckoutConfigured()
	products := make([]map[string]any, 0)
	for _, product := range billing.Catalog() {
		monthly, _ := billing.AmountCents(product, billing.CycleMonthly, 1)
		annual, _ := billing.AmountCents(product, billing.CycleAnnual, 1)
		products = append(products, map[string]any{
			"code":                                product.Code,
			"name":                                product.Name,
			"description":                         product.Description,
			"unit_capacity":                       product.UnitCapacity,
			"max_quantity":                        product.MaxQuantity,
			"currency":                            "USD",
			"monthly_amount_cents":                monthly,
			"annual_amount_cents":                 annual,
			"annual_discount_notes":               "valor anual equivalente a doze meses com 20% de desconto",
			"unlimited":                           product.Code == billing.ProductUnlimited,
			"replaces_installation_subscriptions": billing.ReplacesInstallationSubscriptions(product),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"currency":                    "USD",
		"products":                    products,
		"provider":                    billing.ProviderPaddle,
		"provider_environment":        s.cfg.PaddleEnvironment,
		"checkout_available":          available,
		"checkout_unavailable_reason": map[bool]string{true: "", false: "integração Paddle não configurada neste ambiente"}[available],
	})
}

func billingOrderResponse(order store.BillingOrder) map[string]any {
	item := map[string]any{
		"id":              order.ID,
		"installation_id": order.InstallationID,
		"product_code":    order.ProductCode,
		"billing_cycle":   order.BillingCycle,
		"quantity":        order.Quantity,
		"unit_capacity":   order.UnitCapacity,
		"capacity":        order.Quantity * order.UnitCapacity,
		"amount_cents":    order.AmountCents,
		"currency":        order.Currency,
		"status":          order.Status,
		"provider":        order.Provider,
		"created_at":      order.CreatedAt,
		"updated_at":      order.UpdatedAt,
	}
	if order.ProviderTransactionID.Valid {
		item["provider_transaction_id"] = order.ProviderTransactionID.String
	}
	if order.CheckoutURL.Valid {
		item["checkout_url"] = order.CheckoutURL.String
	}
	return item
}

func billingSubscriptionResponse(subscription store.BillingSubscription, now int64) map[string]any {
	item := map[string]any{
		"id":                   subscription.ID,
		"installation_id":      subscription.InstallationID,
		"product_code":         subscription.ProductCode,
		"billing_cycle":        subscription.BillingCycle,
		"quantity":             subscription.Quantity,
		"unit_capacity":        subscription.UnitCapacity,
		"capacity":             subscription.Capacity,
		"status":               subscription.Status,
		"provider":             subscription.Provider,
		"cancel_at_period_end": subscription.CancelAtPeriodEnd == 1,
		"contributes_capacity": subscriptionContributesCapacity(subscription, now),
		"created_at":           subscription.CreatedAt,
		"updated_at":           subscription.UpdatedAt,
	}
	if subscription.OrderID.Valid {
		item["order_id"] = subscription.OrderID.String
	}
	if subscription.ProviderSubscriptionID != "" {
		item["provider_subscription_id"] = subscription.ProviderSubscriptionID
	}
	if subscription.CurrentPeriodStart.Valid {
		item["current_period_start"] = subscription.CurrentPeriodStart.Int64
	}
	if subscription.CurrentPeriodEnd.Valid {
		item["current_period_end"] = subscription.CurrentPeriodEnd.Int64
	}
	if subscription.CanceledAt.Valid {
		item["canceled_at"] = subscription.CanceledAt.Int64
	}
	if pending := subscriptionPendingChangeResponse(subscription); pending != nil {
		item["pending_change"] = pending
	}
	return item
}

func (s *Server) handleBillingOverview(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	now := time.Now()
	installations, err := s.store.ListInstallations(r.Context(), current.Account.ID, 100)
	if err != nil {
		s.logger.Error("listar instalações para visão de billing", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	installationItems := make([]map[string]any, 0, len(installations))
	for _, installation := range installations {
		freeCapacity, commercialCapacity, totalCapacity, unlimited, _, err := s.installationCapacity(r, installation, now)
		if err != nil {
			s.logger.Error("calcular capacidade da instalação", "installation_id", installation.ID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
		installationItems = append(installationItems, map[string]any{
			"id":                  installation.ID,
			"name":                installation.Name,
			"status":              installation.Status,
			"plan":                licensePlanForCapacity(installation, commercialCapacity, unlimited),
			"free_capacity":       freeCapacity,
			"commercial_capacity": commercialCapacity,
			"total_capacity":      totalCapacity,
			"unlimited":           unlimited,
		})
	}
	subscriptions, err := s.store.ListBillingSubscriptions(r.Context(), current.Account.ID, 100)
	if err != nil {
		s.logger.Error("listar assinaturas de billing", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	subscriptionItems := make([]map[string]any, 0, len(subscriptions))
	for _, subscription := range subscriptions {
		subscriptionItems = append(subscriptionItems, billingSubscriptionResponse(subscription, now.UnixMilli()))
	}
	orders, err := s.store.ListBillingOrders(r.Context(), current.Account.ID, 20)
	if err != nil {
		s.logger.Error("listar pedidos de billing", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	orderItems := make([]map[string]any, 0, len(orders))
	for _, order := range orders {
		orderItems = append(orderItems, billingOrderResponse(order))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"installations": installationItems,
		"subscriptions": subscriptionItems,
		"orders":        orderItems,
	})
}

type createBillingCheckoutRequest struct {
	InstallationID string `json:"installation_id"`
	ProductCode    string `json:"product_code"`
	BillingCycle   string `json:"billing_cycle"`
	Quantity       int64  `json:"quantity"`
}

func (s *Server) handleCreateBillingCheckout(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	if !current.Account.EmailVerifiedAt.Valid {
		writeError(w, http.StatusForbidden, "email_verification_required", "confirme o e-mail da conta antes de comprar capacidade")
		return
	}
	var request createBillingCheckoutRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	request.InstallationID = strings.TrimSpace(request.InstallationID)
	request.ProductCode = strings.TrimSpace(request.ProductCode)
	request.BillingCycle = strings.TrimSpace(request.BillingCycle)
	product, ok := billing.FindProduct(request.ProductCode)
	if !ok || !billing.ValidBillingCycle(request.BillingCycle) {
		writeError(w, http.StatusBadRequest, "invalid_product", "produto ou ciclo de cobrança inválido")
		return
	}
	amount, err := billing.AmountCents(product, request.BillingCycle, request.Quantity)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_quantity", err.Error())
		return
	}
	if !s.billingCheckoutConfigured() {
		writeError(w, http.StatusServiceUnavailable, "billing_unavailable", "a integração de pagamento Paddle não está configurada neste ambiente")
		return
	}
	installation, err := s.store.GetInstallationByID(r.Context(), request.InstallationID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && installation.AccountID != current.Account.ID) {
		writeError(w, http.StatusNotFound, "installation_not_found", "instalação não encontrada")
		return
	}
	if err != nil {
		s.logger.Error("consultar instalação para checkout", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if installation.Status != "active" || installation.RevokedAt.Valid {
		writeError(w, http.StatusConflict, "installation_not_active", "a instalação precisa estar ativa para receber capacidade adicional")
		return
	}
	orderID, err := portalauth.NewID("bor")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	now := time.Now().UnixMilli()
	order := store.BillingOrder{
		ID:             orderID,
		AccountID:      current.Account.ID,
		InstallationID: installation.ID,
		ProductCode:    product.Code,
		BillingCycle:   request.BillingCycle,
		Quantity:       request.Quantity,
		UnitCapacity:   product.UnitCapacity,
		AmountCents:    amount,
		Currency:       "USD",
		Status:         "pending_provider",
		Provider:       billing.ProviderPaddle,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.store.CreateBillingOrder(r.Context(), order); err != nil {
		s.logger.Error("criar pedido de billing", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	checkout, err := s.payments.CreateCheckout(r.Context(), billing.CheckoutRequest{
		OrderID:        order.ID,
		CheckoutURL:    s.cfg.PaddleCheckoutPageURL(),
		AccountID:      current.Account.ID,
		InstallationID: installation.ID,
		ProductCode:    product.Code,
		BillingCycle:   request.BillingCycle,
		Quantity:       request.Quantity,
	})
	now = time.Now().UnixMilli()
	order.UpdatedAt = now
	if err != nil {
		order.Status = "checkout_failed"
		_ = s.store.SaveBillingOrder(r.Context(), order)
		s.logger.Error("criar checkout Paddle", "order_id", order.ID, "error", err)
		writeError(w, http.StatusBadGateway, "checkout_provider_error", "não foi possível iniciar o checkout no provedor de pagamento")
		return
	}
	order.Status = "checkout_created"
	order.ProviderTransactionID = sql.NullString{String: checkout.TransactionID, Valid: checkout.TransactionID != ""}
	order.CheckoutURL = sql.NullString{String: checkout.CheckoutURL, Valid: checkout.CheckoutURL != ""}
	if err := s.store.SaveBillingOrder(r.Context(), order); err != nil {
		s.logger.Error("atualizar pedido com checkout", "order_id", order.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.Account.ID), "billing.checkout_created", "billing_order", order.ID, map[string]any{"installation_id": installation.ID, "product_code": product.Code, "billing_cycle": request.BillingCycle, "quantity": request.Quantity, "amount_cents": amount}, requestIP(r))
	writeJSON(w, http.StatusCreated, map[string]any{
		"order":        billingOrderResponse(order),
		"checkout_url": checkout.CheckoutURL,
	})
}

type cancelBillingSubscriptionRequest struct {
	TOTPCode string `json:"totp_code"`
}

func (s *Server) handleCancelBillingSubscription(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	if !current.Account.EmailVerifiedAt.Valid {
		writeError(w, http.StatusForbidden, "email_verification_required", "confirme o e-mail da conta antes de alterar assinaturas")
		return
	}
	var request cancelBillingSubscriptionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if !current.Account.TotpSecret.Valid || !portalauth.ValidateTOTP(current.Account.TotpSecret.String, request.TOTPCode) {
		writeError(w, http.StatusUnauthorized, "invalid_totp", "código MFA inválido para confirmar o cancelamento")
		return
	}
	subscription, err := s.store.GetBillingSubscriptionByID(r.Context(), chi.URLParam(r, "subscriptionID"))
	if errors.Is(err, store.ErrNotFound) || (err == nil && subscription.AccountID != current.Account.ID) {
		writeError(w, http.StatusNotFound, "subscription_not_found", "assinatura não encontrada")
		return
	}
	if err != nil {
		s.logger.Error("consultar assinatura para cancelamento", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if subscription.CancelAtPeriodEnd == 1 || subscription.Status == "canceled" {
		writeError(w, http.StatusConflict, "subscription_already_canceled", "a assinatura já está cancelada ou com cancelamento agendado")
		return
	}
	if subscription.Status != "active" && subscription.Status != "trialing" && subscription.Status != "past_due" {
		writeError(w, http.StatusConflict, "subscription_not_cancelable", "a assinatura não está em estado cancelável")
		return
	}
	if !s.paymentProviderConfigured() {
		writeError(w, http.StatusServiceUnavailable, "billing_unavailable", "a integração de pagamento Paddle não está configurada neste ambiente")
		return
	}
	if err := s.payments.CancelSubscription(r.Context(), subscription.ProviderSubscriptionID); err != nil {
		s.logger.Error("cancelar assinatura no Paddle", "subscription_id", subscription.ID, "error", err)
		writeError(w, http.StatusBadGateway, "subscription_provider_error", "não foi possível cancelar a assinatura no provedor de pagamento")
		return
	}
	now := time.Now().UnixMilli()
	subscription.CancelAtPeriodEnd = 1
	subscription.UpdatedAt = now
	if err := s.store.UpsertBillingSubscription(r.Context(), subscription); err != nil {
		s.logger.Error("registrar cancelamento local da assinatura", "subscription_id", subscription.ID, "error", err)
	}
	s.audit(r.Context(), nullString(current.Account.ID), "billing.subscription_cancel_requested", "billing_subscription", subscription.ID, map[string]any{"provider_subscription_id": subscription.ProviderSubscriptionID}, requestIP(r))
	subject, body := mailSubscriptionCancelRequested(current.Account, subscription.ID)
	if err := s.emailSender.Send(r.Context(), current.Account.Email, subject, body); err != nil {
		s.logger.Error("enviar notificação de cancelamento de assinatura", "subscription_id", subscription.ID, "error", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"subscription": billingSubscriptionResponse(subscription, now),
	})
}
