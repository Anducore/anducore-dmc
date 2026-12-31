package httpapi

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/config"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/email"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

type Server struct {
	cfg                          config.Config
	logger                       *slog.Logger
	db                           *sql.DB
	queries                      *storegen.Queries
	version                      string
	agents                       *agentHub
	agentSessionsWg              sync.WaitGroup
	remoteOps                    *remoteOperations
	diskScanOps                  *diskScanOperations
	speedTestOps                 *speedTestOperations
	startupOps                   *startupProgramOperations
	logQueryOps                  *logQueryOperations
	deviceLockOps                *deviceLockOperations
	remoteUninstallOps           *remoteUninstallOperations
	desktopCaptureOps            *desktopCaptureOperations
	desktopCapabilitiesProbes    *desktopCapabilitiesProbeRegistry
	desktopCaptureToolInstallOps *desktopCaptureToolInstallOperations
	desktopStreams               *desktopStreamManager
	rtc                          *rtcGateway
	backupImportMu               sync.Mutex
	fileTransferQueueMu          sync.Mutex
	fileCopyJobMu                sync.Mutex
	fileDeleteJobMu              sync.Mutex
	fileDeleteRuns               sync.Map
	serverUpdateMu               sync.Mutex
	serverUpdateInstance         string
	emailSender                  email.Sender
	enrollmentCodeKeyMu          sync.Mutex
	deploymentCancels            sync.Map
	restartHooksMu               sync.RWMutex
	restartHooks                 ServerRestartHooks
}

func NewServer(cfg config.Config, logger *slog.Logger, db *sql.DB, queries *storegen.Queries, version string) *Server {
	if version == "" {
		version = "dev"
	}
	cfg.UpdateRoot = cfg.EffectiveUpdateRoot()
	instanceBytes := make([]byte, 8)
	if _, err := rand.Read(instanceBytes); err != nil {
		instanceBytes = []byte(fmt.Sprintf("%016x", time.Now().UnixNano()))
	}
	emailSender, err := email.NewSender(cfg, logger)
	if err != nil {
		logger.Error("configuração de e-mail inválida; recuperação de senha ficará indisponível", "error", err)
		emailSender = email.DisabledSender()
	}
	var rtcGw *rtcGateway
	if cfg.WebRTCUDPPort > 0 {
		gateway, err := newRTCGateway(cfg.WebRTCUDPPort)
		if err != nil {
			logger.Error("gateway WebRTC desabilitado; streaming segue somente por tiles JPEG", "error", err)
		} else {
			rtcGw = gateway
			logger.Info("gateway WebRTC ativo", "udp_port", cfg.WebRTCUDPPort)
		}
	}
	return &Server{cfg: cfg, logger: logger, db: db, queries: queries, version: version, agents: newAgentHub(), remoteOps: newRemoteOperations(), diskScanOps: newDiskScanOperations(), speedTestOps: newSpeedTestOperations(), startupOps: newStartupProgramOperations(), logQueryOps: newLogQueryOperations(), deviceLockOps: newDeviceLockOperations(), remoteUninstallOps: newRemoteUninstallOperations(), desktopCaptureOps: newDesktopCaptureOperations(), desktopCapabilitiesProbes: newDesktopCapabilitiesProbeRegistry(), desktopCaptureToolInstallOps: newDesktopCaptureToolInstallOperations(), desktopStreams: newDesktopStreamManager(), rtc: rtcGw, serverUpdateInstance: hex.EncodeToString(instanceBytes), emailSender: emailSender}
}

func timeoutExcept(duration time.Duration, paths ...string) func(http.Handler) http.Handler {
	timeout := middleware.Timeout(duration)
	excluded := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		excluded[path] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		withTimeout := timeout(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, excludedExact := excluded[r.URL.Path]
			browserFileTransfer := strings.HasSuffix(r.URL.Path, "/files/download") || strings.HasSuffix(r.URL.Path, "/files/upload")
			// Downloads de pacotes de agente podem durar mais que o timeout
			// genérico em links lentos; abortá-los no meio truncaria o MSI/DEB.
			agentPackageDownload := strings.HasPrefix(r.URL.Path, "/api/v1/agent-updates/") && strings.HasSuffix(r.URL.Path, "/download")
			adminPackageDownload := strings.HasPrefix(r.URL.Path, "/api/v1/agent-downloads/") && r.Method == http.MethodGet
			if excludedExact || browserFileTransfer || agentPackageDownload || adminPackageDownload || strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
				next.ServeHTTP(w, r)
				return
			}
			withTimeout.ServeHTTP(w, r)
		})
	}
}

func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	r.Use(timeoutExcept(30*time.Second, "/api/v1/agents/connect", "/api/v1/backups/export", "/api/v1/backups/verify", "/api/v1/backups/import"))
	r.Use(securityHeaders)

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(csrfProtection)
		r.Get("/health", s.handleHealth)
		r.Get("/installation/identity", s.handleInstallationIdentity)
		r.Post("/agents/enroll", s.handleAgentEnroll)
		r.Get("/agents/connect", s.handleAgentConnect)
		r.Get("/agent-updates/{osType}/{arch}/download", s.handleDownloadAgentUpdate)

		r.Get("/bootstrap/status", s.handleBootstrapStatus)
		r.Post("/bootstrap/admin", s.handleBootstrapAdmin)

		r.Route("/auth", func(r chi.Router) {
			r.Post("/login", s.handleLogin)
			r.Get("/password-reset/status", s.handlePasswordResetStatus)
			r.Post("/password-reset/request", s.handleRequestPasswordReset)
			r.Post("/password-reset/confirm", s.handleConfirmPasswordReset)
			r.With(s.requireSession(false)).Post("/logout", s.handleLogout)
			r.With(s.requireSession(false)).Get("/session", s.handleSession)
			r.With(s.requireSession(false)).Post("/mfa/setup/start", s.handleMFASetupStart)
			r.With(s.requireSession(false)).Post("/mfa/setup/verify", s.handleMFASetupVerify)
			r.With(s.requireSession(false)).Post("/mfa/verify", s.handleMFAVerifySession)
		})

		r.Group(func(r chi.Router) {
			r.Use(s.requireSession(true))
			r.With(s.requireRole("admin", "manager")).Get("/users", s.handleListUsers)
			r.With(s.requireRole("admin")).Post("/users", s.handleCreateUser)
			r.With(s.requireRole("admin")).Patch("/users/{id}", s.handleUpdateUserAdministration)
			r.With(s.requireRole("admin")).Post("/users/{id}/password", s.handleResetUserPassword)
			r.With(s.requireRole("admin")).Post("/users/{id}/mfa/reset", s.handleResetUserMFA)
			r.Get("/users/me", s.handleUsersMe)
			r.Put("/users/me/profile", s.handleUpdateMyProfile)
			r.Post("/users/me/password", s.handleChangeMyPassword)
			r.Get("/users/me/preferences", s.handleGetUserInterfacePreferences)
			r.Put("/users/me/preferences", s.handlePutUserInterfacePreferences)
			r.With(s.requireRole("admin", "manager")).Get("/server-settings", s.handleGetServerSettings)
			r.With(s.requireRole("admin", "manager")).Put("/server-settings", s.handlePutServerSettings)
			r.With(s.requireRole("admin", "manager")).Get("/server-update", s.handleGetServerUpdateStatus)
			r.With(s.requireRole("admin", "manager")).Post("/server-update/check", s.handleCheckServerUpdate)
			r.With(s.requireRole("admin", "manager")).Post("/server-update/apply", s.handleApplyServerUpdate)
			r.With(s.requireRole("admin", "manager")).Get("/license", s.handleGetLicenseStatus)
			r.With(s.requireRole("admin", "manager")).Post("/license/activate", s.handleActivateLicense)
			r.With(s.requireRole("admin", "manager")).Post("/license/renew", s.handleRenewLicense)
			r.Get("/devices", s.handleListDevices)
			r.Get("/devices/{id}", s.handleGetDeviceDetail)
			r.Get("/device-groups", s.handleListDeviceGroups)
			r.Get("/device-groups/{id}", s.handleGetDeviceGroup)
			r.With(s.requireRole("admin", "manager")).Post("/device-groups", s.handleCreateDeviceGroup)
			r.With(s.requireRole("admin", "manager")).Patch("/device-groups/{id}", s.handleUpdateDeviceGroup)
			r.With(s.requireRole("admin", "manager")).Delete("/device-groups/{id}", s.handleDeleteDeviceGroup)
			r.With(s.requireRole("admin", "manager")).Put("/device-groups/{id}/members", s.handleReplaceDeviceGroupMembers)
			r.With(s.requireRole("admin", "manager")).Post("/device-groups/{id}/members/{deviceId}", s.handleAddDeviceGroupMember)
			r.With(s.requireRole("admin", "manager")).Delete("/device-groups/{id}/members/{deviceId}", s.handleRemoveDeviceGroupMember)
			r.Get("/devices/{id}/notes", s.handleListDeviceNotes)
			r.Post("/devices/{id}/notes", s.handleCreateDeviceNote)
			r.Patch("/devices/{id}/notes/{noteId}", s.handleUpdateDeviceNote)
			r.Delete("/devices/{id}/notes/{noteId}", s.handleDeleteDeviceNote)
			r.With(s.requireRole("admin", "manager")).Post("/enrollment-codes", s.handleCreateEnrollmentCode)
			r.With(s.requireRole("admin", "manager")).Get("/enrollment-codes", s.handleListEnrollmentCodes)
			r.With(s.requireRole("admin", "manager")).Delete("/enrollment-codes/{id}", s.handleRevokeEnrollmentCode)
			r.With(s.requireRole("admin", "manager")).Post("/enrollment-codes/{id}/extend", s.handleExtendEnrollmentCode)
			r.With(s.requireRole("admin", "manager")).Post("/enrollment-codes/{id}/reveal", s.handleRevealEnrollmentCode)
			r.With(s.requireRole("admin", "manager")).Post("/devices/{id}/approve", s.handleApproveDevice)
			r.With(s.requireRole("admin", "manager")).Patch("/devices/{id}", s.handleRenameDevice)
			r.With(s.requireRole("admin", "manager")).Delete("/devices/{id}", s.handleDeleteDevice)
			r.With(s.requireRole("admin", "manager")).Get("/agent-updates/current", s.handleGetCurrentAgentUpdate)
			r.With(s.requireRole("admin", "manager")).Get("/agent-downloads/{osType}/{arch}", s.handleDownloadAgentInstaller)
			r.With(s.requireRole("admin", "manager")).Post("/agent-downloads/windows-installer-cmd", s.handleDownloadWindowsAgentInstallerCMD)
			r.With(s.requireRole("admin", "manager")).Post("/devices/{id}/update-agent", s.handleRequestAgentUpdate)
			r.Get("/devices/{id}/terminal", s.handleDeviceTerminal)
			r.Post("/devices/{id}/commands", s.handleExecuteCommand)
			r.Get("/devices/{id}/commands/{commandId}", s.handleGetCommandExecution)
			r.Get("/devices/{id}/remote-access", s.handleGetDeviceRemoteAccess)
			r.With(s.requireRole("admin", "manager")).Get("/remote-access-grants", s.handleListRemoteAccessGrants)
			r.With(s.requireRole("admin", "manager")).Get("/devices/{id}/remote-access-grants", s.handleListDeviceRemoteAccessGrants)
			r.With(s.requireRole("admin", "manager")).Put("/devices/{id}/remote-access-grants", s.handlePutDeviceRemoteAccessGrant)
			r.With(s.requireRole("admin", "manager")).Delete("/remote-access-grants/{id}", s.handleDeleteRemoteAccessGrant)
			r.With(s.requireRole("admin", "manager")).Get("/remote-access-overrides", s.handleListRemoteAccessOverrides)
			r.With(s.requireRole("admin", "manager")).Put("/remote-access-overrides", s.handleUpsertRemoteAccessOverride)
			r.With(s.requireRole("admin", "manager")).Delete("/remote-access-overrides/{id}", s.handleDeleteRemoteAccessOverride)
			r.With(s.requireRole("admin", "manager")).Get("/uninstall-protection", s.handleGetUninstallProtection)
			r.With(s.requireRole("admin", "manager")).Put("/uninstall-protection/global", s.handlePutUninstallProtectionGlobal)
			r.With(s.requireRole("admin", "manager")).Delete("/uninstall-protection/global", s.handleDeleteUninstallProtectionGlobal)
			r.With(s.requireRole("admin", "manager")).Get("/device-groups/{id}/uninstall-password", s.handleGetDeviceGroupUninstallPassword)
			r.With(s.requireRole("admin", "manager")).Put("/device-groups/{id}/uninstall-password", s.handlePutDeviceGroupUninstallPassword)
			r.With(s.requireRole("admin", "manager")).Delete("/device-groups/{id}/uninstall-password", s.handleDeleteDeviceGroupUninstallPassword)
			r.With(s.requireRole("admin", "manager")).Get("/devices/{id}/uninstall-protection", s.handleGetDeviceUninstallProtection)
			r.With(s.requireRole("admin", "manager")).Put("/devices/{id}/uninstall-password", s.handlePutDeviceUninstallPassword)
			r.With(s.requireRole("admin", "manager")).Delete("/devices/{id}/uninstall-password", s.handleDeleteDeviceUninstallPassword)
			r.With(s.requireRole("admin", "manager")).Post("/devices/{id}/remote-uninstall", s.handleCreateRemoteUninstall)
			r.With(s.requireRole("admin", "manager")).Get("/devices/{id}/remote-uninstall/{operationId}", s.handleGetRemoteUninstall)
			r.With(s.requireRole("admin", "manager")).Get("/devices/{id}/consent-policy", s.handleGetDeviceConsentPolicy)
			r.With(s.requireRole("admin", "manager")).Put("/devices/{id}/consent-policy", s.handlePutDeviceConsentPolicy)
			r.With(s.requireRole("admin", "manager")).Delete("/devices/{id}/consent-policy", s.handleDeleteDeviceConsentPolicy)
			r.With(s.requireRole("admin", "manager")).Get("/device-groups/{id}/consent-policy", s.handleGetDeviceGroupConsentPolicy)
			r.With(s.requireRole("admin", "manager")).Put("/device-groups/{id}/consent-policy", s.handlePutDeviceGroupConsentPolicy)
			r.With(s.requireRole("admin", "manager")).Delete("/device-groups/{id}/consent-policy", s.handleDeleteDeviceGroupConsentPolicy)
			r.With(s.requireRole("admin", "manager")).Get("/devices/{id}/file-policy", s.handleGetDeviceFilePolicy)
			r.With(s.requireRole("admin", "manager")).Put("/devices/{id}/file-policy", s.handlePutDeviceFilePolicy)
			r.With(s.requireRole("admin", "manager")).Delete("/devices/{id}/file-policy", s.handleDeleteDeviceFilePolicy)
			r.With(s.requireRole("admin", "manager")).Get("/devices/{id}/file-access-grants", s.handleListDeviceFileAccessGrants)
			r.With(s.requireRole("admin", "manager")).Post("/devices/{id}/file-access-grants", s.handleCreateDeviceFileAccessGrant)
			r.With(s.requireRole("admin", "manager")).Delete("/file-access-grants/{id}", s.handleDeleteFileAccessGrant)
			r.With(s.requireRole("admin", "manager")).Get("/file-access-overrides", s.handleListFileAccessOverrides)
			r.With(s.requireRole("admin", "manager")).Put("/file-access-overrides", s.handleUpsertFileAccessOverride)
			r.With(s.requireRole("admin", "manager")).Delete("/file-access-overrides/{id}", s.handleDeleteFileAccessOverride)
			r.Get("/devices/{id}/files", s.handleListDeviceFiles)
			r.Get("/devices/{id}/files/download", s.handleDownloadDeviceFile)
			r.Post("/devices/{id}/files/upload", s.handleUploadDeviceFile)
			r.Post("/devices/{id}/files/operations", s.handleDeviceFileOperation)
			r.Post("/devices/{id}/disk-scans", s.handleCreateDiskScan)
			r.Get("/devices/{id}/disk-scans", s.handleListDiskScans)
			r.Get("/devices/{id}/disk-scans/{scanId}", s.handleGetDiskScan)
			r.Post("/devices/{id}/disk-scans/{scanId}/cancel", s.handleCancelDiskScan)
			r.With(s.requireRole("admin", "manager")).Post("/devices/{id}/speed-tests", s.handleCreateSpeedTest)
			r.With(s.requireRole("admin", "manager")).Get("/devices/{id}/speed-tests", s.handleListSpeedTests)
			r.With(s.requireRole("admin", "manager")).Get("/devices/{id}/speed-tests/{testId}", s.handleGetSpeedTest)
			r.With(s.requireRole("admin", "manager")).Post("/devices/{id}/speed-tests/{testId}/cancel", s.handleCancelSpeedTest)
			r.With(s.requireRole("admin", "manager")).Post("/devices/{id}/startup-program-operations", s.handleCreateStartupProgramOperation)
			r.With(s.requireRole("admin", "manager")).Get("/devices/{id}/startup-program-operations/{operationId}", s.handleGetStartupProgramOperation)
			r.With(s.requireRole("admin", "manager")).Post("/devices/{id}/lock-operations", s.handleCreateDeviceLockOperation)
			r.With(s.requireRole("admin", "manager")).Get("/devices/{id}/lock-operations/{operationId}", s.handleGetDeviceLockOperation)
			r.With(s.requireRole("admin", "manager")).Post("/devices/{id}/log-queries", s.handleCreateLogQuery)
			r.With(s.requireRole("admin", "manager")).Get("/devices/{id}/log-queries", s.handleListLogQueries)
			r.With(s.requireRole("admin", "manager")).Get("/devices/{id}/log-queries/{queryId}", s.handleGetLogQuery)
			r.Post("/devices/{id}/desktop-captures", s.handleCreateDesktopCapture)
			r.Get("/devices/{id}/desktop-capture-capabilities", s.handleGetDesktopCaptureCapabilities)
			r.With(s.requireRole("admin", "manager")).Post("/devices/{id}/desktop-capture-tool-installs", s.handleCreateDesktopCaptureToolInstall)
			r.With(s.requireRole("admin", "manager")).Get("/devices/{id}/desktop-capture-tool-installs", s.handleListDesktopCaptureToolInstalls)
			r.With(s.requireRole("admin", "manager")).Get("/devices/{id}/desktop-capture-tool-installs/{installId}", s.handleGetDesktopCaptureToolInstall)
			r.Get("/devices/{id}/desktop-captures", s.handleListDesktopCaptures)
			r.Get("/devices/{id}/desktop-captures/{captureId}", s.handleGetDesktopCapture)
			r.Get("/devices/{id}/desktop-captures/{captureId}/image", s.handleGetDesktopCaptureImage)
			r.Post("/devices/{id}/desktop-streams", s.handleCreateDesktopStream)
			r.Get("/devices/{id}/desktop-streams", s.handleListDesktopStreams)
			r.Get("/devices/{id}/desktop-streams/{streamId}", s.handleGetDesktopStream)
			r.Delete("/devices/{id}/desktop-streams/{streamId}", s.handleStopDesktopStream)
			r.Get("/devices/{id}/desktop-streams/{streamId}/ws", s.handleDesktopStreamWS)
			r.Get("/devices/{id}/desktop-streams/{streamId}/rtc", s.handleDesktopStreamRTC)
			r.Post("/devices/{id}/rdp-file", s.handleDeviceRdpFile)
			r.Post("/file-transfers", s.handleCreateFileTransfer)
			r.Get("/file-transfers", s.handleListFileTransfers)
			r.Get("/file-transfers/{id}", s.handleGetFileTransfer)
			r.Delete("/file-transfers/{id}", s.handleCancelFileTransfer)
			r.Post("/file-copy-jobs", s.handleCreateFileCopyJob)
			r.Get("/file-copy-jobs", s.handleListFileCopyJobs)
			r.Get("/file-copy-jobs/{id}", s.handleGetFileCopyJob)
			r.Delete("/file-copy-jobs/{id}", s.handleCancelFileCopyJob)
			r.Get("/file-delete-jobs", s.handleListFileDeleteJobs)
			r.Get("/file-delete-jobs/{id}", s.handleGetFileDeleteJob)
			r.Delete("/file-delete-jobs/{id}", s.handleCancelFileDeleteJob)
			r.With(s.requireRole("admin", "manager")).Post("/backups/export", s.handleExportBackup)
			r.With(s.requireRole("admin", "manager")).Post("/backups/verify", s.handleVerifyBackup)
			r.With(s.requireRole("admin", "manager")).Post("/backups/import", s.handleImportBackup)
			r.With(s.requireRole("admin", "manager")).Get("/audit-events", s.handleListAuditEvents)
			r.With(s.requireRole("admin", "manager")).Get("/remote-deployments/capabilities", s.handleGetRemoteDeploymentCapabilities)
			r.With(s.requireRole("admin", "manager")).Post("/remote-deployments/ssh-host-key-scan", s.handleScanSSHHostKey)
			r.With(s.requireRole("admin", "manager")).Post("/remote-deployments", s.handleCreateRemoteDeployment)
			r.With(s.requireRole("admin", "manager")).Get("/remote-deployments", s.handleListRemoteDeployments)
			r.With(s.requireRole("admin", "manager")).Get("/remote-deployments/{id}", s.handleGetRemoteDeployment)
			r.With(s.requireRole("admin", "manager")).Post("/remote-deployments/{id}/cancel", s.handleCancelRemoteDeployment)
			r.With(s.requireRole("admin", "manager")).Post("/remote-deployments/{id}/retry", s.handleRetryRemoteDeployment)
			r.With(s.requireRole("admin", "manager")).Post("/remote-deployments/{id}/resume", s.handleResumeRemoteDeployment)
			r.With(s.requireRole("admin", "manager")).Post("/server/restart", s.handleRestartServer)
		})
	})

	return withWebUI(r, s.cfg.WebRoot)
}
