package httpapi

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/anducore/anducore-dmc/apps/portal-api/internal/config"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/store"
)

func createSupportTicketViaAPI(t *testing.T, handler http.Handler, cookie *http.Cookie, extra map[string]any) map[string]any {
	t.Helper()
	payload := map[string]any{
		"type":    "bug",
		"summary": "Agente não responde ao terminal",
		"message": "O terminal remoto abre mas não executa nenhum comando no agente Linux.",
	}
	for key, value := range extra {
		payload[key] = value
	}
	body, _ := json.Marshal(payload)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/support/tickets", body, cookie, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar ticket status=%d body=%s", response.Code, response.Body.String())
	}
	decoded := portalDecode(t, response)
	ticket, ok := decoded["ticket"].(map[string]any)
	if !ok {
		t.Fatalf("resposta sem ticket: %#v", decoded)
	}
	return ticket
}

func TestSupportRequestCreatesTicket(t *testing.T) {
	handler, _, sender, memoryStore := newPortalTestHandlerWithStore(t)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/support/requests", supportRequestPayload(map[string]any{
		"contact_email": "visitante@exemplo.com",
	}), nil, nil)
	if response.Code != http.StatusAccepted {
		t.Fatalf("esperava 202, obtive %d: %s", response.Code, response.Body.String())
	}
	decoded := portalDecode(t, response)
	if number, ok := decoded["ticket_number"].(float64); !ok || number < 1 {
		t.Fatalf("resposta sem número de ticket: %#v", decoded)
	}
	if _, hasID := decoded["ticket_id"]; hasID {
		t.Fatal("visitante anônimo não deve receber ticket_id rastreável")
	}
	// Ticket persistido + e-mail ao suporte + confirmação ao contato.
	tickets, err := memoryStore.AdminListSupportTickets(context.Background(), store.SupportTicketFilter{})
	if err != nil || len(tickets) != 1 {
		t.Fatalf("ticket não persistido: %v %#v", err, tickets)
	}
	if tickets[0].AccountID.Valid || tickets[0].Status != store.TicketStatusOpen {
		t.Fatalf("ticket anônimo inesperado: %#v", tickets[0])
	}
	if len(sender.messages) != 2 {
		t.Fatalf("esperava e-mail ao suporte e confirmação ao contato, obtive %d", len(sender.messages))
	}
	destinations := map[string]bool{}
	for _, message := range sender.messages {
		destinations[message.To] = true
	}
	if !destinations["support@anducore.com"] || !destinations["visitante@exemplo.com"] {
		t.Fatalf("destinatários inesperados: %#v", destinations)
	}
}

func TestSupportTicketCustomerFlow(t *testing.T) {
	handler, _, sender, memoryStore := newPortalTestHandlerWithStore(t)
	cookie := createVerifiedAccount(t, handler, sender)
	sender.messages = nil

	ticket := createSupportTicketViaAPI(t, handler, cookie, nil)
	ticketID, _ := ticket["id"].(string)
	if ticketID == "" || ticket["status"] != "open" || ticket["number"] != float64(1) {
		t.Fatalf("ticket criado inesperado: %#v", ticket)
	}
	// Cliente recebe confirmação com link do portal; suporte é notificado.
	if len(sender.messages) != 2 {
		t.Fatalf("esperava 2 e-mails na abertura autenticada, obtive %d", len(sender.messages))
	}

	// Listagem do cliente.
	response := portalJSONRequest(t, handler, http.MethodGet, "/api/v1/support/tickets", nil, cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("listar tickets status=%d", response.Code)
	}
	listed, _ := portalDecode(t, response)["tickets"].([]any)
	if len(listed) != 1 {
		t.Fatalf("listagem deveria ter 1 ticket: %#v", listed)
	}

	// Resposta do cliente em ticket ainda não triado permanece open.
	reply, _ := json.Marshal(map[string]any{"body": "Segue a versão do agente: 0.1.41 amd64."})
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/support/tickets/"+ticketID+"/messages", reply, cookie, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("responder ticket aberto status=%d", response.Code)
	}
	if updated, _ := portalDecode(t, response)["ticket"].(map[string]any); updated["status"] != store.TicketStatusOpen {
		t.Fatalf("complemento em ticket não triado deveria manter open: %#v", updated)
	}

	// Equipe responde → waiting_customer; cliente retorna → waiting_support.
	operator := createInternalUserForTest(t, memoryStore, "operador@anducore.com", internalRoleOperator)
	adminCookie, _ := loginInternalUserWithMFA(t, handler, operator.Email)
	staffReply, _ := json.Marshal(map[string]any{"body": "Recebido — estamos verificando."})
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/support/tickets/"+ticketID+"/messages", staffReply, adminCookie, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("resposta da equipe status=%d", response.Code)
	}
	sender.messages = nil
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/support/tickets/"+ticketID+"/messages", reply, cookie, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("responder ticket status=%d body=%s", response.Code, response.Body.String())
	}
	updated, _ := portalDecode(t, response)["ticket"].(map[string]any)
	if updated["status"] != store.TicketStatusWaitingSupport {
		t.Fatalf("resposta do cliente deveria sinalizar aguardo da equipe: %#v", updated)
	}
	if len(sender.messages) != 1 || sender.messages[0].To != supportMailbox {
		t.Fatalf("resposta do cliente deve notificar o suporte: %#v", sender.messages)
	}

	// Cliente encerra o próprio ticket e não consegue mais responder.
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/support/tickets/"+ticketID+"/close", nil, cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("fechar ticket status=%d body=%s", response.Code, response.Body.String())
	}
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/support/tickets/"+ticketID+"/messages", reply, cookie, nil)
	if response.Code != http.StatusConflict {
		t.Fatalf("mensagem em ticket fechado status=%d", response.Code)
	}
}

func TestSupportTicketIsolationAndInternalNotesHidden(t *testing.T) {
	handler, _, sender, memoryStore := newPortalTestHandlerWithStore(t)
	cookie := createVerifiedAccount(t, handler, sender)
	ticket := createSupportTicketViaAPI(t, handler, cookie, nil)
	ticketID, _ := ticket["id"].(string)

	// Outra conta não enxerga o ticket.
	ctx := context.Background()
	if err := memoryStore.CreateAccount(ctx, store.Account{ID: "acc-other", Email: "outro@example.com", IsActive: 1, CreatedAt: time.Now().UnixMilli(), UpdatedAt: time.Now().UnixMilli()}); err != nil {
		t.Fatalf("criar segunda conta: %v", err)
	}
	otherToken, _ := portalauth.NewToken()
	if err := memoryStore.CreateSession(ctx, store.Session{ID: "sess-other", AccountID: "acc-other", TokenHash: portalauth.HashToken(otherToken), MfaVerified: 1, ExpiresAt: time.Now().Add(time.Hour).UnixMilli(), CreatedAt: time.Now().UnixMilli(), LastUsedAt: time.Now().UnixMilli()}); err != nil {
		t.Fatalf("criar sessão de outra conta: %v", err)
	}
	otherCookie := &http.Cookie{Name: sessionCookieName, Value: otherToken}
	response := portalJSONRequest(t, handler, http.MethodGet, "/api/v1/support/tickets/"+ticketID, nil, otherCookie, nil)
	if response.Code != http.StatusNotFound {
		t.Fatalf("ticket de outra conta status=%d", response.Code)
	}

	// Equipe cria nota interna e resposta pública.
	user := createInternalUserForTest(t, memoryStore, "operador@anducore.com", internalRoleOperator)
	adminCookie, _ := loginInternalUserWithMFA(t, handler, user.Email)
	noteBody, _ := json.Marshal(map[string]any{"body": "Hipótese: regressão no keepalive do canal.", "internal_only": true})
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/support/tickets/"+ticketID+"/messages", noteBody, adminCookie, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("nota interna status=%d body=%s", response.Code, response.Body.String())
	}
	sender.messages = nil
	replyBody, _ := json.Marshal(map[string]any{"body": "Obrigado pelo reporte — reproduzimos e já estamos analisando."})
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/support/tickets/"+ticketID+"/messages", replyBody, adminCookie, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("resposta interna status=%d body=%s", response.Code, response.Body.String())
	}
	if len(sender.messages) != 1 || sender.messages[0].To != "cliente@example.com" {
		t.Fatalf("resposta interna deve notificar apenas o cliente: %#v", sender.messages)
	}
	updated, _ := portalDecode(t, response)["ticket"].(map[string]any)
	if updated["status"] != store.TicketStatusWaitingCustomer {
		t.Fatalf("resposta da equipe deveria sinalizar aguardo do cliente: %#v", updated)
	}

	// Cliente vê a resposta, mas nunca a nota interna.
	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/support/tickets/"+ticketID, nil, cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("detalhe do ticket status=%d", response.Code)
	}
	messages, _ := portalDecode(t, response)["messages"].([]any)
	for _, item := range messages {
		message, _ := item.(map[string]any)
		if strings.Contains(fmt.Sprint(message["body"]), "Hipótese") || message["internal_only"] == true {
			t.Fatalf("nota interna vazou para o cliente: %#v", message)
		}
	}
	if len(messages) != 2 {
		t.Fatalf("cliente deveria ver abertura + resposta pública, obtive %d", len(messages))
	}
}

func TestAdminTicketWorkflowAndStats(t *testing.T) {
	handler, _, sender, memoryStore := newPortalTestHandlerWithStore(t)
	cookie := createVerifiedAccount(t, handler, sender)
	ticket := createSupportTicketViaAPI(t, handler, cookie, nil)
	ticketID, _ := ticket["id"].(string)

	viewer := createInternalUserForTest(t, memoryStore, "consulta@anducore.com", internalRoleViewer)
	viewerCookie, _ := loginInternalUserWithMFA(t, handler, viewer.Email)
	response := portalJSONRequest(t, handler, http.MethodGet, "/api/v1/admin/support/tickets", nil, viewerCookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("listar fila como viewer status=%d", response.Code)
	}
	update, _ := json.Marshal(map[string]any{"priority": 1})
	response = portalJSONRequest(t, handler, http.MethodPatch, "/api/v1/admin/support/tickets/"+ticketID, update, viewerCookie, nil)
	if response.Code != http.StatusForbidden {
		t.Fatalf("viewer não pode alterar ticket, status=%d", response.Code)
	}

	operator := createInternalUserForTest(t, memoryStore, "operador@anducore.com", internalRoleOperator)
	adminCookie, _ := loginInternalUserWithMFA(t, handler, operator.Email)
	update, _ = json.Marshal(map[string]any{"status": "in_progress", "priority": 2, "assigned_to": operator.ID})
	response = portalJSONRequest(t, handler, http.MethodPatch, "/api/v1/admin/support/tickets/"+ticketID, update, adminCookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("atualizar ticket status=%d body=%s", response.Code, response.Body.String())
	}
	updated, _ := portalDecode(t, response)["ticket"].(map[string]any)
	if updated["status"] != "in_progress" || updated["priority"] != float64(2) || updated["assigned_to"] != operator.ID {
		t.Fatalf("triagem não aplicada: %#v", updated)
	}

	// Resolver notifica o cliente e registra resolved_at.
	sender.messages = nil
	update, _ = json.Marshal(map[string]any{"status": "resolved"})
	response = portalJSONRequest(t, handler, http.MethodPatch, "/api/v1/admin/support/tickets/"+ticketID, update, adminCookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("resolver ticket status=%d", response.Code)
	}
	if len(sender.messages) != 1 || !strings.Contains(sender.messages[0].Subject, "resolvido") {
		t.Fatalf("resolução deve notificar o cliente: %#v", sender.messages)
	}
	stored, err := memoryStore.GetSupportTicketByID(context.Background(), ticketID)
	if err != nil || !stored.ResolvedAt.Valid {
		t.Fatalf("resolved_at ausente: %v %#v", err, stored)
	}

	// Resposta do cliente reabre o ticket resolvido.
	reply, _ := json.Marshal(map[string]any{"body": "O problema voltou na versão seguinte."})
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/support/tickets/"+ticketID+"/messages", reply, cookie, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("reabrir via resposta status=%d", response.Code)
	}
	stored, _ = memoryStore.GetSupportTicketByID(context.Background(), ticketID)
	if stored.Status != store.TicketStatusWaitingSupport || stored.ResolvedAt.Valid {
		t.Fatalf("ticket deveria reabrir como waiting_support: %#v", stored)
	}

	// Estatísticas agregadas para o painel.
	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/admin/support/stats", nil, adminCookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("stats status=%d", response.Code)
	}
	stats := portalDecode(t, response)
	if stats["total"] != float64(1) || stats["opened_30d"] != float64(1) {
		t.Fatalf("estatísticas inesperadas: %#v", stats)
	}
	byStatus, _ := stats["by_status"].(map[string]any)
	if byStatus[store.TicketStatusWaitingSupport] != float64(1) {
		t.Fatalf("contagem por status inesperada: %#v", byStatus)
	}
}

func TestTicketAutoCloseAndAnonymization(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gerar chave de teste: %v", err)
	}
	cfg := config.Default()
	cfg.Environment = "test"
	memoryStore := store.NewMemory()
	sender := &captureEmailSender{}
	server := NewServer(cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)), memoryStore, privateKey, publicKey, "test", sender)
	handler := server.Handler()
	cookie := createVerifiedAccount(t, handler, sender)
	ticket := createSupportTicketViaAPI(t, handler, cookie, nil)
	ticketID, _ := ticket["id"].(string)
	ctx := context.Background()

	stored, _ := memoryStore.GetSupportTicketByID(ctx, ticketID)
	old := time.Now().Add(-15 * 24 * time.Hour).UnixMilli()
	stored.Status = store.TicketStatusWaitingCustomer
	stored.LastActivityAt = old
	if err := memoryStore.UpdateSupportTicket(ctx, stored); err != nil {
		t.Fatalf("preparar ticket antigo: %v", err)
	}
	server.autocloseStaleTickets(ctx, time.Now())
	stored, _ = memoryStore.GetSupportTicketByID(ctx, ticketID)
	if stored.Status != store.TicketStatusClosed || !stored.ClosedReason.Valid || stored.ClosedReason.String != "abandoned" {
		t.Fatalf("ticket deveria fechar como abandonado: %#v", stored)
	}

	// Purge após retenção anonimiza o vínculo mantendo o conteúdo.
	account, err := memoryStore.GetAccountByEmail(ctx, "cliente@example.com")
	if err != nil {
		t.Fatalf("conta de teste ausente: %v", err)
	}
	stored, _ = memoryStore.GetSupportTicketByID(ctx, ticketID)
	if !stored.AccountID.Valid || stored.AccountID.String != account.ID {
		t.Fatalf("ticket deveria estar vinculado à conta: %#v", stored)
	}
	if err := memoryStore.AnonymizeAccountSupportTickets(ctx, account.ID, time.Now().UnixMilli()); err != nil {
		t.Fatalf("anonimizar tickets: %v", err)
	}
	stored, _ = memoryStore.GetSupportTicketByID(ctx, ticketID)
	if stored.AccountID.Valid || stored.ContactEmail.Valid || !stored.AnonymizedAt.Valid {
		t.Fatalf("ticket deveria estar anonimizado: %#v", stored)
	}
	messages, _ := memoryStore.ListSupportTicketMessages(ctx, ticketID, true)
	if len(messages) == 0 {
		t.Fatal("mensagens devem ser preservadas como base de conhecimento")
	}
}

func TestSupportAttachmentUploadAndAccess(t *testing.T) {
	handler, _, sender, memoryStore := newPortalTestHandlerWithStore(t)
	cookie := createVerifiedAccount(t, handler, sender)
	png := append([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}, bytes.Repeat([]byte{1}, 64)...)

	upload := func(cookie *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/support/attachments", bytes.NewReader(png))
		req.Header.Set("Content-Type", "image/png")
		req.Header.Set("X-DMC-Requested-With", "XMLHttpRequest")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}

	response := upload(nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("upload anônimo status=%d", response.Code)
	}
	response = upload(cookie)
	if response.Code != http.StatusCreated {
		t.Fatalf("upload autenticado status=%d body=%s", response.Code, response.Body.String())
	}
	attachmentID, _ := portalDecode(t, response)["attachment"].(map[string]any)["id"].(string)
	if attachmentID == "" {
		t.Fatal("upload sem id de anexo")
	}

	// Anexa à abertura do ticket e confirma o vínculo.
	createSupportTicketViaAPI(t, handler, cookie, map[string]any{"attachment_ids": []string{attachmentID}})
	stored, err := memoryStore.GetSupportAttachment(context.Background(), attachmentID)
	if err != nil || !stored.MessageID.Valid || !stored.TicketID.Valid {
		t.Fatalf("anexo não vinculado à mensagem: %v %#v", err, stored)
	}

	// Leitura pela sessão do dono e por sessão interna.
	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/support/attachments/"+attachmentID, nil, cookie, nil)
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("download do anexo status=%d", response.Code)
	}
	operator := createInternalUserForTest(t, memoryStore, "operador@anducore.com", internalRoleOperator)
	adminCookie, _ := loginInternalUserWithMFA(t, handler, operator.Email)
	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/support/attachments/"+attachmentID, nil, adminCookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("leitura interna do anexo status=%d", response.Code)
	}

	// Outra conta não lê o anexo do ticket alheio.
	ctx := context.Background()
	_ = memoryStore.CreateAccount(ctx, store.Account{ID: "acc-x", Email: "x@example.com", IsActive: 1, CreatedAt: 1, UpdatedAt: 1})
	token, _ := portalauth.NewToken()
	_ = memoryStore.CreateSession(ctx, store.Session{ID: "sess-x", AccountID: "acc-x", TokenHash: portalauth.HashToken(token), ExpiresAt: time.Now().Add(time.Hour).UnixMilli(), CreatedAt: 1, LastUsedAt: 1})
	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/support/attachments/"+attachmentID, nil, &http.Cookie{Name: sessionCookieName, Value: token}, nil)
	if response.Code != http.StatusNotFound {
		t.Fatalf("anexo de outra conta status=%d", response.Code)
	}
}
