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

// Política comercial da Etapa 2 (decisão do mantenedor): upgrades — e
// qualquer aumento de valor recorrente, incluindo aumento de quantidade —
// são cobrados imediatamente com proration do Paddle; downgrades e reduções
// vigoram no fim do ciclo já pago. O Paddle não agenda troca de itens, então
// reduções ficam em campos pending_* locais e um job de manutenção aplica o
// PATCH antes da próxima cobrança (a API bloqueia updates a menos de 30
// minutos da cobrança — a margem usada é de duas horas).

const pendingChangeSafetyMargin = 2 * time.Hour

func subscriptionRecurringAmount(productCode, cycle string, quantity int64) int64 {
	product, ok := billing.FindProduct(productCode)
	if !ok {
		return 0
	}
	amount, err := billing.AmountCents(product, cycle, quantity)
	if err != nil {
		return 0
	}
	return amount
}

func subscriptionPendingChangeResponse(subscription store.BillingSubscription) map[string]any {
	if !subscription.PendingProductCode.Valid {
		return nil
	}
	item := map[string]any{
		"product_code":  subscription.PendingProductCode.String,
		"billing_cycle": subscription.PendingBillingCycle.String,
		"quantity":      subscription.PendingQuantity.Int64,
	}
	if subscription.PendingEffectiveAt.Valid {
		item["effective_at"] = subscription.PendingEffectiveAt.Int64
	}
	return item
}

func (s *Server) ownedBillingSubscription(w http.ResponseWriter, r *http.Request, accountID string) (store.BillingSubscription, bool) {
	subscription, err := s.store.GetBillingSubscriptionByID(r.Context(), chi.URLParam(r, "subscriptionID"))
	if errors.Is(err, store.ErrNotFound) || (err == nil && subscription.AccountID != accountID) {
		writeError(w, http.StatusNotFound, "subscription_not_found", "assinatura não encontrada")
		return store.BillingSubscription{}, false
	}
	if err != nil {
		s.logger.Error("consultar assinatura", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return store.BillingSubscription{}, false
	}
	return subscription, true
}

type changeBillingSubscriptionRequest struct {
	ProductCode  string `json:"product_code"`
	BillingCycle string `json:"billing_cycle"`
	Quantity     int64  `json:"quantity"`
	TOTPCode     string `json:"totp_code"`
}

func (s *Server) handleChangeBillingSubscription(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	if !current.Account.EmailVerifiedAt.Valid {
		writeError(w, http.StatusForbidden, "email_verification_required", "confirme o e-mail da conta antes de alterar assinaturas")
		return
	}
	var request changeBillingSubscriptionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	request.ProductCode = strings.ToLower(strings.TrimSpace(request.ProductCode))
	request.BillingCycle = strings.ToLower(strings.TrimSpace(request.BillingCycle))
	if !current.Account.TotpSecret.Valid || !portalauth.ValidateTOTP(current.Account.TotpSecret.String, request.TOTPCode) {
		writeError(w, http.StatusUnauthorized, "invalid_totp", "código MFA inválido para confirmar a alteração")
		return
	}
	subscription, ok := s.ownedBillingSubscription(w, r, current.Account.ID)
	if !ok {
		return
	}
	if subscription.Status != "active" && subscription.Status != "trialing" {
		writeError(w, http.StatusConflict, "subscription_not_changeable", "só é possível alterar assinaturas ativas ou em avaliação")
		return
	}
	if subscription.CancelAtPeriodEnd == 1 {
		writeError(w, http.StatusConflict, "subscription_canceling", "a assinatura já está com cancelamento agendado para o fim do ciclo")
		return
	}
	if !s.paymentProviderConfigured() {
		writeError(w, http.StatusServiceUnavailable, "billing_unavailable", "a integração de pagamento Paddle não está configurada neste ambiente")
		return
	}

	// Campos omitidos mantêm o valor atual — a mudança precisa diferir em algo.
	newProductCode := subscription.ProductCode
	if request.ProductCode != "" {
		newProductCode = request.ProductCode
	}
	newCycle := subscription.BillingCycle
	if request.BillingCycle != "" {
		newCycle = request.BillingCycle
	}
	newQuantity := subscription.Quantity
	if request.Quantity > 0 {
		newQuantity = request.Quantity
	}
	newProduct, ok := billing.FindProduct(newProductCode)
	if !ok || !billing.ValidBillingCycle(newCycle) {
		writeError(w, http.StatusBadRequest, "invalid_product", "produto ou ciclo de cobrança inválido")
		return
	}
	newAmount, err := billing.AmountCents(newProduct, newCycle, newQuantity)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_quantity", err.Error())
		return
	}
	if newProductCode == subscription.ProductCode && newCycle == subscription.BillingCycle && newQuantity == subscription.Quantity {
		writeError(w, http.StatusBadRequest, "subscription_change_identical", "a assinatura já está na configuração informada")
		return
	}
	newPriceID := s.cfg.PaddlePriceIDs()[billing.PriceKey(newProductCode, newCycle)]
	if newPriceID == "" {
		writeError(w, http.StatusServiceUnavailable, "billing_unavailable", "preço do provedor não configurado para a configuração escolhida")
		return
	}
	now := time.Now().UnixMilli()
	currentAmount := subscriptionRecurringAmount(subscription.ProductCode, subscription.BillingCycle, subscription.Quantity)

	if newAmount > currentAmount {
		// Upgrade/aumento: cobrado imediatamente com proration. O Paddle recusa
		// updates a menos de 30 minutos da próxima cobrança — usa margem local.
		if subscription.CurrentPeriodEnd.Valid && subscription.CurrentPeriodEnd.Int64-now < 30*time.Minute.Milliseconds() {
			writeError(w, http.StatusConflict, "subscription_billing_window", "a próxima cobrança está a menos de 30 minutos; aguarde a renovação para alterar")
			return
		}
		if err := s.payments.UpdateSubscription(r.Context(), subscription.ProviderSubscriptionID, billing.SubscriptionUpdateRequest{
			PriceID:              newPriceID,
			Quantity:             newQuantity,
			ProrationBillingMode: "prorated_immediately",
		}); err != nil {
			s.logger.Error("aplicar upgrade de assinatura no Paddle", "subscription_id", subscription.ID, "error", err)
			writeError(w, http.StatusBadGateway, "subscription_provider_error", "não foi possível aplicar a alteração no provedor de pagamento")
			return
		}
		subscription.ProductCode = newProduct.Code
		subscription.BillingCycle = newCycle
		subscription.Quantity = newQuantity
		subscription.UnitCapacity = newProduct.UnitCapacity
		subscription.Capacity = newProduct.UnitCapacity * newQuantity
		subscription.UpdatedAt = now
		if err := s.store.UpsertBillingSubscription(r.Context(), subscription); err != nil {
			s.logger.Error("registrar upgrade local da assinatura", "subscription_id", subscription.ID, "error", err)
		}
		s.audit(r.Context(), nullString(current.Account.ID), "billing.subscription_change_applied", "billing_subscription", subscription.ID, map[string]any{"provider_subscription_id": subscription.ProviderSubscriptionID, "product_code": newProductCode, "billing_cycle": newCycle, "quantity": newQuantity, "proration": "prorated_immediately"}, requestIP(r))
		if newProduct.Code == billing.ProductUnlimited {
			if installation, instErr := s.store.GetInstallationByID(r.Context(), subscription.InstallationID); instErr == nil {
				s.cancelInstallationSubscriptionsForUnlimited(r.Context(), requestIP(r), current.Account.ID, installation, subscription)
			}
		}
		s.notifySubscriptionChanged(r, current.Account, subscription, true)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "applied": "immediately", "subscription": billingSubscriptionResponse(subscription, now)})
		return
	}

	// Downgrade/redução: vigora ao fim do ciclo já pago, aplicado pelo job de
	// manutenção antes da próxima cobrança.
	if !subscription.CurrentPeriodEnd.Valid {
		writeError(w, http.StatusConflict, "subscription_change_unschedulable", "o período de cobrança atual é desconhecido; tente novamente após a próxima renovação")
		return
	}
	effectiveAt := subscription.CurrentPeriodEnd.Int64 - pendingChangeSafetyMargin.Milliseconds()
	if effectiveAt <= now {
		writeError(w, http.StatusConflict, "subscription_billing_window", "o fim do período já está na janela de cobrança do provedor; tente novamente após a renovação")
		return
	}
	subscription.PendingProductCode = sql.NullString{String: newProductCode, Valid: true}
	subscription.PendingBillingCycle = sql.NullString{String: newCycle, Valid: true}
	subscription.PendingQuantity = sql.NullInt64{Int64: newQuantity, Valid: true}
	subscription.PendingEffectiveAt = sql.NullInt64{Int64: effectiveAt, Valid: true}
	subscription.UpdatedAt = now
	if err := s.store.UpsertBillingSubscription(r.Context(), subscription); err != nil {
		s.logger.Error("agendar mudança de assinatura", "subscription_id", subscription.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.Account.ID), "billing.subscription_change_scheduled", "billing_subscription", subscription.ID, map[string]any{"provider_subscription_id": subscription.ProviderSubscriptionID, "product_code": newProductCode, "billing_cycle": newCycle, "quantity": newQuantity, "effective_at": effectiveAt}, requestIP(r))
	s.notifySubscriptionChanged(r, current.Account, subscription, false)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "applied": "scheduled", "subscription": billingSubscriptionResponse(subscription, now)})
}

type cancelScheduledChangeRequest struct {
	TOTPCode string `json:"totp_code"`
}

func (s *Server) handleCancelScheduledSubscriptionChange(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	var request cancelScheduledChangeRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if !current.Account.TotpSecret.Valid || !portalauth.ValidateTOTP(current.Account.TotpSecret.String, request.TOTPCode) {
		writeError(w, http.StatusUnauthorized, "invalid_totp", "código MFA inválido para confirmar a operação")
		return
	}
	subscription, ok := s.ownedBillingSubscription(w, r, current.Account.ID)
	if !ok {
		return
	}
	if !subscription.PendingEffectiveAt.Valid {
		writeError(w, http.StatusConflict, "no_scheduled_change", "a assinatura não tem mudança agendada")
		return
	}
	subscription.PendingProductCode = sql.NullString{}
	subscription.PendingBillingCycle = sql.NullString{}
	subscription.PendingQuantity = sql.NullInt64{}
	subscription.PendingEffectiveAt = sql.NullInt64{}
	subscription.UpdatedAt = time.Now().UnixMilli()
	if err := s.store.UpsertBillingSubscription(r.Context(), subscription); err != nil {
		s.logger.Error("cancelar mudança agendada", "subscription_id", subscription.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.Account.ID), "billing.subscription_change_canceled", "billing_subscription", subscription.ID, map[string]any{"provider_subscription_id": subscription.ProviderSubscriptionID}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "subscription": billingSubscriptionResponse(subscription, subscription.UpdatedAt)})
}

func (s *Server) notifySubscriptionChanged(r *http.Request, account store.Account, subscription store.BillingSubscription, applied bool) {
	if s.emailSender == nil {
		return
	}
	product, _ := billing.FindProduct(subscription.ProductCode)
	productName := product.Name
	if productName == "" {
		productName = subscription.ProductCode
	}
	if !applied && subscription.PendingProductCode.Valid {
		if pending, ok := billing.FindProduct(subscription.PendingProductCode.String); ok {
			productName = pending.Name
		}
	}
	installation, err := s.store.GetInstallationByID(r.Context(), subscription.InstallationID)
	installationName := subscription.InstallationID
	if err == nil {
		installationName = installation.Name
	}
	cycle := subscription.BillingCycle
	if !applied && subscription.PendingBillingCycle.Valid {
		cycle = subscription.PendingBillingCycle.String
	}
	portalURL := strings.TrimRight(s.cfg.PublicURL, "/") + "/#/conta/assinaturas"
	subject, body := mailSubscriptionChanged(account, productName, mailCycleLabel(cycle, accountLanguage(account)), installationName, portalURL, applied)
	if err := s.emailSender.Send(r.Context(), account.Email, subject, body); err != nil {
		s.logger.Error("enviar notificação de alteração de assinatura", "subscription_id", subscription.ID, "error", err)
	}
}

// accountProviderCustomerIDs devolve os customer IDs Paddle conhecidos da
// conta (uma assinatura ativa/recente já guarda provider_customer_id).
func (s *Server) accountProviderCustomerIDs(r *http.Request, accountID string) []string {
	subscriptions, err := s.store.ListBillingSubscriptions(r.Context(), accountID, 200)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	customers := make([]string, 0, 2)
	for _, subscription := range subscriptions {
		if subscription.ProviderCustomerID.Valid && !seen[subscription.ProviderCustomerID.String] {
			seen[subscription.ProviderCustomerID.String] = true
			customers = append(customers, subscription.ProviderCustomerID.String)
		}
	}
	return customers
}

func (s *Server) handleBillingPayments(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	if !s.paymentProviderConfigured() {
		writeError(w, http.StatusServiceUnavailable, "billing_unavailable", "a integração de pagamento Paddle não está configurada neste ambiente")
		return
	}
	items := make([]map[string]any, 0)
	for _, customerID := range s.accountProviderCustomerIDs(r, current.Account.ID) {
		transactions, err := s.payments.ListTransactions(r.Context(), customerID, 50)
		if err != nil {
			s.logger.Error("listar transações do cliente no Paddle", "customer_id", customerID, "error", err)
			writeError(w, http.StatusBadGateway, "payments_provider_error", "não foi possível consultar o histórico no provedor de pagamento")
			return
		}
		for _, transaction := range transactions {
			if transaction.Status != "completed" && transaction.Status != "billed" && transaction.Status != "paid" {
				continue
			}
			productCode, cycle := s.paddleProductCycleForPrice(transaction.PriceID)
			item := map[string]any{
				"id":              transaction.ID,
				"status":          transaction.Status,
				"total_cents":     transaction.TotalCents,
				"currency":        transaction.Currency,
				"subscription_id": transaction.SubscriptionID,
				"created_at":      transaction.CreatedAt,
			}
			if transaction.BilledAt > 0 {
				item["billed_at"] = transaction.BilledAt
			}
			if transaction.InvoiceNumber != "" {
				item["invoice_number"] = transaction.InvoiceNumber
			}
			if productCode != "" {
				item["product_code"] = productCode
				item["billing_cycle"] = cycle
			}
			items = append(items, item)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"payments": items})
}

func (s *Server) handleBillingPaymentInvoice(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	if !s.paymentProviderConfigured() {
		writeError(w, http.StatusServiceUnavailable, "billing_unavailable", "a integração de pagamento Paddle não está configurada neste ambiente")
		return
	}
	transactionID := chi.URLParam(r, "transactionID")
	transaction, err := s.payments.GetTransaction(r.Context(), transactionID)
	if err != nil {
		s.logger.Error("consultar transação para fatura", "transaction_id", transactionID, "error", err)
		writeError(w, http.StatusBadGateway, "payments_provider_error", "não foi possível consultar a fatura no provedor de pagamento")
		return
	}
	owned := false
	for _, customerID := range s.accountProviderCustomerIDs(r, current.Account.ID) {
		if transaction.CustomerID == customerID {
			owned = true
			break
		}
	}
	if !owned {
		writeError(w, http.StatusNotFound, "payment_not_found", "cobrança não encontrada na conta")
		return
	}
	if transaction.Status != "completed" && transaction.Status != "billed" {
		writeError(w, http.StatusConflict, "invoice_unavailable", "a fatura fiscal só é emitida para cobranças concluídas")
		return
	}
	invoiceURL, err := s.payments.GetTransactionInvoice(r.Context(), transactionID)
	if err != nil {
		s.logger.Error("obter URL de fatura no Paddle", "transaction_id", transactionID, "error", err)
		writeError(w, http.StatusBadGateway, "payments_provider_error", "não foi possível obter a fatura no provedor de pagamento")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invoice_url": invoiceURL})
}
