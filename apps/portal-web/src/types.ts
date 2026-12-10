export interface Account {
  id: string;
  email: string;
  display_name: string;
  totp_enabled: boolean;
  email_verified: boolean;
  email_verified_at?: number;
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
