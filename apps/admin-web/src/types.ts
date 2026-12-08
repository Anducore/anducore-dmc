export interface User {
  id: string;
  username: string;
  email: string;
  display_name: string;
  role: "admin" | "operator" | "viewer";
  totp_enabled: boolean;
  created_at: number;
}

export interface BootstrapStatus {
  needs_setup: boolean;
}

export interface HealthResponse {
  status: "ok" | "unavailable";
  database: "ok" | "error";
  version: string;
}

export interface SessionResponse {
  user: User;
  mfa_verified: boolean;
  mfa_setup_required: boolean;
  expires_at: number;
}

export interface MFASetupStartResponse {
  secret: string;
  otpauth_url: string;
}

export interface Device {
  id: string;
  name: string;
  status: "pending" | "online" | "offline" | "disabled";
  hostname?: string;
  os_type?: string;
  os_version?: string;
  agent_version?: string;
  last_seen_at?: number;
  created_at: number;
}

export interface DevicesResponse {
  devices: Device[];
}

export interface EnrollmentCodeResponse {
  id: string;
  code: string;
  label: string;
  expires_at: number;
  max_uses: number;
}

export interface AuditEvent {
  id: string;
  actor_user_id?: string;
  action: string;
  target_type?: string;
  target_id?: string;
  metadata_json: string;
  created_at: number;
}

export interface AuditEventsResponse {
  audit_events: AuditEvent[];
}
