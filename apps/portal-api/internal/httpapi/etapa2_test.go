package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/billing"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/config"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
)

// seedBillingSubscription insere uma assinatura direta no store de memória
// para exercitar os fluxos de mudança/manutenção sem passar pelo checkout.
func seedBillingSubscription(t *testing.T, server *Server, accountID, installationID string, overrides func(*store.BillingSubscription)) store.BillingSubscription {
	t.Helper()
	now := time.Now().UnixMilli()
	subscription := store.BillingSubscription{
		ID:                     "bsub_test",
		AccountID:              accountID,
		InstallationID:         installationID,
		Provider:               billing.ProviderPaddle,
		ProviderSubscriptionID: "sub_test_1",
		ProviderCustomerID:     sql.NullString{String: "ctm_test_1", Valid: true},
		ProductCode:            billing.ProductDevice,
		BillingCycle:           billing.CycleMonthly,
		Quantity:               1,
		UnitCapacity:           1,
		Capacity:               1,
		Status:                 "active",
		CurrentPeriodStart:     sql.NullInt64{Int64: now - 5*24*time.Hour.Milliseconds(), Valid: true},
		CurrentPeriodEnd:       sql.NullInt64{Int64: now + 25*24*time.Hour.Milliseconds(), Valid: true},
		CreatedAt:              now,
		UpdatedAt:              now,
	}
	if overrides != nil {
		overrides(&subscription)
	}
	if err := server.store.UpsertBillingSubscription(context.Background(), subscription); err != nil {
		t.Fatalf("inserir assinatura de teste: %v", err)
	}
	return subscription
}

func totpCode(t *testing.T, secret string) string {
	t.Helper()
	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatalf("gerar TOTP: %v", err)
	}
	return code
}

func activateTestInstallation(t *testing.T, handler http.Handler, cookie *http.Cookie) (installationID, accountID string) {
	t.Helper()
	activationCode := createPortalActivationCode(t, handler, cookie)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/installations/activate", activationRequestBody(t, activationCode, "Servidor Etapa2"), nil, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("ativar instalação status=%d body=%s", response.Code, response.Body.String())
	}
	activation := portalDecode(t, response)
	installationID, _ = activation["installation_id"].(string)
	licenseInfo, _ := activation["license"].(map[string]any)
	accountID, _ = licenseInfo["account_id"].(string)
	if installationID == "" || accountID == "" {
		t.Fatalf("ativação incompleta: %#v", activation)
	}
	return installationID, accountID
}

func TestSubscriptionUpgradeChargedImmediatelyWithProration(t *testing.T) {
	server, _, sender := newBillingTestServer(t)
	provider := &fakePaymentProvider{}
	server.payments = provider
	// Preço do produto de destino precisa estar configurado.
	server.cfg.PaddlePricePack50Monthly = "pri_pack50_monthly"
	handler := server.Handler()
	cookie, secret := createVerifiedAccountWithSecret(t, handler, sender)
	installationID, accountID := activateTestInstallation(t, handler, cookie)
	seedBillingSubscription(t, server, accountID, installationID, nil)

	body := fmt.Sprintf(`{"product_code":"pack50","billing_cycle":"monthly","quantity":1,"totp_code":"%s"}`, totpCode(t, secret))
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/billing/subscriptions/bsub_test/change", []byte(body), cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("mudança de assinatura status=%d body=%s", response.Code, response.Body.String())
	}
	decoded := portalDecode(t, response)
	if decoded["applied"] != "immediately" {
		t.Fatalf("upgrade deveria ser imediato: %#v", decoded)
	}
	if len(provider.updates) != 1 {
		t.Fatalf("esperava 1 chamada UpdateSubscription: %#v", provider.updates)
	}
	call := provider.updates[0]
	if call.subscriptionID != "sub_test_1" || call.request.PriceID != "pri_pack50_monthly" || call.request.Quantity != 1 || call.request.ProrationBillingMode != "prorated_immediately" {
		t.Fatalf("chamada de update inesperada: %#v", call)
	}
	subscription, err := server.store.GetBillingSubscriptionByID(context.Background(), "bsub_test")
	if err != nil {
		t.Fatalf("consultar assinatura: %v", err)
	}
	if subscription.ProductCode != "pack50" || subscription.Capacity != 50 {
		t.Fatalf("assinatura não atualizada localmente: %#v", subscription)
	}
}

func TestSubscriptionDowngradeScheduledAndAppliedByMaintenance(t *testing.T) {
	server, _, sender := newBillingTestServer(t)
	provider := &fakePaymentProvider{}
	server.payments = provider
	server.cfg.PaddlePriceDeviceMonthly = "pri_device_monthly"
	handler := server.Handler()
	cookie, secret := createVerifiedAccountWithSecret(t, handler, sender)
	installationID, accountID := activateTestInstallation(t, handler, cookie)
	now := time.Now().UnixMilli()
	// pack100→device é redução de valor recorrente: agenda ao fim do ciclo.
	seedBillingSubscription(t, server, accountID, installationID, func(subscription *store.BillingSubscription) {
		subscription.ProductCode = billing.ProductPack100
		subscription.UnitCapacity = 100
		subscription.Capacity = 100
		subscription.CurrentPeriodEnd = sql.NullInt64{Int64: now + 3*time.Hour.Milliseconds(), Valid: true}
	})

	body := fmt.Sprintf(`{"product_code":"device","billing_cycle":"monthly","quantity":1,"totp_code":"%s"}`, totpCode(t, secret))
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/billing/subscriptions/bsub_test/change", []byte(body), cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("agendar downgrade status=%d body=%s", response.Code, response.Body.String())
	}
	decoded := portalDecode(t, response)
	if decoded["applied"] != "scheduled" {
		t.Fatalf("downgrade deveria ser agendado: %#v", decoded)
	}
	if len(provider.updates) != 0 {
		t.Fatalf("downgrade não deveria chamar o provedor imediatamente: %#v", provider.updates)
	}
	subscription, err := server.store.GetBillingSubscriptionByID(context.Background(), "bsub_test")
	if err != nil {
		t.Fatalf("consultar assinatura: %v", err)
	}
	if !subscription.PendingProductCode.Valid || subscription.PendingProductCode.String != "device" || !subscription.PendingEffectiveAt.Valid {
		t.Fatalf("mudança agendada não registrada: %#v", subscription)
	}
	subscriptionBody := decoded["subscription"].(map[string]any)
	if subscriptionBody["pending_change"] == nil {
		t.Fatalf("resposta deveria expor pending_change: %#v", subscriptionBody)
	}

	// Antes do vencimento, o job não aplica.
	server.runMaintenanceOnce(context.Background(), time.UnixMilli(now).Add(30*time.Minute))
	if len(provider.updates) != 0 {
		t.Fatalf("job aplicou mudança antes do vencimento: %#v", provider.updates)
	}
	// Após pending_effective_at (fim do período - 2h), o job aplica com do_not_bill.
	server.runMaintenanceOnce(context.Background(), time.UnixMilli(now).Add(90*time.Minute))
	if len(provider.updates) != 1 {
		t.Fatalf("job não aplicou a mudança vencida: %#v", provider.updates)
	}
	call := provider.updates[0]
	if call.request.ProrationBillingMode != "do_not_bill" || call.request.PriceID != "pri_device_monthly" {
		t.Fatalf("modo de proration do downgrade inesperado: %#v", call.request)
	}
	subscription, err = server.store.GetBillingSubscriptionByID(context.Background(), "bsub_test")
	if err != nil {
		t.Fatalf("consultar assinatura após aplicação: %v", err)
	}
	if subscription.ProductCode != "device" || subscription.PendingProductCode.Valid {
		t.Fatalf("mudança agendada não aplicada/limpa: %#v", subscription)
	}
}

func TestSubscriptionChangeValidation(t *testing.T) {
	server, _, sender := newBillingTestServer(t)
	server.payments = &fakePaymentProvider{}
	server.cfg.PaddlePricePack50Monthly = "pri_pack50_monthly"
	handler := server.Handler()
	cookie, secret := createVerifiedAccountWithSecret(t, handler, sender)
	installationID, accountID := activateTestInstallation(t, handler, cookie)
	seedBillingSubscription(t, server, accountID, installationID, nil)

	// TOTP inválido.
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/billing/subscriptions/bsub_test/change", []byte(`{"product_code":"pack50","totp_code":"000000"}`), cookie, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("TOTP inválido status=%d", response.Code)
	}
	// Mudança idêntica.
	body := fmt.Sprintf(`{"totp_code":"%s"}`, totpCode(t, secret))
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/billing/subscriptions/bsub_test/change", []byte(body), cookie, nil)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("mudança idêntica status=%d body=%s", response.Code, response.Body.String())
	}
	// Assinatura past_due não pode ser alterada (restrição do Paddle).
	subscription, _ := server.store.GetBillingSubscriptionByID(context.Background(), "bsub_test")
	subscription.Status = "past_due"
	_ = server.store.UpsertBillingSubscription(context.Background(), subscription)
	body = fmt.Sprintf(`{"product_code":"pack50","totp_code":"%s"}`, totpCode(t, secret))
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/billing/subscriptions/bsub_test/change", []byte(body), cookie, nil)
	if response.Code != http.StatusConflict {
		t.Fatalf("mudança em past_due status=%d", response.Code)
	}
}

func TestCancelScheduledSubscriptionChange(t *testing.T) {
	server, _, sender := newBillingTestServer(t)
	server.payments = &fakePaymentProvider{}
	server.cfg.PaddlePriceDeviceMonthly = "pri_device_monthly"
	handler := server.Handler()
	cookie, secret := createVerifiedAccountWithSecret(t, handler, sender)
	installationID, accountID := activateTestInstallation(t, handler, cookie)
	now := time.Now().UnixMilli()
	seedBillingSubscription(t, server, accountID, installationID, func(subscription *store.BillingSubscription) {
		subscription.ProductCode = billing.ProductPack100
		subscription.UnitCapacity = 100
		subscription.Capacity = 100
		subscription.CurrentPeriodEnd = sql.NullInt64{Int64: now + 25*24*time.Hour.Milliseconds(), Valid: true}
	})
	body := fmt.Sprintf(`{"product_code":"device","totp_code":"%s"}`, totpCode(t, secret))
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/billing/subscriptions/bsub_test/change", []byte(body), cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("agendar downgrade status=%d", response.Code)
	}
	body = fmt.Sprintf(`{"totp_code":"%s"}`, totpCode(t, secret))
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/billing/subscriptions/bsub_test/change/cancel", []byte(body), cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("cancelar mudança agendada status=%d body=%s", response.Code, response.Body.String())
	}
	subscription, _ := server.store.GetBillingSubscriptionByID(context.Background(), "bsub_test")
	if subscription.PendingProductCode.Valid {
		t.Fatalf("mudança agendada não foi cancelada: %#v", subscription.PendingProductCode)
	}
}

func TestBillingPaymentsAndInvoice(t *testing.T) {
	server, _, sender := newBillingTestServer(t)
	provider := &fakePaymentProvider{
		transactions: []billing.PaymentTransaction{
			{ID: "txn_1", Status: "completed", CustomerID: "ctm_test_1", SubscriptionID: "sub_test_1", TotalCents: 900, Currency: "USD", PriceID: "pri_pack10_annual", InvoiceNumber: "INV-1", CreatedAt: time.Now().UnixMilli()},
			{ID: "txn_2", Status: "draft", CustomerID: "ctm_test_1", TotalCents: 100, Currency: "USD", CreatedAt: time.Now().UnixMilli()},
		},
		invoiceURL: "https://paddle.test/invoices/txn_1.pdf",
	}
	server.payments = provider
	handler := server.Handler()
	cookie, _ := createVerifiedAccountWithSecret(t, handler, sender)
	installationID, accountID := activateTestInstallation(t, handler, cookie)
	seedBillingSubscription(t, server, accountID, installationID, nil)

	response := portalJSONRequest(t, handler, http.MethodGet, "/api/v1/billing/payments", nil, cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("histórico status=%d body=%s", response.Code, response.Body.String())
	}
	payments := portalDecode(t, response)["payments"].([]any)
	if len(payments) != 1 {
		t.Fatalf("histórico deveria conter só transações cobradas: %#v", payments)
	}
	payment := payments[0].(map[string]any)
	if payment["id"] != "txn_1" || payment["total_cents"] != float64(900) || payment["invoice_number"] != "INV-1" {
		t.Fatalf("transação inesperada: %#v", payment)
	}

	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/billing/payments/txn_1/invoice", nil, cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("fatura status=%d body=%s", response.Code, response.Body.String())
	}
	if portalDecode(t, response)["invoice_url"] != "https://paddle.test/invoices/txn_1.pdf" {
		t.Fatalf("URL de fatura inesperada: %s", response.Body.String())
	}
	// Transação de outro cliente não é acessível.
	provider.transactions = append(provider.transactions, billing.PaymentTransaction{ID: "txn_other", Status: "completed", CustomerID: "ctm_other", TotalCents: 100, Currency: "USD"})
	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/billing/payments/txn_other/invoice", nil, cookie, nil)
	if response.Code != http.StatusNotFound {
		t.Fatalf("fatura de outro cliente status=%d", response.Code)
	}
}

func TestAccountExportProducesJSONZip(t *testing.T) {
	server, _, sender := newBillingTestServer(t)
	handler := server.Handler()
	cookie, _ := createVerifiedAccountWithSecret(t, handler, sender)
	activateTestInstallation(t, handler, cookie)

	response := portalJSONRequest(t, handler, http.MethodGet, "/api/v1/accounts/me/export", nil, cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("exportação status=%d body=%s", response.Code, response.Body.String())
	}
	if response.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("content-type inesperado: %s", response.Header().Get("Content-Type"))
	}
	reader, err := zip.NewReader(bytes.NewReader(response.Body.Bytes()), int64(response.Body.Len()))
	if err != nil {
		t.Fatalf("abrir zip da exportação: %v", err)
	}
	names := map[string]bool{}
	for _, file := range reader.File {
		names[file.Name] = true
	}
	for _, expected := range []string{"manifest.json", "account.json", "installations.json", "billing_orders.json", "billing_subscriptions.json", "audit_events.json"} {
		if !names[expected] {
			t.Fatalf("arquivo %s ausente na exportação: %#v", expected, names)
		}
	}
	accountFile, err := reader.Open("account.json")
	if err != nil {
		t.Fatalf("abrir account.json: %v", err)
	}
	data, _ := io.ReadAll(accountFile)
	var account map[string]any
	if err := json.Unmarshal(data, &account); err != nil {
		t.Fatalf("decodificar account.json: %v", err)
	}
	if account["email"] != "cliente@example.com" || account["password_hash"] != nil {
		t.Fatalf("dados da conta inesperados na exportação: %#v", account)
	}
}

func TestAccountDeletionCancelsSubscriptionsAndAnonymizes(t *testing.T) {
	server, _, sender := newBillingTestServer(t)
	provider := &fakePaymentProvider{}
	server.payments = provider
	handler := server.Handler()
	cookie, secret := createVerifiedAccountWithSecret(t, handler, sender)
	installationID, accountID := activateTestInstallation(t, handler, cookie)
	seedBillingSubscription(t, server, accountID, installationID, nil)

	// Confirmação precisa ser o e-mail da conta.
	body := fmt.Sprintf(`{"confirmation":"outro@example.com","totp_code":"%s"}`, totpCode(t, secret))
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/accounts/me/deletion", []byte(body), cookie, nil)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("confirmação incorreta status=%d", response.Code)
	}
	body = fmt.Sprintf(`{"confirmation":"cliente@example.com","totp_code":"%s"}`, totpCode(t, secret))
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/accounts/me/deletion", []byte(body), cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("exclusão status=%d body=%s", response.Code, response.Body.String())
	}
	decoded := portalDecode(t, response)
	if decoded["retention_until"] == nil {
		t.Fatalf("retention_until ausente: %#v", decoded)
	}
	// Assinatura cancelada no provedor e marcada localmente.
	if len(provider.canceled) != 1 || provider.canceled[0] != "sub_test_1" {
		t.Fatalf("assinatura não cancelada no provedor: %#v", provider.canceled)
	}
	subscription, _ := server.store.GetBillingSubscriptionByID(context.Background(), "bsub_test")
	if subscription.CancelAtPeriodEnd != 1 {
		t.Fatalf("cancel_at_period_end não marcado: %#v", subscription)
	}
	// Conta anonimizada e sessão revogada.
	account, err := server.store.GetAccountByID(context.Background(), accountID)
	if err != nil {
		t.Fatalf("consultar conta: %v", err)
	}
	if !account.AnonymizedAt.Valid || account.Email == "cliente@example.com" || account.IsActive != 0 {
		t.Fatalf("conta não anonimizada: %#v", account)
	}
	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/accounts/me", nil, cookie, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("sessão deveria estar revogada status=%d", response.Code)
	}
	// Login bloqueado após anonimização.
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", []byte(`{"email":"cliente@example.com","password":"SenhaForte#2026!"}`), nil, nil)
	if response.Code == http.StatusOK {
		t.Fatalf("login não deveria funcionar após exclusão")
	}
	// Retenção expirada remove a conta definitivamente.
	retention := account.RetentionUntil.Int64
	server.runMaintenanceOnce(context.Background(), time.UnixMilli(retention+1))
	if _, err := server.store.GetAccountByID(context.Background(), accountID); err == nil {
		t.Fatal("conta deveria ter sido removida após a retenção")
	}
	if _, err := server.store.GetBillingSubscriptionByID(context.Background(), "bsub_test"); err == nil {
		t.Fatal("assinatura deveria ter saído em cascata")
	}
}

func TestDunningReminderCadence(t *testing.T) {
	server, _, sender := newBillingTestServer(t)
	server.payments = &fakePaymentProvider{}
	handler := server.Handler()
	cookie, _ := createVerifiedAccountWithSecret(t, handler, sender)
	installationID, accountID := activateTestInstallation(t, handler, cookie)
	now := time.Now()
	seedBillingSubscription(t, server, accountID, installationID, func(subscription *store.BillingSubscription) {
		subscription.Status = "past_due"
		subscription.PastDueSince = sql.NullInt64{Int64: now.UnixMilli(), Valid: true}
	})
	sender.messages = nil

	// Antes de +3d: sem lembrete.
	server.runMaintenanceOnce(context.Background(), now.Add(24*time.Hour))
	if len(sender.messages) != 0 {
		t.Fatalf("lembrete enviado antes de +3d: %#v", sender.messages)
	}
	// Em +3d: primeiro lembrete.
	server.runMaintenanceOnce(context.Background(), now.Add(3*24*time.Hour+time.Minute))
	if len(sender.messages) != 1 || !strings.Contains(sender.messages[0].Subject, "Lembrete de pagamento") {
		t.Fatalf("lembrete +3d ausente: %#v", sender.messages)
	}
	// Repetir no mesmo instante não duplica.
	server.runMaintenanceOnce(context.Background(), now.Add(3*24*time.Hour+time.Minute))
	if len(sender.messages) != 1 {
		t.Fatalf("lembrete +3d duplicado: %#v", sender.messages)
	}
	// Em +7d: aviso final.
	server.runMaintenanceOnce(context.Background(), now.Add(7*24*time.Hour+time.Minute))
	if len(sender.messages) != 2 || !strings.Contains(sender.messages[1].Subject, "Aviso final") {
		t.Fatalf("aviso final +7d ausente: %#v", sender.messages)
	}
	subscription, _ := server.store.GetBillingSubscriptionByID(context.Background(), "bsub_test")
	if !subscription.LastDunningReminderAt.Valid {
		t.Fatal("last_dunning_reminder_at não registrado")
	}
}

func newEtapa2TestServer(t *testing.T) (*Server, *store.Memory, *captureEmailSender) {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gerar chave: %v", err)
	}
	cfg := config.Default()
	cfg.Environment = "test"
	cfg.PaddleWebhookSecret = "pdl_ntfset_test_secret"
	cfg.PaddleClientToken = "test_client_token"
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	sender := &captureEmailSender{}
	memoryStore := store.NewMemory()
	server := NewServer(cfg, logger, memoryStore, privateKey, publicKey, "test", sender)
	return server, memoryStore, sender
}

func TestAdminMetricsAbuseSignalsAndSupportNotes(t *testing.T) {
	server, memoryStore, sender := newEtapa2TestServer(t)
	handler := server.Handler()
	cookie, _ := createVerifiedAccountWithSecret(t, handler, sender)
	installationID, accountID := activateTestInstallation(t, handler, cookie)
	seedBillingSubscription(t, server, accountID, installationID, func(subscription *store.BillingSubscription) {
		subscription.Status = "past_due"
	})
	createInternalUserForTest(t, memoryStore, "operador@anducore.com", internalRoleOperator)
	internalCookie, _ := loginInternalUserWithMFA(t, handler, "operador@anducore.com")

	// Métricas agregadas.
	response := portalJSONRequest(t, handler, http.MethodGet, "/api/v1/admin/metrics", nil, internalCookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("métricas status=%d body=%s", response.Code, response.Body.String())
	}
	metrics := portalDecode(t, response)
	if metrics["accounts_total"] != float64(1) || metrics["installations_active"] != float64(1) || metrics["subscriptions_past_due"] != float64(1) {
		t.Fatalf("métricas inesperadas: %#v", metrics)
	}
	if _, ok := metrics["mrr_cents_estimate"]; !ok {
		t.Fatalf("mrr_cents_estimate ausente: %#v", metrics)
	}

	// Sinais de abuso: conta com past_due é sinalizada.
	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/admin/abuse-signals", nil, internalCookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("sinais status=%d body=%s", response.Code, response.Body.String())
	}
	signals := portalDecode(t, response)
	items := signals["items"].([]any)
	if signals["accounts_flagged"] != float64(1) || len(items) != 1 {
		t.Fatalf("sinais de abuso inesperados: %#v", signals)
	}
	flags := items[0].(map[string]any)["signals"].([]any)
	if flags[0] != "past_due" {
		t.Fatalf("flags inesperadas: %#v", flags)
	}

	// Notas de suporte: criar exige operator; listar devolve com autor.
	noteBody := fmt.Sprintf(`{"note":"Cliente relatou instabilidade na renovação","installation_id":"%s"}`, installationID)
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/accounts/"+accountID+"/notes", []byte(noteBody), internalCookie, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar nota status=%d body=%s", response.Code, response.Body.String())
	}
	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/admin/accounts/"+accountID+"/notes", nil, internalCookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("listar notas status=%d", response.Code)
	}
	notes := portalDecode(t, response)["notes"].([]any)
	if len(notes) != 1 {
		t.Fatalf("notas inesperadas: %#v", notes)
	}
	note := notes[0].(map[string]any)
	if note["author_email"] != "operador@anducore.com" || note["installation_id"] != installationID {
		t.Fatalf("nota inesperada: %#v", note)
	}
}

func TestAdminWebhookReprocess(t *testing.T) {
	server, memoryStore, sender := newEtapa2TestServer(t)
	provider := &fakePaymentProvider{}
	server.payments = provider
	server.cfg.PaddlePricePack10Annual = "pri_pack10_annual"
	handler := server.Handler()
	cookie, _ := createVerifiedAccountWithSecret(t, handler, sender)
	installationID, accountID := activateTestInstallation(t, handler, cookie)
	order := createCheckoutOrder(t, handler, cookie, installationID)
	orderID := order["id"].(string)

	// Evento armazenado como falho/não processado.
	event := store.BillingWebhookEvent{
		EventID:     "evt_reprocess_1",
		EventType:   "subscription.created",
		PayloadJSON: string(subscriptionCreatedWebhookBody(t, orderID, accountID, installationID)),
		CreatedAt:   time.Now().UnixMilli(),
	}
	if err := memoryStore.CreateBillingWebhookEvent(context.Background(), event); err != nil {
		t.Fatalf("inserir evento de webhook: %v", err)
	}
	createInternalUserForTest(t, memoryStore, "operador@anducore.com", internalRoleOperator)
	internalCookie, adminSecret := loginInternalUserWithMFA(t, handler, "operador@anducore.com")

	// Listagem de pendentes mostra o evento.
	response := portalJSONRequest(t, handler, http.MethodGet, "/api/v1/admin/webhooks?unprocessed=1", nil, internalCookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("listar webhooks status=%d", response.Code)
	}
	if len(portalDecode(t, response)["events"].([]any)) != 1 {
		t.Fatalf("evento pendente ausente: %s", response.Body.String())
	}

	// Sem motivo/step-up: recusado.
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/webhooks/evt_reprocess_1/reprocess", []byte(`{"reason":"","totp_code":""}`), internalCookie, nil)
	if response.Code != http.StatusBadRequest && response.Code != http.StatusUnauthorized {
		t.Fatalf("reprocess sem step-up status=%d", response.Code)
	}

	// Com motivo + TOTP: processado e assinatura criada.
	body := fmt.Sprintf(`{"reason":"falha transitória corrigida","totp_code":"%s"}`, totpCode(t, adminSecret))
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/webhooks/evt_reprocess_1/reprocess", []byte(body), internalCookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("reprocess status=%d body=%s", response.Code, response.Body.String())
	}
	stored, err := memoryStore.GetBillingWebhookEvent(context.Background(), "evt_reprocess_1")
	if err != nil || !stored.ProcessedAt.Valid {
		t.Fatalf("evento não marcado como processado: %#v err=%v", stored, err)
	}
	subscription, err := memoryStore.GetBillingSubscriptionByProviderID(context.Background(), "sub_test_1")
	if err != nil || subscription.ProductCode != "pack10" {
		t.Fatalf("assinatura não criada pelo reprocessamento: %#v err=%v", subscription, err)
	}
}
