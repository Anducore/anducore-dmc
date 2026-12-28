// Package store define a persistência do portal comercial.
package store

import (
	"context"
	"database/sql"
	"errors"
)

var ErrNotFound = errors.New("registro não encontrado")
var ErrConflict = errors.New("conflito de persistência")
var ErrCodeExhausted = errors.New("código de ativação expirado, revogado ou esgotado")
var ErrFreeLicenseAssigned = errors.New("franquia gratuita já atribuída")

type Account struct {
	ID                  string
	Email               string
	DisplayName         string
	PasswordHash        string
	TotpSecret          sql.NullString
	TotpEnabled         int64
	IsActive            int64
	EmailVerifiedAt     sql.NullInt64
	PreferredLanguage   string
	DeletionRequestedAt sql.NullInt64
	AnonymizedAt        sql.NullInt64
	RetentionUntil      sql.NullInt64
	CreatedAt           int64
	UpdatedAt           int64
}

type InternalUser struct {
	ID           string
	Email        string
	DisplayName  string
	PasswordHash string
	TotpSecret   sql.NullString
	TotpEnabled  int64
	Role         string
	IsActive     int64
	CreatedAt    int64
	UpdatedAt    int64
}

type InternalSession struct {
	ID             string
	InternalUserID string
	TokenHash      string
	MfaVerified    int64
	ExpiresAt      int64
	CreatedAt      int64
	LastUsedAt     int64
	IP             sql.NullString
	UserAgent      sql.NullString
}

type AccountSecurityToken struct {
	ID        string
	AccountID string
	Type      string
	TokenHash string
	ExpiresAt int64
	UsedAt    sql.NullInt64
	CreatedIP sql.NullString
	CreatedAt int64
}

type Session struct {
	ID          string
	AccountID   string
	TokenHash   string
	MfaVerified int64
	ExpiresAt   int64
	CreatedAt   int64
	LastUsedAt  int64
	IP          sql.NullString
	UserAgent   sql.NullString
}

// TrustedBrowser lembra o MFA por 30 dias em um dispositivo que o usuário
// marcou conscientemente como confiável no login — mesmo modelo do
// dmc-server (cookie HttpOnly com token persistido só como hash).
type TrustedBrowser struct {
	ID         string
	AccountID  string
	TokenHash  string
	ExpiresAt  int64
	CreatedAt  int64
	LastUsedAt int64
	IP         sql.NullString
	UserAgent  sql.NullString
}

type ActivationCode struct {
	ID        string
	AccountID string
	CodeHash  string
	Label     sql.NullString
	ExpiresAt int64
	MaxUses   int64
	UseCount  int64
	RevokedAt sql.NullInt64
	CreatedBy sql.NullString
	CreatedAt int64
}

// PromoKey é uma chave promocional gerada pela administração interna e
// resgatada na conta comercial — concede capacidade temporária a uma
// instalação escolhida sem criar assinatura nem cobrança (spec §5.4 /
// licenciamento §8.5).
type PromoKey struct {
	ID           string
	CodeHash     string
	Label        sql.NullString
	ProductCode  string
	UnitQuantity int64
	GrantDays    int64
	RedeemBy     int64
	MaxUses      int64
	UseCount     int64
	RevokedAt    sql.NullInt64
	Reason       sql.NullString
	CreatedBy    sql.NullString
	CreatedAt    int64
}

// PromoRedemption é a concessão efetivada por um resgate: contribui
// capacidade à instalação enquanto não expirar nem for revogada.
type PromoRedemption struct {
	ID             string
	KeyID          string
	AccountID      string
	InstallationID string
	ProductCode    string
	Capacity       int64
	RedeemedAt     int64
	ExpiresAt      int64
	RevokedAt      sql.NullInt64
}

type RedeemPromoKeyParams struct {
	CodeHash       string
	AccountID      string
	InstallationID string
	Now            int64
	RedemptionID   string
	ExpiresAt      int64
	Capacity       int64
}

type Installation struct {
	ID               string
	AccountID        string
	Name             string
	PublicURL        sql.NullString
	ServerVersion    sql.NullString
	PublicKey        string
	Fingerprint      string
	CredentialHash   string
	ActivationCodeID sql.NullString
	Plan             string
	DeviceLimit      int64
	Status           string
	ActivatedAt      int64
	LastSeenAt       int64
	RevokedAt        sql.NullInt64
	// ReportedDeviceCount é a quantidade de dispositivos gerenciados que o
	// servidor da instalação reportou na última renovação de licença — apenas
	// o número agregado, sem qualquer dado dos dispositivos.
	ReportedDeviceCount sql.NullInt64
	DevicesReportedAt   sql.NullInt64
	CreatedAt           int64
	UpdatedAt           int64
}

type License struct {
	ID             string
	AccountID      string
	InstallationID string
	Plan           string
	DeviceLimit    int64
	LicenseVersion int64
	Status         string
	IssuedAt       int64
	ExpiresAt      int64
	CreatedAt      int64
	UpdatedAt      int64
}

type BillingOrder struct {
	ID                    string
	AccountID             string
	InstallationID        string
	ProductCode           string
	BillingCycle          string
	Quantity              int64
	UnitCapacity          int64
	AmountCents           int64
	Currency              string
	Status                string
	Provider              string
	ProviderTransactionID sql.NullString
	CheckoutURL           sql.NullString
	CreatedAt             int64
	UpdatedAt             int64
}

type BillingSubscription struct {
	ID                     string
	AccountID              string
	InstallationID         string
	OrderID                sql.NullString
	Provider               string
	ProviderSubscriptionID string
	ProviderCustomerID     sql.NullString
	ProductCode            string
	BillingCycle           string
	Quantity               int64
	UnitCapacity           int64
	Capacity               int64
	Status                 string
	CurrentPeriodStart     sql.NullInt64
	CurrentPeriodEnd       sql.NullInt64
	CancelAtPeriodEnd      int64
	CanceledAt             sql.NullInt64
	LastEventAt            int64
	PendingProductCode     sql.NullString
	PendingBillingCycle    sql.NullString
	PendingQuantity        sql.NullInt64
	PendingEffectiveAt     sql.NullInt64
	PastDueSince           sql.NullInt64
	LastDunningReminderAt  sql.NullInt64
	CreatedAt              int64
	UpdatedAt              int64
}

// SupportNote é uma nota interna de suporte registrada no painel
// administrativo, vinculada à conta do cliente e opcionalmente a uma
// instalação específica. Nunca exposta na API do cliente.
type SupportNote struct {
	ID             string
	AccountID      string
	InstallationID sql.NullString
	InternalUserID string
	Note           string
	CreatedAt      int64
}

// Workflow dos tickets de suporte (docs/portal/portal-comercial.md §11.3):
// open → in_progress → waiting_customer/waiting_support → resolved → closed.
// Tickets resolved sem retorno do cliente fecham em 7 dias; waiting_customer
// sem resposta fecha em 14 dias com reason "abandoned" (job de manutenção).
const (
	TicketStatusOpen            = "open"
	TicketStatusInProgress      = "in_progress"
	TicketStatusWaitingCustomer = "waiting_customer"
	TicketStatusWaitingSupport  = "waiting_support"
	TicketStatusResolved        = "resolved"
	TicketStatusClosed          = "closed"
)

// Prioridade de triagem 1–5 atribuída pela equipe interna:
// 1 = falha sem contorno em processo crítico; 2 = falha sem contorno em
// processo não crítico; 3 = falha sem contorno que não impede operação;
// 4 = falha com contorno; 5 = melhorias/críticas/sugestões.
const (
	TicketPriorityCritical    = 1
	TicketPriorityOperational = 2
	TicketPriorityMinor       = 3
	TicketPriorityWorkaround  = 4
	TicketPrioritySuggestion  = 5
)

const (
	TicketAuthorCustomer = "customer"
	TicketAuthorInternal = "internal"
	TicketAuthorSystem   = "system"
)

// SupportTicket é um chamado de suporte persistido no portal. Tickets de
// visitantes sem conta (account_id NULL) existem na fila interna, mas só são
// acompanhados por e-mail — a API do cliente exige conta autenticada.
type SupportTicket struct {
	ID                    string
	PublicNumber          int64
	AccountID             sql.NullString
	ContactEmail          sql.NullString
	Type                  string
	Subject               string
	Status                string
	Priority              int64
	Locale                sql.NullString
	AssignedTo            sql.NullString
	FirstResponseAt       sql.NullInt64
	ResolvedAt            sql.NullInt64
	ClosedAt              sql.NullInt64
	ClosedReason          sql.NullString
	AnonymizedAt          sql.NullInt64
	CreatedIP             sql.NullString
	UserAgent             sql.NullString
	LastCustomerMessageAt sql.NullInt64
	LastInternalMessageAt sql.NullInt64
	LastActivityAt        int64
	CreatedAt             int64
	UpdatedAt             int64
}

// SupportTicketMessage é uma entrada da linha do tempo do chamado.
// InternalOnly=1 marca nota técnica privada da equipe — filtrada de toda
// resposta da API do cliente e dos e-mails ao cliente.
type SupportTicketMessage struct {
	ID                   string
	TicketID             string
	AuthorKind           string
	AuthorAccountID      sql.NullString
	AuthorInternalUserID sql.NullString
	InternalOnly         int64
	Body                 string
	CreatedAt            int64
}

// SupportAttachment é uma imagem enviada pelo composer (captura de tela
// colada). Antes da mensagem ser criada o vínculo fica só com o autor do
// upload; depois aponta para ticket e mensagem.
type SupportAttachment struct {
	ID             string
	TicketID       sql.NullString
	MessageID      sql.NullString
	OwnerAccountID sql.NullString
	InternalUserID sql.NullString
	Mime           string
	FileName       sql.NullString
	SizeBytes      int64
	Data           []byte
	CreatedAt      int64
}

// SupportTicketFilter restringe a fila interna de chamados.
type SupportTicketFilter struct {
	Status   string
	Priority int64
	Query    string
	Limit    int64
}

// SupportTicketStats agrega a fila para o painel interno: volume por status,
// distribuição de prioridade dos chamados ativos, throughput de 30 dias e
// tempo médio de primeira resposta.
type SupportTicketStats struct {
	Total               int64
	ByStatus            map[string]int64
	ActiveByPriority    map[string]int64
	Opened30d           int64
	Closed30d           int64
	AvgFirstResponseMs  int64
	OldestActiveSeconds int64
}

type BillingWebhookEvent struct {
	EventID         string
	EventType       string
	NotificationID  sql.NullString
	OccurredAt      sql.NullInt64
	PayloadJSON     string
	ProcessedAt     sql.NullInt64
	ProcessingError sql.NullString
	CreatedAt       int64
}

type AuditEvent struct {
	ID                  string
	ActorAccountID      sql.NullString
	ActorInternalUserID sql.NullString
	Action              string
	TargetType          sql.NullString
	TargetID            sql.NullString
	MetadataJSON        string
	IP                  sql.NullString
	CreatedAt           int64
}

type AuditEventFilter struct {
	AccountID      string
	InstallationID string
	Limit          int64
}

type ActivateFreeInstallationParams struct {
	CodeHash     string
	Now          int64
	Installation Installation
	License      License
}

type ReactivateInstallationParams struct {
	CodeHash     string
	Now          int64
	Installation Installation
	License      License
}

type Store interface {
	CountAccounts(ctx context.Context) (int64, error)
	CreateAccount(ctx context.Context, account Account) error
	GetAccountByEmail(ctx context.Context, email string) (Account, error)
	GetAccountByID(ctx context.Context, id string) (Account, error)
	SetTOTPSecret(ctx context.Context, accountID, secret string, updatedAt int64) error
	EnableTOTP(ctx context.Context, accountID string, updatedAt int64) error
	SetAccountLanguage(ctx context.Context, accountID, language string, updatedAt int64) error
	SearchAccounts(ctx context.Context, query string, activeSince int64, limit int64) ([]Account, error)

	CountInternalUsers(ctx context.Context) (int64, error)
	CreateInternalUser(ctx context.Context, user InternalUser) error
	GetInternalUserByEmail(ctx context.Context, email string) (InternalUser, error)
	GetInternalUserByID(ctx context.Context, id string) (InternalUser, error)
	SetInternalTOTPSecret(ctx context.Context, userID, secret string, updatedAt int64) error
	EnableInternalTOTP(ctx context.Context, userID string, updatedAt int64) error
	SetInternalUserActive(ctx context.Context, userID string, active int64, updatedAt int64) error

	CreateInternalSession(ctx context.Context, session InternalSession) error
	GetInternalSessionByTokenHash(ctx context.Context, tokenHash string) (InternalSession, error)
	TouchInternalSession(ctx context.Context, sessionID string, lastUsedAt int64) error
	MarkInternalSessionMFAVerified(ctx context.Context, sessionID string, lastUsedAt int64) error
	DeleteInternalSession(ctx context.Context, sessionID string) error
	DeleteInternalSessionsForUser(ctx context.Context, userID string) error

	CreateAccountSecurityToken(ctx context.Context, token AccountSecurityToken) error
	ConsumeEmailVerificationToken(ctx context.Context, tokenHash string, now int64) (AccountSecurityToken, error)
	ConsumePasswordResetToken(ctx context.Context, tokenHash, passwordHash string, now int64) (AccountSecurityToken, error)
	InvalidateAccountSecurityTokens(ctx context.Context, accountID, tokenType string, now int64) error

	CreateSession(ctx context.Context, session Session) error
	GetSessionByTokenHash(ctx context.Context, tokenHash string) (Session, error)
	TouchSession(ctx context.Context, sessionID string, lastUsedAt int64) error
	MarkSessionMFAVerified(ctx context.Context, sessionID string, lastUsedAt int64) error
	DeleteSession(ctx context.Context, sessionID string) error

	// Navegadores confiáveis (skip de MFA por 30 dias no dispositivo).
	CreateTrustedBrowser(ctx context.Context, browser TrustedBrowser) error
	GetTrustedBrowserByTokenHash(ctx context.Context, tokenHash string) (TrustedBrowser, error)
	TouchTrustedBrowser(ctx context.Context, browserID string, lastUsedAt int64) error
	DeleteTrustedBrowser(ctx context.Context, browserID string) error
	DeleteExpiredTrustedBrowsers(ctx context.Context, now int64) error
	DeleteTrustedBrowsersByAccount(ctx context.Context, accountID string) error

	CreateActivationCode(ctx context.Context, code ActivationCode) error
	ListActivationCodes(ctx context.Context, accountID string, limit int64) ([]ActivationCode, error)
	GetActivationCodeByHash(ctx context.Context, codeHash string) (ActivationCode, error)
	ConsumeActivationCode(ctx context.Context, codeHash string, now int64) (ActivationCode, error)

	CreatePromoKey(ctx context.Context, key PromoKey) error
	GetPromoKeyByHash(ctx context.Context, codeHash string) (PromoKey, error)
	GetPromoKeyByID(ctx context.Context, id string) (PromoKey, error)
	ListPromoKeys(ctx context.Context, limit int64) ([]PromoKey, error)
	RevokePromoKey(ctx context.Context, id string, now int64) error
	// RedeemPromoKey consome atomicamente a chave e grava a concessão — falha
	// com ErrCodeExhausted (expirada/revogada/esgotada) ou ErrNotFound.
	RedeemPromoKey(ctx context.Context, params RedeemPromoKeyParams) (PromoKey, PromoRedemption, error)
	ListAccountPromoRedemptions(ctx context.Context, accountID string, limit int64) ([]PromoRedemption, error)
	// ListInstallationPromoGrants devolve somente concessões que contribuem
	// capacidade neste instante (não expiradas e não revogadas).
	ListInstallationPromoGrants(ctx context.Context, installationID string, now int64) ([]PromoRedemption, error)
	ActivateFreeInstallation(ctx context.Context, params ActivateFreeInstallationParams) (ActivationCode, error)
	ReactivateInstallation(ctx context.Context, params ReactivateInstallationParams) (ActivationCode, error)

	HasActiveFreeInstallation(ctx context.Context, accountID string) (bool, error)
	GetInstallationByFingerprint(ctx context.Context, fingerprint string) (Installation, error)
	ListInstallations(ctx context.Context, accountID string, limit int64) ([]Installation, error)

	GetInstallationByID(ctx context.Context, id string) (Installation, error)
	SearchInstallations(ctx context.Context, query string, limit int64) ([]Installation, error)
	RevokeInstallation(ctx context.Context, installationID, accountID string, now int64) error
	MigrateInstallation(ctx context.Context, installationID, accountID string, now int64, code ActivationCode) error
	CreateInstallation(ctx context.Context, installation Installation) error
	GetInstallationByCredentialHash(ctx context.Context, credentialHash string) (Installation, error)
	TouchInstallation(ctx context.Context, installationID string, serverVersion string, seenAt int64) error
	SetInstallationReportedDevices(ctx context.Context, installationID string, deviceCount int64, reportedAt int64) error

	CreateLicense(ctx context.Context, license License) error
	GetLatestLicense(ctx context.Context, installationID string) (License, error)
	ListLicenses(ctx context.Context, installationID string, limit int64) ([]License, error)

	CreateBillingOrder(ctx context.Context, order BillingOrder) error
	SaveBillingOrder(ctx context.Context, order BillingOrder) error
	GetBillingOrderByID(ctx context.Context, id string) (BillingOrder, error)
	GetBillingOrderByTransactionID(ctx context.Context, transactionID string) (BillingOrder, error)
	ListBillingOrders(ctx context.Context, accountID string, limit int64) ([]BillingOrder, error)

	UpsertBillingSubscription(ctx context.Context, subscription BillingSubscription) error
	GetBillingSubscriptionByID(ctx context.Context, id string) (BillingSubscription, error)
	GetBillingSubscriptionByProviderID(ctx context.Context, providerSubscriptionID string) (BillingSubscription, error)
	ListBillingSubscriptions(ctx context.Context, accountID string, limit int64) ([]BillingSubscription, error)
	ListInstallationBillingSubscriptions(ctx context.Context, installationID string) ([]BillingSubscription, error)

	CreateBillingWebhookEvent(ctx context.Context, event BillingWebhookEvent) error
	GetBillingWebhookEvent(ctx context.Context, eventID string) (BillingWebhookEvent, error)
	MarkBillingWebhookEventProcessed(ctx context.Context, eventID string, processingError string, processedAt int64) error
	// ListBillingWebhookEvents devolve eventos de webhook recentes; quando
	// unprocessedOnly, apenas os sem processed_at (falhas e pendentes).
	ListBillingWebhookEvents(ctx context.Context, unprocessedOnly bool, limit int64) ([]BillingWebhookEvent, error)

	// ListBillingSubscriptionsForMaintenance devolve assinaturas que exigem
	// ação do job de manutenção: mudança agendada vencida (pending_effective_at
	// <= now) ou estado past_due elegível a lembrete de inadimplência.
	ListBillingSubscriptionsForMaintenance(ctx context.Context, now int64) ([]BillingSubscription, error)
	// ListActiveBillingSubscriptions devolve assinaturas nos estados
	// informados — usada por métricas agregadas e pelo job de retenção.
	ListBillingSubscriptionsByStatus(ctx context.Context, statuses []string, limit int64) ([]BillingSubscription, error)

	// MarkAccountDeletionRequested anonimiza os dados pessoais da conta e
	// agenda a retenção fiscal. A operação é atômica com a revogação das
	// sessões da conta.
	MarkAccountDeletionRequested(ctx context.Context, accountID, tombstoneEmail string, requestedAt, retentionUntil int64) error
	// ListAccountsPastRetention devolve contas anonimizadas cujo prazo de
	// retenção legal expirou — candidatas a remoção definitiva em cascata.
	ListAccountsPastRetention(ctx context.Context, now int64, limit int64) ([]Account, error)
	DeleteAccount(ctx context.Context, accountID string) error
	DeleteSessionsByAccount(ctx context.Context, accountID string) error

	CreateSupportNote(ctx context.Context, note SupportNote) error
	ListSupportNotes(ctx context.Context, accountID string, limit int64) ([]SupportNote, error)

	// CreateSupportTicket insere o chamado e devolve o número público
	// sequencial atribuído (sequence no Postgres, contador no Memory).
	CreateSupportTicket(ctx context.Context, ticket SupportTicket) (SupportTicket, error)
	GetSupportTicketByID(ctx context.Context, id string) (SupportTicket, error)
	ListSupportTicketsByAccount(ctx context.Context, accountID string, limit int64) ([]SupportTicket, error)
	AdminListSupportTickets(ctx context.Context, filter SupportTicketFilter) ([]SupportTicket, error)
	// UpdateSupportTicket persiste workflow/prioridade/atribuição/carimbos —
	// campos imutáveis (número, tipo, assunto, criador) são ignorados.
	UpdateSupportTicket(ctx context.Context, ticket SupportTicket) error

	CreateSupportTicketMessage(ctx context.Context, message SupportTicketMessage) error
	ListSupportTicketMessages(ctx context.Context, ticketID string, includeInternal bool) ([]SupportTicketMessage, error)

	CreateSupportAttachment(ctx context.Context, attachment SupportAttachment) error
	GetSupportAttachment(ctx context.Context, id string) (SupportAttachment, error)
	// ListSupportTicketAttachments devolve os metadados das imagens do
	// chamado (sem o conteúdo binário) para montar a linha do tempo.
	ListSupportTicketAttachments(ctx context.Context, ticketID string) ([]SupportAttachment, error)
	// BindSupportAttachment vincula um upload pendente a ticket/mensagem —
	// falha com ErrConflict se já estiver vinculado a outra mensagem.
	BindSupportAttachment(ctx context.Context, attachmentID, ticketID, messageID string) error

	// ListSupportTicketsForAutoClose devolve tickets resolved sem atividade
	// há resolvedCutoff ou waiting_customer sem resposta há abandonedCutoff.
	ListSupportTicketsForAutoClose(ctx context.Context, resolvedCutoff, abandonedCutoff int64) ([]SupportTicket, error)
	// AnonymizeAccountSupportTickets desvincula dados pessoais dos tickets
	// no purge pós-retenção, preservando o conteúdo como base de conhecimento.
	AnonymizeAccountSupportTickets(ctx context.Context, accountID string, now int64) error
	AdminSupportTicketStats(ctx context.Context, now int64) (SupportTicketStats, error)

	// AdminCommercialMetrics agrega métricas comerciais do portal em uma
	// única passada para o painel interno.
	AdminCommercialMetrics(ctx context.Context, now int64) (CommercialMetrics, error)
	// AdminAbuseSignals devolve contadores por conta usados para sinalizar
	// padrões anômalos (instalações, ativações, inadimplência, resgates).
	AdminAbuseSignals(ctx context.Context, now int64) ([]AbuseSignalRow, error)

	CreateAuditEvent(ctx context.Context, event AuditEvent) error
	ListAuditEvents(ctx context.Context, filter AuditEventFilter) ([]AuditEvent, error)
	Close() error
}

// CommercialMetrics agrega os contadores exibidos no painel interno.
type CommercialMetrics struct {
	AccountsTotal            int64
	AccountsVerified         int64
	AccountsNew30d           int64
	InstallationsTotal       int64
	InstallationsActive      int64
	SubscriptionsActive      int64
	SubscriptionsPastDue     int64
	SubscriptionsCanceling   int64
	CapacityCommercial       int64
	OrdersCompleted30d       int64
	RevenueCompleted30dCents int64
	PromoGrantsActive        int64
	DeletionsPending         int64
}

// AbuseSignalRow contém contadores agregados de uma conta para triagem de
// sinais de abuso operacional no painel interno.
type AbuseSignalRow struct {
	AccountID            string
	Email                string
	InstallationsActive  int64
	InstallationsRevoked int64
	Orders30d            int64
	PastDueSubs          int64
	PromoRedemptions30d  int64
	AuditDenied30d       int64
}
