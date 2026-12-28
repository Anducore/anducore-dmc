package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/billing"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/config"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
	"github.com/superard/anducore-dmc/packages/licensing"
)

type fakePaymentProvider struct {
	checkoutRequest billing.CheckoutRequest
	canceled        []string
	updates         []updateCall
	updateErr       error
	transactions    []billing.PaymentTransaction
	invoiceURL      string
}

type updateCall struct {
	subscriptionID string
	request        billing.SubscriptionUpdateRequest
}

func (f *fakePaymentProvider) Configured() bool { return true }

func (f *fakePaymentProvider) CreateCheckout(_ context.Context, request billing.CheckoutRequest) (billing.CheckoutResult, error) {
	f.checkoutRequest = request
	return billing.CheckoutResult{TransactionID: "txn_test_1", CheckoutURL: "https://checkout.example.test/pay"}, nil
}

func (f *fakePaymentProvider) CancelSubscription(_ context.Context, providerSubscriptionID string) error {
	f.canceled = append(f.canceled, providerSubscriptionID)
	return nil
}

func (f *fakePaymentProvider) UpdateSubscription(_ context.Context, providerSubscriptionID string, request billing.SubscriptionUpdateRequest) error {
	if f.updateErr != nil {
		return f.updateErr
	}
	f.updates = append(f.updates, updateCall{subscriptionID: providerSubscriptionID, request: request})
	return nil
}

func (f *fakePaymentProvider) ListTransactions(_ context.Context, _ string, _ int) ([]billing.PaymentTransaction, error) {
	return f.transactions, nil
}

func (f *fakePaymentProvider) GetTransaction(_ context.Context, transactionID string) (billing.PaymentTransaction, error) {
	for _, transaction := range f.transactions {
		if transaction.ID == transactionID {
			return transaction, nil
		}
	}
	return billing.PaymentTransaction{}, errors.New("transação não encontrada")
}

func (f *fakePaymentProvider) GetTransactionInvoice(_ context.Context, _ string) (string, error) {
	if f.invoiceURL == "" {
		return "", errors.New("fatura indisponível")
	}
	return f.invoiceURL, nil
}

func newBillingTestServer(t *testing.T) (*Server, ed25519.PublicKey, *captureEmailSender) {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gerar chave de teste: %v", err)
	}
	cfg := config.Default()
	cfg.Environment = "test"
	cfg.PaddleWebhookSecret = "pdl_ntfset_test_secret"
	cfg.PaddleClientToken = "test_client_token"
	cfg.PaddlePricePack10Annual = "pri_pack10_annual"
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	sender := &captureEmailSender{}
	server := NewServer(cfg, logger, store.NewMemory(), privateKey, publicKey, "test-version", sender)
	return server, publicKey, sender
}

func paddleSignatureHeader(secret string, body []byte) string {
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte{':'})
	mac.Write(body)
	return "ts=" + timestamp + ";h1=" + hex.EncodeToString(mac.Sum(nil))
}

func createCheckoutOrder(t *testing.T, handler http.Handler, cookie *http.Cookie, installationID string) map[string]any {
	t.Helper()
	payload := []byte(`{"installation_id":"` + installationID + `","product_code":"pack10","billing_cycle":"annual","quantity":1}`)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/billing/checkouts", payload, cookie, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar checkout status=%d body=%s", response.Code, response.Body.String())
	}
	decoded := portalDecode(t, response)
	order, ok := decoded["order"].(map[string]any)
	if !ok {
		t.Fatalf("pedido ausente na resposta: %#v", decoded)
	}
	return order
}

func subscriptionCreatedWebhookBody(t *testing.T, orderID, accountID, installationID string) []byte {
	t.Helper()
	now := time.Now().UTC().Add(-2 * time.Second)
	payload := map[string]any{
		"event_id":        "evt_test_subscription_created",
		"event_type":      "subscription.created",
		"occurred_at":     now.Format(time.RFC3339Nano),
		"notification_id": "ntf_test_1",
		"data": map[string]any{
			"id":             "sub_test_1",
			"status":         "active",
			"customer_id":    "ctm_test_1",
			"transaction_id": "txn_test_1",
			"custom_data": map[string]string{
				"order_id":        orderID,
				"account_id":      accountID,
				"installation_id": installationID,
				"product_code":    "pack10",
				"billing_cycle":   "annual",
			},
			"items": []map[string]any{{
				"quantity": 1,
				"price":    map[string]string{"id": "pri_pack10_annual"},
			}},
			"current_billing_period": map[string]string{
				"starts_at": now.Format(time.RFC3339Nano),
				"ends_at":   now.AddDate(1, 0, 0).Format(time.RFC3339Nano),
			},
		},
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("serializar webhook: %v", err)
	}
	return encoded
}

func TestBillingCatalogRequiresSessionAndReportsCatalog(t *testing.T) {
	server, _, sender := newBillingTestServer(t)
	handler := server.Handler()
	response := portalJSONRequest(t, handler, http.MethodGet, "/api/v1/billing/catalog", nil, nil, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("catálogo sem sessão status=%d", response.Code)
	}
	cookie := createVerifiedAccount(t, handler, sender)
	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/billing/catalog", nil, cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("catálogo status=%d body=%s", response.Code, response.Body.String())
	}
	decoded := portalDecode(t, response)
	products, ok := decoded["products"].([]any)
	if !ok || len(products) != 5 {
		t.Fatalf("produtos inesperados: %#v", decoded)
	}
	var unlimitedProduct map[string]any
	for _, item := range products {
		product, _ := item.(map[string]any)
		if product["code"] == "unlimited" {
			unlimitedProduct = product
		}
	}
	if unlimitedProduct == nil || unlimitedProduct["unlimited"] != true || unlimitedProduct["replaces_installation_subscriptions"] != true || unlimitedProduct["max_quantity"] != float64(1) {
		t.Fatalf("produto ilimitado inesperado: %#v", unlimitedProduct)
	}
	if decoded["currency"] != "USD" || decoded["checkout_available"] != false {
		t.Fatalf("metadados do catálogo inesperados: %#v", decoded)
	}
}

func TestBillingCheckoutWebhookAndLicenseCapacityFlow(t *testing.T) {
	server, portalPublicKey, sender := newBillingTestServer(t)
	provider := &fakePaymentProvider{}
	server.payments = provider
	handler := server.Handler()
	cookie, totpSecret := createVerifiedAccountWithSecret(t, handler, sender)
	activationCode := createPortalActivationCode(t, handler, cookie)
	activationResponse := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/installations/activate", activationRequestBody(t, activationCode, "Servidor Capacidade"), nil, nil)
	if activationResponse.Code != http.StatusCreated {
		t.Fatalf("ativar instalação status=%d body=%s", activationResponse.Code, activationResponse.Body.String())
	}
	activation := portalDecode(t, activationResponse)
	installationID, _ := activation["installation_id"].(string)
	credential, _ := activation["installation_credential"].(string)
	licenseInfo, _ := activation["license"].(map[string]any)
	accountID, _ := licenseInfo["account_id"].(string)
	if installationID == "" || credential == "" || accountID == "" {
		t.Fatalf("ativação incompleta: %#v", activation)
	}

	order := createCheckoutOrder(t, handler, cookie, installationID)
	orderID, _ := order["id"].(string)
	if orderID == "" || order["status"] != "checkout_created" || order["amount_cents"] != float64(8640) || order["capacity"] != float64(10) {
		t.Fatalf("pedido de checkout inesperado: %#v", order)
	}
	if provider.checkoutRequest.OrderID != orderID || provider.checkoutRequest.InstallationID != installationID || provider.checkoutRequest.ProductCode != billing.ProductPack10 {
		t.Fatalf("requisição ao provedor inesperada: %#v", provider.checkoutRequest)
	}

	webhookBody := subscriptionCreatedWebhookBody(t, orderID, accountID, installationID)
	headers := map[string]string{"Paddle-Signature": paddleSignatureHeader("pdl_ntfset_test_secret", webhookBody)}
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/billing/webhooks/paddle", webhookBody, nil, headers)
	if response.Code != http.StatusOK {
		t.Fatalf("webhook subscription.created status=%d body=%s", response.Code, response.Body.String())
	}

	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/licenses/renew", []byte(`{"server_version":"0.1.27"}`), nil, map[string]string{"Authorization": "Bearer " + credential})
	if response.Code != http.StatusOK {
		t.Fatalf("renovar licença após assinatura status=%d body=%s", response.Code, response.Body.String())
	}
	renewal := portalDecode(t, response)
	claims, err := licensing.Verify(renewal["license_token"].(string), portalPublicKey, time.Now(), licensing.Audience)
	if err != nil {
		t.Fatalf("verificar token renovado: %v", err)
	}
	if claims.DeviceLimit != 15 {
		t.Fatalf("capacidade licenciada=%d, esperada 15", claims.DeviceLimit)
	}
	if claims.SubscriptionEndsAt < time.Now().Add(360*24*time.Hour).Unix() {
		t.Fatalf("subscription_ends_at=%d, esperado próximo de um ano", claims.SubscriptionEndsAt)
	}

	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/billing/webhooks/paddle", webhookBody, nil, headers)
	if response.Code != http.StatusOK || portalDecode(t, response)["duplicate"] != true {
		t.Fatalf("webhook duplicado status=%d body=%s", response.Code, response.Body.String())
	}
	purchaseEmailFound := false
	for _, message := range sender.messages {
		if message.Subject == "Assinatura ativada — Anducore DMC" {
			purchaseEmailFound = true
			break
		}
	}
	if !purchaseEmailFound {
		t.Fatalf("e-mail de ativação de assinatura não registrado: %#v", sender.messages)
	}

	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/billing/overview", nil, cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("overview billing status=%d body=%s", response.Code, response.Body.String())
	}
	overview := portalDecode(t, response)
	installations, _ := overview["installations"].([]any)
	if len(installations) != 1 {
		t.Fatalf("instalações no overview inesperadas: %#v", overview)
	}
	installation := installations[0].(map[string]any)
	if installation["free_capacity"] != float64(5) || installation["commercial_capacity"] != float64(10) || installation["total_capacity"] != float64(15) {
		t.Fatalf("capacidades no overview inesperadas: %#v", installation)
	}
	subscriptions, _ := overview["subscriptions"].([]any)
	if len(subscriptions) != 1 {
		t.Fatalf("assinaturas no overview inesperadas: %#v", overview)
	}
	subscription := subscriptions[0].(map[string]any)
	if subscription["provider_subscription_id"] != "sub_test_1" || subscription["capacity"] != float64(10) || subscription["contributes_capacity"] != true {
		t.Fatalf("assinatura no overview inesperada: %#v", subscription)
	}

	var pastDuePayload map[string]any
	if err := json.Unmarshal(webhookBody, &pastDuePayload); err != nil {
		t.Fatalf("decodificar webhook base: %v", err)
	}
	pastDuePayload["event_id"] = "evt_test_subscription_past_due"
	pastDuePayload["event_type"] = "subscription.past_due"
	pastDuePayload["occurred_at"] = time.Now().UTC().Format(time.RFC3339Nano)
	pastDueData := pastDuePayload["data"].(map[string]any)
	pastDueData["status"] = "past_due"
	pastDueData["current_billing_period"] = map[string]string{
		"starts_at": time.Now().Add(-8 * 24 * time.Hour).UTC().Format(time.RFC3339Nano),
		"ends_at":   time.Now().Add(23 * 24 * time.Hour).UTC().Format(time.RFC3339Nano),
	}
	pastDueBody, err := json.Marshal(pastDuePayload)
	if err != nil {
		t.Fatalf("serializar webhook past_due: %v", err)
	}
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/billing/webhooks/paddle", pastDueBody, nil, map[string]string{"Paddle-Signature": paddleSignatureHeader("pdl_ntfset_test_secret", pastDueBody)})
	if response.Code != http.StatusOK {
		t.Fatalf("webhook past_due status=%d body=%s", response.Code, response.Body.String())
	}
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/licenses/renew", []byte(`{"server_version":"0.1.28"}`), nil, map[string]string{"Authorization": "Bearer " + credential})
	if response.Code != http.StatusOK {
		t.Fatalf("renovar licença após tolerância status=%d body=%s", response.Code, response.Body.String())
	}
	claims, err = licensing.Verify(portalDecode(t, response)["license_token"].(string), portalPublicKey, time.Now(), licensing.Audience)
	if err != nil {
		t.Fatalf("verificar token após tolerância: %v", err)
	}
	if claims.DeviceLimit != 5 {
		t.Fatalf("capacidade após tolerância=%d, esperada 5", claims.DeviceLimit)
	}
	if claims.SubscriptionEndsAt != 0 {
		t.Fatalf("subscription_ends_at=%d após tolerância expirada, esperado ausente", claims.SubscriptionEndsAt)
	}
	failureEmailFound := false
	for _, message := range sender.messages {
		if message.Subject == "Falha no pagamento da assinatura — Anducore DMC" {
			failureEmailFound = true
			break
		}
	}
	if !failureEmailFound {
		t.Fatalf("e-mail de falha de pagamento não registrado: %#v", sender.messages)
	}

	code, err := totp.GenerateCode(totpSecret, time.Now())
	if err != nil {
		t.Fatalf("gerar TOTP: %v", err)
	}
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/billing/subscriptions/"+subscription["id"].(string)+"/cancel", []byte(`{"totp_code":"`+code+`"}`), cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("cancelar assinatura status=%d body=%s", response.Code, response.Body.String())
	}
	if len(provider.canceled) != 1 || provider.canceled[0] != "sub_test_1" {
		t.Fatalf("cancelamento enviado ao provedor inesperado: %#v", provider.canceled)
	}
	if got := portalDecode(t, response)["subscription"].(map[string]any)["cancel_at_period_end"]; got != true {
		t.Fatalf("cancelamento local inesperado: %#v", got)
	}
}

func TestBillingTransactionWebhookReconcilesCheckoutQuantity(t *testing.T) {
	server, _, sender := newBillingTestServer(t)
	provider := &fakePaymentProvider{}
	server.payments = provider
	handler := server.Handler()
	cookie := createVerifiedAccount(t, handler, sender)
	activationCode := createPortalActivationCode(t, handler, cookie)
	activationResponse := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/installations/activate", activationRequestBody(t, activationCode, "Servidor Quantidade"), nil, nil)
	activation := portalDecode(t, activationResponse)
	installationID, _ := activation["installation_id"].(string)
	order := createCheckoutOrder(t, handler, cookie, installationID)
	orderID, _ := order["id"].(string)

	payload := map[string]any{
		"event_id":    "evt_test_transaction_completed",
		"event_type":  "transaction.completed",
		"occurred_at": time.Now().UTC().Format(time.RFC3339Nano),
		"data": map[string]any{
			"id":     "txn_test_1",
			"status": "completed",
			"custom_data": map[string]string{
				"order_id": orderID,
			},
			"items": []map[string]any{{
				"quantity": 2,
				"price":    map[string]string{"id": "pri_pack10_annual"},
			}},
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("serializar transaction.completed: %v", err)
	}
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/billing/webhooks/paddle", body, nil, map[string]string{"Paddle-Signature": paddleSignatureHeader("pdl_ntfset_test_secret", body)})
	if response.Code != http.StatusOK {
		t.Fatalf("webhook transaction.completed status=%d body=%s", response.Code, response.Body.String())
	}
	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/billing/overview", nil, cookie, nil)
	overview := portalDecode(t, response)
	orders, _ := overview["orders"].([]any)
	if len(orders) != 1 {
		t.Fatalf("pedidos inesperados: %#v", overview)
	}
	updated := orders[0].(map[string]any)
	if updated["quantity"] != float64(2) || updated["amount_cents"] != float64(17280) || updated["capacity"] != float64(20) || updated["status"] != "completed" {
		t.Fatalf("pedido não reconciliado com quantidade real: %#v", updated)
	}
}

func TestPaddleWebhookRejectsInvalidSignature(t *testing.T) {
	server, _, _ := newBillingTestServer(t)
	handler := server.Handler()
	body := []byte(`{"event_id":"evt_bad","event_type":"subscription.created","data":{}}`)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/billing/webhooks/paddle", body, nil, map[string]string{"Paddle-Signature": "ts=1;h1=00"})
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("assinatura inválida status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestPastDueSubscriptionCapacityGrace(t *testing.T) {
	now := time.Now().UnixMilli()
	subscription := store.BillingSubscription{
		Status:             "past_due",
		Capacity:           10,
		LastEventAt:        now,
		CurrentPeriodStart: sql.NullInt64{Int64: now - 6*24*time.Hour.Milliseconds(), Valid: true},
	}
	if !subscriptionContributesCapacity(subscription, now) {
		t.Fatal("assinatura past_due dentro da tolerância deve contribuir capacidade")
	}
	if subscriptionContributesCapacity(subscription, now+2*24*time.Hour.Milliseconds()) {
		t.Fatal("assinatura past_due após sete dias de tolerância não deve contribuir capacidade")
	}
}

func TestScheduledCancellationStopsCapacityAfterPaidPeriod(t *testing.T) {
	now := time.Now().UnixMilli()
	subscription := store.BillingSubscription{
		Status:            "active",
		Capacity:          10,
		CancelAtPeriodEnd: 1,
		CurrentPeriodEnd:  sql.NullInt64{Int64: now + time.Hour.Milliseconds(), Valid: true},
	}
	if !subscriptionContributesCapacity(subscription, now) {
		t.Fatal("assinatura com cancelamento agendado deve contribuir até o fim do período pago")
	}
	if subscriptionContributesCapacity(subscription, now+2*time.Hour.Milliseconds()) {
		t.Fatal("assinatura cancelada ao fim do ciclo não deve contribuir após o período pago")
	}
}

func TestBillingSubscriptionIgnoresOutOfOrderWebhook(t *testing.T) {
	server, _, sender := newBillingTestServer(t)
	provider := &fakePaymentProvider{}
	server.payments = provider
	handler := server.Handler()
	cookie := createVerifiedAccount(t, handler, sender)
	activationCode := createPortalActivationCode(t, handler, cookie)
	activationResponse := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/installations/activate", activationRequestBody(t, activationCode, "Servidor Ordem"), nil, nil)
	activation := portalDecode(t, activationResponse)
	installationID, _ := activation["installation_id"].(string)
	licenseInfo, _ := activation["license"].(map[string]any)
	accountID, _ := licenseInfo["account_id"].(string)
	order := createCheckoutOrder(t, handler, cookie, installationID)
	orderID, _ := order["id"].(string)

	createdBody := subscriptionCreatedWebhookBody(t, orderID, accountID, installationID)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/billing/webhooks/paddle", createdBody, nil, map[string]string{"Paddle-Signature": paddleSignatureHeader("pdl_ntfset_test_secret", createdBody)})
	if response.Code != http.StatusOK {
		t.Fatalf("webhook inicial status=%d body=%s", response.Code, response.Body.String())
	}

	var stalePayload map[string]any
	if err := json.Unmarshal(createdBody, &stalePayload); err != nil {
		t.Fatalf("decodificar webhook criado: %v", err)
	}
	stalePayload["event_id"] = "evt_test_stale_canceled"
	stalePayload["event_type"] = "subscription.canceled"
	stalePayload["occurred_at"] = time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)
	staleData := stalePayload["data"].(map[string]any)
	staleData["status"] = "canceled"
	staleData["canceled_at"] = time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)
	staleBody, err := json.Marshal(stalePayload)
	if err != nil {
		t.Fatalf("serializar webhook antigo: %v", err)
	}
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/billing/webhooks/paddle", staleBody, nil, map[string]string{"Paddle-Signature": paddleSignatureHeader("pdl_ntfset_test_secret", staleBody)})
	if response.Code != http.StatusOK {
		t.Fatalf("webhook antigo status=%d body=%s", response.Code, response.Body.String())
	}

	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/billing/overview", nil, cookie, nil)
	overview := portalDecode(t, response)
	subscriptions, _ := overview["subscriptions"].([]any)
	if len(subscriptions) != 1 {
		t.Fatalf("assinaturas inesperadas: %#v", overview)
	}
	subscription := subscriptions[0].(map[string]any)
	if subscription["status"] != "active" || subscription["contributes_capacity"] != true {
		t.Fatalf("webhook fora de ordem alterou assinatura: %#v", subscription)
	}
	for _, message := range sender.messages {
		if message.Subject == "Assinatura encerrada — Anducore DMC" {
			t.Fatalf("webhook fora de ordem gerou notificação indevida: %#v", message)
		}
	}
}

func TestUnlimitedSubscriptionReplacesOthersAndSetsDynamicPlan(t *testing.T) {
	server, portalPublicKey, sender := newBillingTestServer(t)
	server.cfg.PaddlePriceUnlimitedMonthly = "pri_unlimited_monthly"
	provider := &fakePaymentProvider{}
	server.payments = provider
	handler := server.Handler()
	cookie, _ := createVerifiedAccountWithSecret(t, handler, sender)
	activationCode := createPortalActivationCode(t, handler, cookie)
	activationResponse := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/installations/activate", activationRequestBody(t, activationCode, "Servidor Ilimitado"), nil, nil)
	if activationResponse.Code != http.StatusCreated {
		t.Fatalf("ativar instalação status=%d body=%s", activationResponse.Code, activationResponse.Body.String())
	}
	activation := portalDecode(t, activationResponse)
	installationID, _ := activation["installation_id"].(string)
	credential, _ := activation["installation_credential"].(string)
	licenseInfo, _ := activation["license"].(map[string]any)
	accountID, _ := licenseInfo["account_id"].(string)

	order := createCheckoutOrder(t, handler, cookie, installationID)
	orderID, _ := order["id"].(string)
	webhookBody := subscriptionCreatedWebhookBody(t, orderID, accountID, installationID)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/billing/webhooks/paddle", webhookBody, nil, map[string]string{"Paddle-Signature": paddleSignatureHeader("pdl_ntfset_test_secret", webhookBody)})
	if response.Code != http.StatusOK {
		t.Fatalf("webhook pack10 status=%d body=%s", response.Code, response.Body.String())
	}

	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/licenses/renew", []byte(`{"server_version":"0.1.29"}`), nil, map[string]string{"Authorization": "Bearer " + credential})
	if response.Code != http.StatusOK {
		t.Fatalf("renovar licença comercial status=%d body=%s", response.Code, response.Body.String())
	}
	claims, err := licensing.Verify(portalDecode(t, response)["license_token"].(string), portalPublicKey, time.Now(), licensing.Audience)
	if err != nil {
		t.Fatalf("verificar token comercial: %v", err)
	}
	if claims.Plan != "commercial" || claims.DeviceLimit != 15 || claims.FreeDeviceLimit != 5 || claims.PaidDeviceLimit != 10 {
		t.Fatalf("token comercial inesperado: plan=%s limit=%d free=%d paid=%d", claims.Plan, claims.DeviceLimit, claims.FreeDeviceLimit, claims.PaidDeviceLimit)
	}

	unlimitedOrderPayload := []byte(`{"installation_id":"` + installationID + `","product_code":"unlimited","billing_cycle":"monthly","quantity":1}`)
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/billing/checkouts", unlimitedOrderPayload, cookie, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("checkout ilimitado status=%d body=%s", response.Code, response.Body.String())
	}
	unlimitedOrder, _ := portalDecode(t, response)["order"].(map[string]any)
	unlimitedOrderID, _ := unlimitedOrder["id"].(string)
	if unlimitedOrderID == "" || unlimitedOrder["amount_cents"] != float64(35000) {
		t.Fatalf("pedido ilimitado inesperado: %#v", unlimitedOrder)
	}

	now := time.Now().UTC()
	unlimitedPayload := map[string]any{
		"event_id":    "evt_test_unlimited_created",
		"event_type":  "subscription.created",
		"occurred_at": now.Format(time.RFC3339Nano),
		"data": map[string]any{
			"id":             "sub_test_unlimited",
			"status":         "active",
			"customer_id":    "ctm_test_1",
			"transaction_id": "txn_test_1",
			"custom_data": map[string]string{
				"order_id":        unlimitedOrderID,
				"account_id":      accountID,
				"installation_id": installationID,
				"product_code":    "unlimited",
				"billing_cycle":   "monthly",
			},
			"items": []map[string]any{{
				"quantity": 1,
				"price":    map[string]string{"id": "pri_unlimited_monthly"},
			}},
			"current_billing_period": map[string]string{
				"starts_at": now.Format(time.RFC3339Nano),
				"ends_at":   now.AddDate(0, 1, 0).Format(time.RFC3339Nano),
			},
		},
	}
	unlimitedBody, err := json.Marshal(unlimitedPayload)
	if err != nil {
		t.Fatalf("serializar webhook ilimitado: %v", err)
	}
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/billing/webhooks/paddle", unlimitedBody, nil, map[string]string{"Paddle-Signature": paddleSignatureHeader("pdl_ntfset_test_secret", unlimitedBody)})
	if response.Code != http.StatusOK {
		t.Fatalf("webhook ilimitado status=%d body=%s", response.Code, response.Body.String())
	}

	if len(provider.canceled) != 1 || provider.canceled[0] != "sub_test_1" {
		t.Fatalf("cancelamento automático inesperado: %#v", provider.canceled)
	}
	replacementEmailFound := false
	for _, message := range sender.messages {
		if message.Subject == "Assinatura substituída pelo plano Ilimitado — Anducore DMC" {
			replacementEmailFound = true
			break
		}
	}
	if !replacementEmailFound {
		t.Fatalf("e-mail de substituição não registrado: %#v", sender.messages)
	}

	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/billing/overview", nil, cookie, nil)
	overview := portalDecode(t, response)
	subscriptions, _ := overview["subscriptions"].([]any)
	var pack10Subscription map[string]any
	for _, item := range subscriptions {
		subscription, _ := item.(map[string]any)
		if subscription["product_code"] == "pack10" {
			pack10Subscription = subscription
		}
	}
	if pack10Subscription == nil || pack10Subscription["cancel_at_period_end"] != true {
		t.Fatalf("assinatura pack10 não ficou com cancelamento agendado: %#v", pack10Subscription)
	}
	installations, _ := overview["installations"].([]any)
	installation := installations[0].(map[string]any)
	if installation["unlimited"] != true || installation["total_capacity"] != float64(billing.UnlimitedUnitCapacity) || installation["plan"] != "unlimited" {
		t.Fatalf("capacidade ilimitada no overview inesperada: %#v", installation)
	}

	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/licenses/renew", []byte(`{"server_version":"0.1.29"}`), nil, map[string]string{"Authorization": "Bearer " + credential})
	if response.Code != http.StatusOK {
		t.Fatalf("renovar licença ilimitada status=%d body=%s", response.Code, response.Body.String())
	}
	claims, err = licensing.Verify(portalDecode(t, response)["license_token"].(string), portalPublicKey, time.Now(), licensing.Audience)
	if err != nil {
		t.Fatalf("verificar token ilimitado: %v", err)
	}
	if claims.Plan != "unlimited" || claims.DeviceLimit != billing.UnlimitedUnitCapacity {
		t.Fatalf("token ilimitado inesperado: plan=%s limit=%d", claims.Plan, claims.DeviceLimit)
	}
}
