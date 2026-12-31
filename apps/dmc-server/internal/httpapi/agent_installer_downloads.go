package httpapi

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/auth"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/deploy"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

type windowsAgentInstallerCMDRequest struct {
	Label             string `json:"label"`
	ServerURL         string `json:"server_url"`
	AllowInsecureHTTP bool   `json:"allow_insecure_http"`
	ExpiresInMinutes  int64  `json:"expires_in_minutes"`
	MaxUses           int64  `json:"max_uses"`
}

func validInstallerServerURL(value string) bool {
	if len(value) > 500 || strings.ContainsAny(value, "\"\r\n\x00 \t") {
		return false
	}
	parsed, err := url.Parse(value)
	return err == nil && parsed.Host != "" && parsed.User == nil && parsed.RawQuery == "" && parsed.Fragment == "" && (parsed.Scheme == "https" || parsed.Scheme == "http")
}

func buildWindowsAgentInstallerCMD(serverURL, enrollmentCode, version, sha256 string, allowInsecureHTTP bool) []byte {
	allowInsecure := "0"
	if allowInsecureHTTP {
		allowInsecure = "1"
	}
	serverURLB64 := base64.StdEncoding.EncodeToString([]byte(serverURL))
	script := fmt.Sprintf(`@echo off
setlocal EnableExtensions
set "DMC_SERVER_URL_B64=%s"
set "DMC_ENROLLMENT_CODE=%s"
set "DMC_EXPECTED_SHA256=%s"
set "DMC_ALLOW_INSECURE=%s"
set "DMC_AGENT_VERSION=%s"

echo Baixando e validando o agente Anducore DMC %s...
powershell -NoProfile -ExecutionPolicy Bypass -Command "& { $ErrorActionPreference = 'Stop'; $serverUrl = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($env:DMC_SERVER_URL_B64)); %s $msi = Join-Path $env:TEMP ('Anducore-DMC-Agent-' + $env:DMC_AGENT_VERSION + '-x64.msi'); [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12; Invoke-WebRequest -Uri ($serverUrl.TrimEnd('/') + '/api/v1/agent-updates/windows/x64/download') -OutFile $msi; $actual = (Get-FileHash -Algorithm SHA256 $msi).Hash.ToLowerInvariant(); if ($actual -ne $env:DMC_EXPECTED_SHA256.ToLowerInvariant()) { Remove-Item -Force $msi -ErrorAction SilentlyContinue; throw ('SHA-256 divergente: ' + $actual) }; $logPath = Join-Path $env:TEMP 'dmc-agent-install.log'; $quote = [char]34; $quotedMsi = $quote + $msi + $quote; $quotedLog = $quote + $logPath + $quote; $arguments = '/i ' + $quotedMsi + ' /qn /norestart SERVERURL=' + $serverUrl + ' ENROLLMENTCODE=' + $env:DMC_ENROLLMENT_CODE + ' ALLOWINSECUREHTTP=' + $env:DMC_ALLOW_INSECURE + ' /l*v ' + $quotedLog; $process = Start-Process -FilePath msiexec.exe -ArgumentList $arguments -Wait -PassThru; if ($process.ExitCode -ne 0 -and $process.ExitCode -ne 3010) { throw ('msiexec retornou codigo ' + $process.ExitCode) }; Remove-Item -Force $msi -ErrorAction SilentlyContinue }"
if errorlevel 1 goto failed

echo Agente instalado. Dispositivos novos aparecem para aprovacao no console DMC; instalacoes existentes mantem o registro atual.
exit /b 0

:failed
echo.
echo Falha na instalacao do agente. Verifique conectividade com o servidor, permissao de administrador e o log %%TEMP%%\dmc-agent-install.log.
exit /b 1
`, serverURLB64, enrollmentCode, sha256, allowInsecure, version, version, deploy.WindowsAgentCleanupLine())
	return []byte(strings.ReplaceAll(script, "\n", "\r\n"))
}

func (s *Server) handleDownloadAgentInstaller(w http.ResponseWriter, r *http.Request) {
	platform, supported := supportedAgentUpdatePlatform(chi.URLParam(r, "osType"), chi.URLParam(r, "arch"))
	if !supported {
		writeError(w, http.StatusNotFound, "agent_package_unavailable", "pacote de agente indisponível")
		return
	}
	manifest, err := s.loadAgentUpdateManifest(platform)
	if err != nil {
		writeError(w, http.StatusNotFound, "agent_package_unavailable", "pacote de agente indisponível")
		return
	}
	current, _ := currentAuth(r)
	s.audit(r.Context(), nullString(current.User.ID), "agent_installer.package_downloaded", "agent_package", platform.OSType+"/"+platform.Arch, map[string]any{
		"file_name": manifest.FileName,
		"version":   manifest.Version,
		"sha256":    manifest.SHA256,
	}, requestIP(r))
	packagePath := filepath.Join(s.cfg.UpdateRoot, platform.OSType, platform.Arch, manifest.FileName)
	// Estende o prazo de escrita desta resposta: o WriteTimeout global de 30s
	// truncaria downloads longos em links lentos.
	controller := http.NewResponseController(w)
	_ = controller.SetWriteDeadline(time.Now().Add(30 * time.Minute))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", manifest.FileName))
	http.ServeFile(w, r, packagePath)
}

func (s *Server) createInstallerEnrollmentCode(r *http.Request, label string, expiresInMinutes, maxUses int64) (string, storegen.EnrollmentCode, error) {
	code, err := auth.NewEnrollmentCode()
	if err != nil {
		return "", storegen.EnrollmentCode{}, err
	}
	ciphertext, err := s.encryptEnrollmentCode(r.Context(), code)
	if err != nil {
		return "", storegen.EnrollmentCode{}, err
	}
	id, err := auth.NewID("enc")
	if err != nil {
		return "", storegen.EnrollmentCode{}, err
	}
	current, _ := currentAuth(r)
	now := time.Now()
	if strings.TrimSpace(label) == "" {
		label = "CMD de instalação Windows"
	}
	record, err := s.queries.CreateEnrollmentCode(r.Context(), storegen.CreateEnrollmentCodeParams{
		ID:             id,
		CodeHash:       auth.HashToken(auth.NormalizeEnrollmentCode(code)),
		CodeCiphertext: ciphertext,
		Label:          nullString(strings.TrimSpace(label)),
		ExpiresAt:      now.Add(time.Duration(expiresInMinutes) * time.Minute).UnixMilli(),
		MaxUses:        maxUses,
		CreatedBy:      nullString(current.User.ID),
		CreatedAt:      now.UnixMilli(),
	})
	return code, record, err
}

func (s *Server) handleDownloadWindowsAgentInstallerCMD(w http.ResponseWriter, r *http.Request) {
	var request windowsAgentInstallerCMDRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.ExpiresInMinutes == 0 {
		request.ExpiresInMinutes = 60
	}
	if request.MaxUses == 0 {
		request.MaxUses = 1
	}
	if len(request.Label) > 120 || request.ExpiresInMinutes < 5 || request.ExpiresInMinutes > 7*24*60 || request.MaxUses < 1 || request.MaxUses > 10000 {
		writeError(w, http.StatusBadRequest, "invalid_request", "parâmetros de geração do CMD inválidos")
		return
	}
	serverURL := strings.TrimRight(strings.TrimSpace(request.ServerURL), "/")
	if serverURL == "" {
		serverURL = strings.TrimRight(strings.TrimSpace(s.cfg.PublicURL), "/")
	}
	if !validInstallerServerURL(serverURL) {
		writeError(w, http.StatusBadRequest, "invalid_server_url", "informe o endereço do servidor começando com http:// ou https://, sem aspas ou quebras de linha")
		return
	}

	manifest, err := s.loadAgentUpdateManifest(agentUpdatePlatform{OSType: "windows", Arch: "x64"})
	if err != nil {
		writeError(w, http.StatusNotFound, "agent_package_unavailable", "o pacote MSI do agente Windows não está disponível neste servidor")
		return
	}
	code, record, err := s.createInstallerEnrollmentCode(r, request.Label, request.ExpiresInMinutes, request.MaxUses)
	if err != nil {
		s.logger.Error("criar código para CMD de instalação", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	current, _ := currentAuth(r)
	s.audit(r.Context(), nullString(current.User.ID), "agent_installer.windows_cmd_generated", "enrollment_code", record.ID, map[string]any{
		"agent_version":     manifest.Version,
		"expires_at":        record.ExpiresAt,
		"max_uses":          record.MaxUses,
		"server_url_custom": strings.TrimSpace(request.ServerURL) != "",
	}, requestIP(r))

	content := buildWindowsAgentInstallerCMD(serverURL, code, manifest.Version, manifest.SHA256, request.AllowInsecureHTTP)
	filename := fmt.Sprintf("anducore-dmc-agent-%s-windows-x64-install.cmd", manifest.Version)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Enrollment-Code-Id", record.ID)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}
