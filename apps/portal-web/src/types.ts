export interface Account {
  id: string;
  email: string;
  display_name: string;
  totp_enabled: boolean;
  email_verified: boolean;
  email_verified_at?: number;
  preferred_language: string;
  created_at: number;
}

export interface PortalSessionResponse {
  account: Account;
  mfa_verified: boolean;
  mfa_setup_required: boolean;
  session_expires_at: number;
}

export interface MFASetupResponse {
  secret: string;
  otpauth_url?: string;
}

export interface ActivationCodeInfo {
  id: string;
  label?: string;
  expires_at: number;
  max_uses: number;
  use_count: number;
  revoked_at?: number;
  created_at: number;
}

export interface ActivationCodeListResponse {
  activation_codes: ActivationCodeInfo[];
}

export interface CreatedActivationCode {
  id: string;
  code: string;
  label?: string;
  expires_at: number;
  max_uses: number;
}

export interface InstallationLicenseSummary {
  license_id: string;
  plan: string;
  device_limit: number;
  license_version: number;
  status: string;
  issued_at: number;
  expires_at: number;
}

export interface InstallationInfo {
  id: string;
  name: string;
  public_url?: string;
  server_version?: string;
  fingerprint: string;
  plan: string;
  device_limit: number;
  status: string;
  activated_at: number;
  last_seen_at: number;
  revoked_at?: number;
  created_at: number;
  updated_at: number;
  latest_license?: InstallationLicenseSummary;
}

export interface InstallationListResponse {
  installations: InstallationInfo[];
}

export interface MigrationCodeResponse {
  id: string;
  code: string;
  label?: string;
  expires_at: number;
  max_uses: number;
}

export interface InstallationActionResponse {
  ok: boolean;
  installation_id: string;
  status: string;
  revoked_at: number;
  migration_code?: MigrationCodeResponse;
}

export interface DownloadArtifact {
  id: string;
  product: string;
  name: string;
  description: string;
  version: string;
  os: string;
  arch: string;
  channel: string;
  file_name: string;
  content_type: string;
  size_bytes: number;
  sha256: string;
  released_at?: string;
}

export interface DownloadArtifactListResponse {
  generated_at?: string;
  artifacts: DownloadArtifact[];
}

export interface BillingProduct {
  code: string;
  name: string;
  description: string;
  unit_capacity: number;
  max_quantity: number;
  currency: string;
  monthly_amount_cents: number;
  annual_amount_cents: number;
  unlimited?: boolean;
  replaces_installation_subscriptions?: boolean;
}

export interface BillingCatalogResponse {
  currency: string;
  products: BillingProduct[];
  provider: string;
  provider_environment: string;
  checkout_available: boolean;
  checkout_unavailable_reason?: string;
}

export interface BillingInstallationCapacity {
  id: string;
  name: string;
  status: string;
  plan: string;
  free_capacity: number;
  commercial_capacity: number;
  total_capacity: number;
  unlimited?: boolean;
}

export interface BillingPendingChange {
  product_code: string;
  billing_cycle: string;
  quantity: number;
  effective_at?: number;
}

export interface BillingSubscription {
  id: string;
  installation_id: string;
  order_id?: string;
  product_code: string;
  billing_cycle: string;
  quantity: number;
  unit_capacity: number;
  capacity: number;
  status: string;
  provider: string;
  provider_subscription_id?: string;
  cancel_at_period_end: boolean;
  contributes_capacity: boolean;
  pending_change?: BillingPendingChange;
  current_period_start?: number;
  current_period_end?: number;
  canceled_at?: number;
  created_at: number;
  updated_at: number;
}

export interface BillingPayment {
  id: string;
  status: string;
  total_cents: number;
  currency: string;
  subscription_id?: string;
  product_code?: string;
  billing_cycle?: string;
  invoice_number?: string;
  billed_at?: number;
  created_at: number;
}

export interface BillingPaymentsResponse {
  payments: BillingPayment[];
}

export interface BillingSubscriptionChangeResponse {
  ok: boolean;
  applied: "immediately" | "scheduled";
  subscription: BillingSubscription;
}

export interface AccountDeletionResponse {
  ok: boolean;
  deletion_requested_at: number;
  retention_until: number;
}

export interface BillingOrder {
  id: string;
  installation_id: string;
  product_code: string;
  billing_cycle: string;
  quantity: number;
  unit_capacity: number;
  capacity: number;
  amount_cents: number;
  currency: string;
  status: string;
  provider: string;
  provider_transaction_id?: string;
  checkout_url?: string;
  created_at: number;
  updated_at: number;
}

export interface BillingOverviewResponse {
  installations: BillingInstallationCapacity[];
  subscriptions: BillingSubscription[];
  orders: BillingOrder[];
}

export interface BillingCheckoutResponse {
  order: BillingOrder;
  checkout_url: string;
}

export interface PromoGrant {
  id: string;
  key_id: string;
  installation_id: string;
  product_code: string;
  capacity: number;
  redeemed_at: number;
  expires_at: number;
  revoked_at?: number;
  status: "active" | "expired" | "revoked";
  benefit: string;
  unlimited: boolean;
  installation_name: string;
}

export interface PromoGrantsResponse {
  grants: PromoGrant[];
}

export interface PromoRedeemResponse {
  status: string;
  grant: PromoGrant;
  benefit: string;
  capacity: number;
  unlimited: boolean;
  installation_id: string;
}

export interface BillingCheckoutConfigResponse {
  provider: string;
  provider_environment: string;
  checkout_available: boolean;
  checkout_unavailable_reason?: string;
  paddle_client_token: string;
}

export interface InternalAdminUser {
  id: string;
  email: string;
  display_name: string;
  role: "viewer" | "operator";
  totp_enabled: boolean;
  can_revoke: boolean;
  created_at: number;
}

export interface InternalAdminSessionResponse {
  internal_user: InternalAdminUser;
  mfa_verified: boolean;
  mfa_setup_required: boolean;
  session_expires_at: number;
  authenticated: boolean;
  admin_area: boolean;
  can_revoke: boolean;
}

export interface AdminAccountSummary {
  id: string;
  email: string;
  display_name: string;
  totp_enabled: boolean;
  email_verified: boolean;
  email_verified_at?: number;
  is_active: boolean;
  created_at: number;
  updated_at: number;
  installation_count?: number;
  active_installation_count?: number;
}

export interface AdminInstallationInfo extends InstallationInfo {
  account_id: string;
  base_plan: string;
  base_device_limit: number;
  free_capacity: number;
  commercial_capacity: number;
  unlimited: boolean;
  reported_device_count?: number;
  devices_reported_at?: number;
  account_email?: string;
  account_display_name?: string;
}

export interface AdminLicenseInfo {
  id: string;
  account_id: string;
  installation_id: string;
  plan: string;
  device_limit: number;
  license_version: number;
  status: string;
  issued_at: number;
  expires_at: number;
  created_at: number;
  updated_at: number;
}

export interface AdminAuditEvent {
  id: string;
  action: string;
  actor_account_id?: string;
  actor_internal_user_id?: string;
  target_type?: string;
  target_id?: string;
  metadata: unknown;
  ip?: string;
  created_at: number;
}

export interface AdminAccountSearchResponse {
  accounts: AdminAccountSummary[];
}

export interface AdminInstallationSearchResponse {
  installations: AdminInstallationInfo[];
}

export interface AdminAccountDetailResponse {
  account: AdminAccountSummary;
  installations: AdminInstallationInfo[];
  subscriptions: BillingSubscription[];
  orders: BillingOrder[];
  audit_events: AdminAuditEvent[];
}

export interface AdminInstallationDetailResponse {
  installation: AdminInstallationInfo;
  account: AdminAccountSummary;
  licenses: AdminLicenseInfo[];
  subscriptions: BillingSubscription[];
  orders: BillingOrder[];
  audit_events: AdminAuditEvent[];
}

export interface AdminBackupStatusFile {
  timestamp: string;
  result: string;
  file: string;
  bytes: number;
  daily_copy: number;
  trigger: string;
  requested_by: string;
  error: string;
}

export interface AdminBackupStatusResponse {
  configured: boolean;
  last_backup: AdminBackupStatusFile | null;
  manual_pending: boolean;
}

export interface AdminPromoKey {
  id: string;
  product_code: string;
  unit_quantity: number;
  grant_days: number;
  redeem_by: number;
  max_uses: number;
  use_count: number;
  status: "active" | "redeemed" | "expired" | "revoked";
  label?: string;
  reason?: string;
  revoked_at?: number;
  created_by?: string;
  created_at: number;
}

export interface AdminPromoKeyListResponse {
  keys: AdminPromoKey[];
}

export interface AdminPromoKeyCreated extends AdminPromoKey {
  code: string;
}

export interface AdminPromoKeyCreateResponse {
  keys: AdminPromoKeyCreated[];
  codes: string[];
}

export interface AdminMetricsResponse {
  accounts_total: number;
  accounts_verified: number;
  accounts_new_30d: number;
  installations_total: number;
  installations_active: number;
  subscriptions_active: number;
  subscriptions_past_due: number;
  subscriptions_canceling: number;
  capacity_commercial: number;
  orders_completed_30d: number;
  revenue_completed_30d_cents: number;
  promo_grants_active: number;
  deletions_pending: number;
  mrr_cents_estimate: number;
  currency: string;
}

export interface AdminAbuseSignalItem {
  account_id: string;
  email?: string;
  installations_active: number;
  installations_revoked: number;
  orders_30d: number;
  past_due_subs: number;
  promo_redemptions_30d: number;
  audit_denied_30d: number;
  signals: string[];
}

export interface AdminAbuseSignalsResponse {
  accounts_flagged: number;
  accounts_scanned: number;
  items: AdminAbuseSignalItem[];
}

export interface AdminSupportNote {
  id: string;
  account_id: string;
  installation_id?: string;
  internal_user_id: string;
  author_email?: string;
  note: string;
  created_at: number;
}

export interface AdminSupportNotesResponse {
  notes: AdminSupportNote[];
}

export interface AdminWebhookEvent {
  event_id: string;
  event_type: string;
  notification_id?: string;
  occurred_at?: number;
  processed: boolean;
  processed_at?: number;
  processing_error?: string;
  created_at: number;
}

export interface AdminWebhookEventsResponse {
  events: AdminWebhookEvent[];
}

// Tickets de suporte (cliente e painel interno).

export type SupportTicketStatus = "open" | "in_progress" | "waiting_customer" | "waiting_support" | "resolved" | "closed";

export interface SupportTicket {
  id: string;
  number: number;
  type: string;
  subject: string;
  status: SupportTicketStatus;
  created_at: number;
  updated_at: number;
  last_activity_at: number;
  closed_at?: number;
  // Campos operacionais — presentes apenas na visão interna.
  priority?: number;
  account_id?: string;
  contact_email?: string;
  assigned_to?: string;
  assigned_to_email?: string;
  closed_reason?: string;
  first_response_at?: number;
  resolved_at?: number;
  created_ip?: string;
  user_agent?: string;
  anonymized?: boolean;
  account_email?: string;
  account_name?: string;
}

export interface SupportTicketAttachment {
  id: string;
  mime: string;
  file_name?: string;
  size_bytes: number;
  url: string;
  message_id?: string;
}

export interface SupportTicketMessage {
  id: string;
  author_kind: "customer" | "internal" | "system";
  author_name?: string;
  internal_only?: boolean;
  body: string;
  created_at: number;
  attachments?: SupportTicketAttachment[];
}

export interface SupportTicketListResponse {
  tickets: SupportTicket[];
}

export interface SupportTicketDetailResponse {
  ticket: SupportTicket;
  messages: SupportTicketMessage[];
  account?: { id: string; email: string; display_name: string };
}

export interface SupportTicketCreateResponse {
  ticket: SupportTicket;
}

export interface SupportTicketMessageResponse {
  message: SupportTicketMessage;
  ticket: SupportTicket;
}

export interface SupportAttachmentUploadResponse {
  attachment: SupportTicketAttachment;
}

export interface AdminSupportTicketStatsResponse {
  total: number;
  by_status: Record<string, number>;
  active_by_priority: Record<string, number>;
  opened_30d: number;
  closed_30d: number;
  avg_first_response_ms: number;
  oldest_active_seconds: number;
}
