export interface User {
  id: string;
  username: string;
  email: string;
  display_name: string;
  role: "admin" | "manager" | "operator" | "viewer";
  totp_enabled: boolean;
  is_active: boolean;
  last_login_at?: number;
  created_at: number;
}

export interface UserResponse {
  user: User;
}

export interface UsersResponse {
  users: User[];
}

export interface BootstrapStatus {
  needs_setup: boolean;
}

export interface UserInterfacePreferencesResponse {
  preferences: {
    language: "pt-BR" | "en";
    theme: "dark" | "light" | "system";
    open_devices_in_new_tab?: boolean;
    dashboard_shortcuts?: string[];
  };
}

export interface ServerSettings {
  agent_auto_update: boolean;
  remote_access_consent_mode: "disabled" | "notify" | "consent";
  remote_access_consent_timeout_seconds: number;
}

export interface ServerSettingsResponse {
  settings: ServerSettings;
}

export interface ServerUpdateInfo {
  schema: string;
  artifact_id: string;
  os_type: string;
  arch: string;
  version: string;
  file_name: string;
  size_bytes: number;
  sha256: string;
  signature: string;
  released_at?: string;
  download_path: string;
  contract_version?: string;
  contract_url?: string;
}

export interface ServerUpdateState {
  status: "unknown" | "current" | "available" | "downloading" | "installing" | "failed" | "unsupported";
  supported: boolean;
  current_version: string;
  platform_os?: string;
  platform_arch?: string;
  last_checked_at?: number;
  last_error?: string;
  update?: ServerUpdateInfo;
  started_at?: number;
  progress_stage?: "download" | "verify" | "backup" | "install" | string;
  downloaded_bytes?: number;
  progress_updated_at?: number;
  last_completed_version?: string;
  last_completed_at?: number;
  accepted_contract_version?: string;
  contract_changed?: boolean;
}

export interface ServerUpdateResponse {
  server_update: ServerUpdateState;
}

export interface LicenseStatus {
  status: "unactivated" | "valid" | "grace" | "expired" | "revoked" | "unmanaged";
  activation_required: boolean;
  renewal_due: boolean;
  grace_ends_at?: number;
  seconds_until_end?: number;
  installation_id?: string;
  account_id?: string;
  license_id?: string;
  plan?: string;
  device_limit: number;
  free_device_limit?: number;
  paid_device_limit?: number;
  devices_used: number;
  devices_available: number;
  license_version?: number;
  issued_at?: number;
  expires_at?: number;
  subscription_ends_at?: number;
  last_validated_at?: number;
  last_renewal_at?: number;
  last_error?: string;
  portal_url: string;
  public_key_configured: boolean;
}

export interface LicenseStatusResponse {
  license_status: LicenseStatus;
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

export interface DeviceGroupSummary {
  id: string;
  name: string;
}

export interface Device {
  id: string;
  name: string;
  status: "pending" | "online" | "offline" | "disabled";
  hostname?: string;
  os_type?: string;
  os_version?: string;
  os_arch?: string;
  agent_version?: string;
  last_seen_at?: number;
  last_logged_in_user?: string;
  groups?: DeviceGroupSummary[];
  created_at: number;
}

export interface DevicesResponse {
  devices: Device[];
}

export interface DeviceGroup {
  id: string;
  name: string;
  description: string;
  member_count: number;
  device_ids: string[];
  created_by?: string;
  created_at: number;
  updated_at: number;
}

export interface DeviceGroupsResponse {
  groups: DeviceGroup[];
}

export interface DeviceGroupResponse {
  group: DeviceGroup;
}


export type UInt64JSON = number | string;

export interface DeviceInventoryDisk {
  name?: string;
  mountPoint?: string;
  fileSystem?: string;
  totalBytes?: UInt64JSON;
  freeBytes?: UInt64JSON;
}

export interface DeviceNetworkInterface {
  name?: string;
  macAddress?: string;
  mtu?: number;
  isUp?: boolean;
  addresses?: string[];
  ipv4Addresses?: string[];
  ipv6Addresses?: string[];
}

export interface DeviceStorageDevice {
  name?: string;
  devicePath?: string;
  mediaType?: "hdd" | "ssd" | "nvme" | "emmc" | "other" | "unknown" | string;
  busType?: string;
  sizeBytes?: UInt64JSON;
  mountPoints?: string[];
}

export interface DeviceDisplay {
  name?: string;
  resolutionWidth?: number;
  resolutionHeight?: number;
  refreshRateMillihertz?: number;
  primary?: boolean;
  state?: string;
  deviceName?: string;
  positionX?: number;
  positionY?: number;
  dpiX?: number;
  dpiY?: number;
  scalePercent?: number;
}

export interface DeviceService {
  name?: string;
  displayName?: string;
  state?: string;
  startType?: string;
}

export interface DeviceHardwareComponent {
  category?: string;
  name?: string;
  manufacturer?: string;
  model?: string;
  serialNumber?: string;
  location?: string;
  status?: string;
  connection?: string;
  properties?: Record<string, string>;
}

export interface DeviceHardwareInventory {
  collectedAtMs?: UInt64JSON;
  collectionState?: "ok" | "partial" | "unavailable" | "unsupported" | string;
  missingSources?: string[];
  components?: DeviceHardwareComponent[];
}

export interface DeviceStartupProgram {
  id?: string;
  name?: string;
  command?: string;
  scope?: string;
  mechanism?: string;
  location?: string;
  user?: string;
  enabled?: boolean;
  canToggle?: boolean;
}

export interface DeviceStartupProgramInventory {
  collectedAtMs?: UInt64JSON;
  collectionState?: "ok" | "partial" | "unavailable" | "unsupported" | string;
  missingSources?: string[];
  items?: DeviceStartupProgram[];
}

export interface DeviceInventory {
  timestampMs?: UInt64JSON;
  architecture?: string;
  cpuModel?: string;
  cpuLogicalCores?: number;
  memoryTotalBytes?: UInt64JSON;
  uptimeSeconds?: UInt64JSON;
  disks?: DeviceInventoryDisk[];
  networkInterfaces?: DeviceNetworkInterface[];
  storageDevices?: DeviceStorageDevice[];
  displays?: DeviceDisplay[];
  services?: DeviceService[];
  hardware?: DeviceHardwareInventory;
  startupPrograms?: DeviceStartupProgramInventory;
}

export interface StartupProgramOperation {
  id: string;
  state: "running" | "completed" | "failed" | "unsupported" | string;
  program_id: string;
  operation: "enable" | "disable" | string;
  error?: string;
  program?: DeviceStartupProgram;
  created_at?: number;
  completed_at?: number;
  timestamp_ms?: number;
}

export interface StartupProgramOperationResponse {
  operation: StartupProgramOperation;
}

export interface DeviceLockOperation {
  id: string;
  device_id: string;
  state: "running" | "completed" | "partial" | "failed" | "unsupported" | string;
  action: "lock" | "unlock" | string;
  error?: string;
  detail?: string;
  mechanism?: string;
  targeted_sessions: number;
  affected_sessions: number;
  created_at: number;
  completed_at?: number;
}

export interface DeviceLockOperationResponse {
  operation: DeviceLockOperation;
}

export interface LogQueryFilters {
  since_ms: number;
  until_ms: number;
  channels: string[];
  severities: string[];
  max_entries: number;
}

export interface LogQueryEntry {
  channel: string;
  source: string;
  severity: string;
  timestamp_ms: number;
  message: string;
  event_id?: string;
  category?: string;
  computer?: string;
  record_id?: string;
  process_id?: string;
}

export interface LogQuery {
  id: string;
  device_id: string;
  state: "running" | "completed" | "failed" | "unsupported" | string;
  error?: string;
  filters: LogQueryFilters;
  entries?: LogQueryEntry[];
  truncated: boolean;
  scanned_entries: number;
  warnings?: string[];
  created_at: number;
  completed_at?: number;
}

export interface LogQueryResponse {
  query: LogQuery;
}

export interface LogQueriesResponse {
  queries: LogQuery[];
}

export interface DeviceDiskUsage {
  mountPoint?: string;
  totalBytes?: UInt64JSON;
  freeBytes?: UInt64JSON;
  usedPercent?: number;
}

export interface DeviceGpuMetrics {
  name?: string;
  vendor?: string;
  deviceType?: "gpu" | "npu" | string;
  utilizationPercent?: number;
  utilizationSupported?: boolean;
  memoryTotalBytes?: UInt64JSON;
  memoryUsedBytes?: UInt64JSON;
  memorySupported?: boolean;
}

export interface DeviceProcessMetrics {
  pid?: number;
  name?: string;
  cpuPercent?: number;
  memoryBytes?: UInt64JSON;
  username?: string;
}

export interface DeviceThermalZone {
  name?: string;
  temperatureMillicelsius?: UInt64JSON | number;
}

export interface DeviceMetrics {
  timestampMs?: UInt64JSON;
  cpuUsagePercent?: number;
  memoryTotalBytes?: UInt64JSON;
  memoryUsedBytes?: UInt64JSON;
  memoryUsedPercent?: number;
  disks?: DeviceDiskUsage[];
  networkRxBytesPerSec?: UInt64JSON;
  networkTxBytesPerSec?: UInt64JSON;
  gpus?: DeviceGpuMetrics[];
  topProcesses?: DeviceProcessMetrics[];
  thermalZones?: DeviceThermalZone[];
}

export interface DeviceUserSession {
  username?: string;
  domain?: string;
  sessionId?: string;
  state?: "active" | "disconnected" | "other" | "unknown";
  sessionType?: string;
  logonTimeMs?: UInt64JSON;
}

export interface DeviceUserSessionsReport {
  timestampMs?: UInt64JSON;
  collectionState?: "ok" | "partial" | "unavailable" | "unsupported";
  lastLoggedInUser?: string;
  sessions?: DeviceUserSession[];
  supportsDisconnectedSessions?: boolean;
}

export interface DeviceDetailResponse {
  device: Device;
  inventory: DeviceInventory | null;
  latest_metrics: DeviceMetrics | null;
  metrics: DeviceMetrics[];
  user_sessions: DeviceUserSessionsReport | null;
}

export interface DeviceNote {
  id: string;
  device_id: string;
  content: string;
  created_by_user_id: string;
  created_by_username: string;
  created_by_display_name: string;
  updated_by_user_id?: string;
  updated_by_username?: string;
  updated_by_display_name?: string;
  created_at: number;
  updated_at: number;
}

export interface DeviceNotesResponse {
  notes: DeviceNote[];
}

export interface DeviceNoteResponse {
  note: DeviceNote;
}

export interface EnrollmentCodeResponse {
  id: string;
  code: string;
  label: string;
  expires_at: number;
  max_uses: number;
}

export interface EnrollmentCode {
  id: string;
  revealable?: boolean;
  label?: string;
  expires_at: number;
  max_uses: number;
  use_count: number;
  revoked_at?: number;
  created_at: number;
}

export interface EnrollmentCodesResponse {
  enrollment_codes: EnrollmentCode[];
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

export interface AgentUpdateInfo {
  os_type: string;
  arch: string;
  version: string;
  size_bytes: number;
  sha256: string;
  minimum_agent_version: string;
}

export interface CurrentAgentUpdateResponse {
  update: AgentUpdateInfo | null;
  updates?: AgentUpdateInfo[];
}

export interface AgentUpdateRequestResponse {
  status: string;
  device_id: string;
  target_version: string;
  requested_at: number;
}

export interface CommandExecutionAcceptedResponse {
  command_id: string;
  status: "running";
  created_at: number;
  timeout_seconds: number;
}

export interface CommandExecutionResponse {
  command_id: string;
  status: "running" | "completed" | "failed" | "timeout" | "unsupported";
  created_at: number;
  completed_at?: number;
  stdout_base64?: string;
  stderr_base64?: string;
  exit_code?: number;
  error?: string;
  duration_ms?: number;
  timestamp_ms?: number;
  stdout_truncated?: boolean;
  stderr_truncated?: boolean;
}

export interface DeviceFileEntry {
  name: string;
  path: string;
  is_dir: boolean;
  size_bytes: number;
  modified_at_ms: number;
  mode?: string;
  is_symlink?: boolean;
}

export interface DeviceFileListResponse {
  state: "ok" | "failed" | "unsupported";
  error?: string;
  path: string;
  parent_path?: string;
  entries: DeviceFileEntry[];
  truncated?: boolean;
}

export interface DeviceFileOperationResponse {
  state: "ok" | "failed" | "unsupported";
  error?: string;
  path: string;
}

export type DeviceFilePolicyMode = "unrestricted" | "allowlist" | "denylist";

export interface DeviceFileAccessRule {
  mode: DeviceFilePolicyMode;
  roots: string[];
}

export interface DeviceFilePolicy {
  device_id: string;
  read: DeviceFileAccessRule;
  write: DeviceFileAccessRule;
  updated_at?: number;
}

export interface DeviceFilePolicyResponse {
  policy: DeviceFilePolicy;
}

export type DeviceFileAccessGrantRole = "operator" | "viewer";
export type DeviceFileAccessGrantAccess = "read" | "write";

export interface DeviceFileAccessGrant {
  id: string;
  device_id: string;
  role: DeviceFileAccessGrantRole;
  access: DeviceFileAccessGrantAccess;
  roots: string[];
  created_at: number;
  updated_at: number;
}

export interface DeviceFileAccessGrantsResponse {
  grants: DeviceFileAccessGrant[];
}

export interface DeviceFileAccessGrantResponse {
  grant: DeviceFileAccessGrant;
}

export type FileAccessOverrideAccess = "deny" | "read" | "write";
export type FileAccessOverrideScopeType = "device_group" | "device";

export interface FileAccessOverride {
  id: string;
  user_id: string;
  username: string;
  display_name: string;
  user_role: User["role"];
  scope_type: FileAccessOverrideScopeType;
  scope_id: string;
  scope_name: string;
  access: FileAccessOverrideAccess;
  created_by?: string;
  created_at: number;
  updated_at: number;
}

export interface FileAccessOverridesResponse {
  overrides: FileAccessOverride[];
}

export interface FileAccessOverrideResponse {
  override: FileAccessOverride;
}

export type RemoteAccessPermission = "terminal" | "command" | "desktop" | "unattended";
export type RemoteAccessOverrideAccess = "deny" | "allow";

export interface RemoteAccessGrant {
  id: string;
  device_id: string;
  device_name: string;
  role: "operator";
  permission: RemoteAccessPermission;
  created_at: number;
  updated_at: number;
}

export interface RemoteAccessGrantsResponse {
  grants: RemoteAccessGrant[];
}

export interface RemoteAccessGrantResponse {
  grant: RemoteAccessGrant;
}

export interface RemoteAccessOverride {
  id: string;
  user_id: string;
  username: string;
  display_name: string;
  user_role: User["role"];
  scope_type: FileAccessOverrideScopeType;
  scope_id: string;
  scope_name: string;
  permission: RemoteAccessPermission;
  access: RemoteAccessOverrideAccess;
  created_by?: string;
  created_at: number;
  updated_at: number;
}

export interface RemoteAccessOverridesResponse {
  overrides: RemoteAccessOverride[];
}

export interface RemoteAccessOverrideResponse {
  override: RemoteAccessOverride;
}

export interface DeviceGroupConsentPolicyOverride {
  group_id: string;
  group_name: string;
  consent_mode: "disabled" | "notify" | "consent";
  consent_timeout_seconds: number | null;
  created_at: number;
  updated_at: number;
}

export interface DeviceConsentPolicyResponse {
  policy: {
    inherited: boolean;
    source: "device" | "group" | "global";
    effective: { consent_mode: "disabled" | "notify" | "consent"; consent_timeout_seconds: number };
    override?: { consent_mode: "disabled" | "notify" | "consent"; consent_timeout_seconds: number | null; created_at: number; updated_at: number };
    group?: DeviceGroupConsentPolicyOverride;
  };
  global: { consent_mode: "disabled" | "notify" | "consent"; consent_timeout_seconds: number };
}

export interface DeviceGroupConsentPolicyResponse {
  policy: {
    inherited: boolean;
    override?: DeviceGroupConsentPolicyOverride;
  };
  global: { consent_mode: "disabled" | "notify" | "consent"; consent_timeout_seconds: number };
}

export interface UninstallPasswordView {
  active: boolean;
  created_at?: number;
  updated_at?: number;
}

export interface UninstallProtectionGlobalResponse {
  global: UninstallPasswordView;
}

export interface GroupUninstallPasswordResponse {
  protection: UninstallPasswordView;
}

export interface DeviceUninstallProtectionResponse {
  protection: {
    protected: boolean;
    sources: { global: boolean; groups: string[]; device: boolean };
    override?: UninstallPasswordView;
  };
}

export interface RemoteUninstallOperation {
  id: string;
  device_id: string;
  state: "sent" | "started" | "failed";
  error?: string;
  created_at: number;
  completed_at?: number;
}

export interface DeviceRemoteAccessResponse {
  device_id: string;
  access: Record<RemoteAccessPermission, {
    allowed: boolean;
    source: string;
    effective_access: "allow" | "deny";
    supported?: boolean;
  }>;
}

export interface DiskScanNode {
  name: string;
  path: string;
  is_dir: boolean;
  size_bytes: number;
  file_count: number;
  dir_count: number;
  error_count: number;
  other_size_bytes?: number;
  other_file_count?: number;
  other_dir_count?: number;
  other_error_count?: number;
  children_truncated?: boolean;
  children?: DiskScanNode[];
}

export interface DiskScan {
  id: string;
  device_id: string;
  path: string;
  state: "running" | "cancelling" | "completed" | "failed" | "cancelled" | string;
  error?: string;
  current_path?: string;
  max_depth: number;
  max_entries: number;
  max_children: number;
  entries_scanned: number;
  bytes_scanned: number;
  scan_errors: number;
  total_size_bytes: number;
  total_files: number;
  total_dirs: number;
  truncated: boolean;
  created_at: number;
  started_at: number;
  completed_at?: number;
  root?: DiskScanNode;
}

export interface DiskScanResponse {
  scan: DiskScan;
}

export interface DiskScansResponse {
  scans: DiskScan[];
}

export interface SpeedTest {
  id: string;
  device_id: string;
  state: "starting" | "download" | "upload" | "cancelling" | "completed" | "failed" | "cancelled" | string;
  error?: string;
  duration_seconds: number;
  max_direction_bytes: number;
  include_download: boolean;
  include_upload: boolean;
  latency_ms: number;
  download_bytes: number;
  download_duration_ms: number;
  download_bytes_per_sec: number;
  upload_bytes: number;
  upload_duration_ms: number;
  upload_bytes_per_sec: number;
  created_at: number;
  started_at: number;
  completed_at?: number;
}

export interface SpeedTestResponse {
  test: SpeedTest;
}

export interface SpeedTestsResponse {
  tests: SpeedTest[];
}

export interface BrowserFileUploadResponse {
  state: "ok";
  path: string;
  size_bytes: number;
  sha256: string;
}

export interface FileTransfer {
  id: string;
  source_device_id: string;
  target_device_id: string;
  source_path: string;
  target_path: string;
  overwrite: boolean;
  collision_strategy?: "fail" | "overwrite" | "rename" | string;
  state: "queued" | "running" | "completed" | "failed" | "cancelled" | string;
  stage: string;
  error?: string;
  size_bytes: number;
  transferred_bytes: number;
  sha256?: string;
  copy_job_id?: string;
  created_at: number;
  started_at: number;
  completed_at?: number;
}


export interface FileCopyJob {
  id: string;
  source_device_id: string;
  target_device_id: string;
  source_path: string;
  target_path: string;
  overwrite: boolean;
  collision_strategy?: "fail" | "overwrite" | "rename" | string;
  incompatible_name_strategy?: "skip" | "rename" | string;
  state: "queued" | "running" | "completed" | "failed" | "cancelled" | string;
  stage: string;
  error?: string;
  total_directories: number;
  completed_directories: number;
  failed_directories: number;
  total_files: number;
  completed_files: number;
  failed_files: number;
  cancelled_files: number;
  active_files: number;
  skipped_entries: number;
  total_bytes: number;
  transferred_bytes: number;
  created_at: number;
  started_at: number;
  completed_at?: number;
}

export interface FileDeleteJob {
  id: string;
  device_id: string;
  path: string;
  state: "queued" | "running" | "completed" | "failed" | "cancelled" | string;
  stage: string;
  error?: string;
  entries_processed: number;
  entries_discovered: number;
  current_path?: string;
  cancel_requested: boolean;
  created_at: number;
  started_at?: number;
  completed_at?: number;
  updated_at: number;
}

export interface FileDeleteJobResponse {
  delete_job: FileDeleteJob;
}

export interface FileDeleteJobsResponse {
  delete_jobs: FileDeleteJob[];
}

export interface FileCopyJobResponse {
  copy_job: FileCopyJob;
}

export interface FileCopyJobsResponse {
  copy_jobs: FileCopyJob[];
}

export interface FileTransferResponse {
  transfer: FileTransfer;
}

export interface FileTransfersResponse {
  transfers: FileTransfer[];
}

export interface BackupVerificationResponse {
  valid: boolean;
  created_at: number;
  server_version: string;
  database_size_bytes: number;
  database_sha256: string;
  schema_migrations: string[];
}

export interface BackupImportResponse {
  restored: boolean;
  created_at: number;
  server_version: string;
  database_size_bytes: number;
  database_sha256: string;
  schema_migrations: string[];
  config_applied: boolean;
  agents_disconnected: boolean;
}

export interface RemoteDeploymentCapabilities {
  windows_msi_available: boolean;
  linux_deb_available: Record<string, boolean>;
  update_root: string;
}

export interface RemoteDeployment {
  id: string;
  label?: string;
  server_url: string;
  status: "pending" | "running" | "succeeded" | "partial" | "failed" | "interrupted" | "canceled";
  total_targets: number;
  succeeded_targets: number;
  failed_targets: number;
  created_at: number;
  started_at?: number;
  finished_at?: number;
}

export interface RemoteDeploymentsResponse {
  deployments: RemoteDeployment[];
}

export interface RemoteDeploymentTarget {
  id: string;
  host: string;
  os_type: string;
  port: number;
  username: string;
  auth_method: string;
  protocol?: string;
  ssh_host_key_sha256?: string;
  status: "pending" | "running" | "succeeded" | "failed" | "interrupted" | "canceled";
  stage: string;
  detail?: string;
  started_at?: number;
  finished_at?: number;
}

export interface RemoteDeploymentDetailResponse {
  deployment: RemoteDeployment;
  targets: RemoteDeploymentTarget[];
}

export interface PasswordResetStatusResponse {
  email_available: boolean;
}

export interface RevealedEnrollmentCodeResponse {
  id: string;
  code: string;
  expires_at: number;
}

export interface DesktopCapture {
  id: string;
  device_id: string;
  state: "running" | "completed" | "failed" | "unsupported";
  error?: string;
  mechanism?: string;
  image_format?: string;
  image_bytes?: number;
  width?: number;
  height?: number;
  source_width?: number;
  source_height?: number;
  capture_duration_ms?: number;
  encode_duration_ms?: number;
  warnings?: string[];
  created_at: number;
  completed_at?: number;
}

export interface DesktopCaptureResponse {
  capture: DesktopCapture;
}

export interface DesktopCaptureCapabilities {
  state: string;
  error?: string;
  session_type?: string;
  session_username?: string;
  desktop_environment?: string;
  distro_id?: string;
  available_methods?: string[];
  gnome_screenshot_installed: boolean;
  apt_available: boolean;
  can_install_gnome_screenshot: boolean;
}

export interface DesktopCaptureCapabilitiesResponse {
  capabilities: DesktopCaptureCapabilities;
}

export interface DesktopCaptureToolInstall {
  id: string;
  device_id: string;
  state: "running" | "ok" | "failed" | "unsupported";
  error?: string;
  output_tail?: string;
  gnome_screenshot_installed: boolean;
  created_at: number;
  completed_at?: number;
}

export interface DesktopCaptureToolInstallResponse {
  install: DesktopCaptureToolInstall;
}
