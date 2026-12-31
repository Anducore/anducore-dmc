package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	storegen "github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"golang.org/x/crypto/bcrypt"
)

// Proteção contra desinstalação do agente por senha. As senhas existem em
// três níveis independentes e opcionais — global, grupo de dispositivos e
// dispositivo individual — persistidas somente como verificadores bcrypt. A
// proteção efetiva de um dispositivo é a união dos níveis: qualquer senha
// válida de qualquer nível aplicável autoriza a desinstalação local. O
// conjunto efetivo é propagado ao agente pelo canal autenticado na conexão e
// a cada alteração; a última configuração recebida permanece vigente com o
// agente offline, conforme decisão de produto. Somente administradores
// gerenciam as senhas e toda alteração é auditada sem jamais registrar o
// conteúdo da senha.

const (
	minUninstallPasswordCharacters = 8
	maxUninstallPasswordBytes      = 72 // limite intrínseco do bcrypt
	uninstallPasswordBcryptCost    = 12
)

type uninstallPasswordView struct {
	Active    bool  `json:"active"`
	CreatedAt int64 `json:"created_at,omitempty"`
	UpdatedAt int64 `json:"updated_at,omitempty"`
}

type uninstallProtectionSources struct {
	Global bool     `json:"global"`
	Groups []string `json:"groups"`
	Device bool     `json:"device"`
}

type deviceUninstallProtectionView struct {
	Protected bool                       `json:"protected"`
	Sources   uninstallProtectionSources `json:"sources"`
	Override  *uninstallPasswordView     `json:"override,omitempty"`
}

func validateUninstallPassword(password string) (string, bool) {
	if utf8.RuneCountInString(password) < minUninstallPasswordCharacters {
		return "senha de desinstalação deve ter pelo menos 8 caracteres", false
	}
	if len(password) > maxUninstallPasswordBytes {
		return "senha de desinstalação deve ter no máximo 72 bytes (limite do bcrypt)", false
	}
	return "", true
}

func hashUninstallPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), uninstallPasswordBcryptCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// effectiveUninstallProtection calcula o conjunto efetivo de verificadores do
// dispositivo: senha global, senhas dos grupos dos quais é membro e senha
// individual. Ordem determinística: global, grupos ordenados por nome,
// dispositivo. A lista de fontes alimenta a visão do console.
func (s *Server) effectiveUninstallProtection(ctx context.Context, deviceID string) (verifiers []string, sources uninstallProtectionSources) {
	verifiers = []string{}
	sources = uninstallProtectionSources{Groups: []string{}}
	global, err := s.queries.GetUninstallProtectionGlobal(ctx)
	if err == nil {
		sources.Global = true
		verifiers = append(verifiers, global.PasswordHash)
	} else if !errors.Is(err, sql.ErrNoRows) {
		s.logger.Error("ler senha global de desinstalação", "error", err)
	}
	memberships, err := s.queries.ListDeviceGroupMembershipsForDevice(ctx, deviceID)
	if err != nil {
		s.logger.Error("listar grupos do dispositivo para proteção de desinstalação", "device_id", deviceID, "error", err)
	} else {
		for _, membership := range memberships {
			groupPassword, err := s.queries.GetDeviceGroupUninstallPassword(ctx, membership.GroupID)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				s.logger.Error("ler senha de desinstalação do grupo", "group_id", membership.GroupID, "error", err)
				continue
			}
			sources.Groups = append(sources.Groups, membership.GroupName)
			verifiers = append(verifiers, groupPassword.PasswordHash)
		}
	}
	devicePassword, err := s.queries.GetDeviceUninstallPassword(ctx, deviceID)
	if err == nil {
		sources.Device = true
		verifiers = append(verifiers, devicePassword.PasswordHash)
	} else if !errors.Is(err, sql.ErrNoRows) {
		s.logger.Error("ler senha de desinstalação do dispositivo", "device_id", deviceID, "error", err)
	}
	return verifiers, sources
}

// pushUninstallProtection envia a configuração efetiva ao agente conectado.
// Agentes antigos ignoram o envelope por desconhecer o campo; nenhuma falha
// é tratada como crítica porque a proteção também é reenviada na próxima
// conexão e a última configuração conhecida permanece vigente no dispositivo.
func (s *Server) pushUninstallProtection(ctx context.Context, deviceID string) {
	if !s.agents.connected(deviceID) {
		return
	}
	verifiers, _ := s.effectiveUninstallProtection(ctx, deviceID)
	config := &agentv1.UninstallProtectionConfig{
		Enabled:           len(verifiers) > 0,
		PasswordVerifiers: verifiers,
		Revision:          uint64(time.Now().UnixMilli()),
	}
	if err := s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_UninstallProtectionConfig{UninstallProtectionConfig: config}}); err != nil {
		s.logger.Warn("propagar proteção de desinstalação ao agente", "device_id", deviceID, "error", err)
	}
}

func (s *Server) pushUninstallProtectionForAllConnected(ctx context.Context) {
	s.agents.mu.RLock()
	deviceIDs := make([]string, 0, len(s.agents.sessions))
	for deviceID := range s.agents.sessions {
		deviceIDs = append(deviceIDs, deviceID)
	}
	s.agents.mu.RUnlock()
	for _, deviceID := range deviceIDs {
		s.pushUninstallProtection(ctx, deviceID)
	}
}

func (s *Server) pushUninstallProtectionForGroup(ctx context.Context, groupID string) {
	deviceIDs, err := s.queries.ListDeviceGroupMemberIDs(ctx, groupID)
	if err != nil {
		s.logger.Error("listar membros do grupo para propagar proteção de desinstalação", "group_id", groupID, "error", err)
		return
	}
	for _, deviceID := range deviceIDs {
		s.pushUninstallProtection(ctx, deviceID)
	}
}

func (s *Server) deviceUninstallProtectionView(ctx context.Context, deviceID string) deviceUninstallProtectionView {
	verifiers, sources := s.effectiveUninstallProtection(ctx, deviceID)
	view := deviceUninstallProtectionView{Protected: len(verifiers) > 0, Sources: sources}
	devicePassword, err := s.queries.GetDeviceUninstallPassword(ctx, deviceID)
	if err == nil {
		view.Override = &uninstallPasswordView{Active: true, CreatedAt: devicePassword.CreatedAt, UpdatedAt: devicePassword.UpdatedAt}
	} else if !errors.Is(err, sql.ErrNoRows) {
		s.logger.Error("ler senha individual de desinstalação", "device_id", deviceID, "error", err)
	}
	return view
}

func (s *Server) writeUninstallPasswordMutation(w http.ResponseWriter, r *http.Request, apply func(hash string) error) bool {
	var body struct {
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body) {
		return false
	}
	if message, ok := validateUninstallPassword(body.Password); !ok {
		writeError(w, http.StatusBadRequest, "invalid_uninstall_password", message)
		return false
	}
	hash, err := hashUninstallPassword(body.Password)
	if err != nil {
		s.logger.Error("gerar verificador bcrypt de senha de desinstalação", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return false
	}
	if err := apply(hash); err != nil {
		s.logger.Error("gravar senha de desinstalação", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return false
	}
	return true
}

func (s *Server) handleGetUninstallProtection(w http.ResponseWriter, r *http.Request) {
	view := uninstallPasswordView{}
	global, err := s.queries.GetUninstallProtectionGlobal(r.Context())
	if err == nil {
		view = uninstallPasswordView{Active: true, CreatedAt: global.CreatedAt, UpdatedAt: global.UpdatedAt}
	} else if !errors.Is(err, sql.ErrNoRows) {
		s.logger.Error("ler proteção global de desinstalação", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"global": view})
}

func (s *Server) handlePutUninstallProtectionGlobal(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	now := time.Now().UnixMilli()
	if !s.writeUninstallPasswordMutation(w, r, func(hash string) error {
		return s.queries.UpsertUninstallProtectionGlobal(r.Context(), storegen.UpsertUninstallProtectionGlobalParams{
			PasswordHash: hash, CreatedBy: nullString(current.User.ID), CreatedAt: now, UpdatedAt: now,
		})
	}) {
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "uninstall_protection.global_password_set", "server", "", nil, requestIP(r))
	go s.pushUninstallProtectionForAllConnected(context.Background())
	s.handleGetUninstallProtection(w, r)
}

func (s *Server) handleDeleteUninstallProtectionGlobal(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	existing, err := s.queries.GetUninstallProtectionGlobal(r.Context())
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "uninstall_password_not_found", "não há senha global de desinstalação definida")
		return
	}
	if err != nil {
		s.logger.Error("ler proteção global de desinstalação", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := s.queries.DeleteUninstallProtectionGlobal(r.Context()); err != nil {
		s.logger.Error("remover senha global de desinstalação", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "uninstall_protection.global_password_removed", "server", "", map[string]any{
		"previous_updated_at": existing.UpdatedAt,
	}, requestIP(r))
	go s.pushUninstallProtectionForAllConnected(context.Background())
	s.handleGetUninstallProtection(w, r)
}

func (s *Server) handleGetDeviceGroupUninstallPassword(w http.ResponseWriter, r *http.Request) {
	groupID := chi.URLParam(r, "id")
	if _, err := s.queries.GetDeviceGroupByID(r.Context(), groupID); errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_group_not_found", "grupo de dispositivos não encontrado")
		return
	} else if err != nil {
		s.logger.Error("consultar grupo para senha de desinstalação", "group_id", groupID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	view := uninstallPasswordView{}
	password, err := s.queries.GetDeviceGroupUninstallPassword(r.Context(), groupID)
	if err == nil {
		view = uninstallPasswordView{Active: true, CreatedAt: password.CreatedAt, UpdatedAt: password.UpdatedAt}
	} else if !errors.Is(err, sql.ErrNoRows) {
		s.logger.Error("ler senha de desinstalação do grupo", "group_id", groupID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"protection": view})
}

func (s *Server) handlePutDeviceGroupUninstallPassword(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	groupID := chi.URLParam(r, "id")
	if _, err := s.queries.GetDeviceGroupByID(r.Context(), groupID); errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_group_not_found", "grupo de dispositivos não encontrado")
		return
	} else if err != nil {
		s.logger.Error("consultar grupo para senha de desinstalação", "group_id", groupID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	now := time.Now().UnixMilli()
	if !s.writeUninstallPasswordMutation(w, r, func(hash string) error {
		return s.queries.UpsertDeviceGroupUninstallPassword(r.Context(), storegen.UpsertDeviceGroupUninstallPasswordParams{
			GroupID: groupID, PasswordHash: hash, CreatedBy: nullString(current.User.ID), CreatedAt: now, UpdatedAt: now,
		})
	}) {
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "uninstall_protection.group_password_set", "device_group", groupID, nil, requestIP(r))
	go s.pushUninstallProtectionForGroup(context.Background(), groupID)
	s.handleGetDeviceGroupUninstallPassword(w, r)
}

func (s *Server) handleDeleteDeviceGroupUninstallPassword(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	groupID := chi.URLParam(r, "id")
	existing, err := s.queries.GetDeviceGroupUninstallPassword(r.Context(), groupID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "uninstall_password_not_found", "o grupo não possui senha de desinstalação")
		return
	}
	if err != nil {
		s.logger.Error("ler senha de desinstalação do grupo", "group_id", groupID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := s.queries.DeleteDeviceGroupUninstallPassword(r.Context(), groupID); err != nil {
		s.logger.Error("remover senha de desinstalação do grupo", "group_id", groupID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "uninstall_protection.group_password_removed", "device_group", groupID, map[string]any{
		"previous_updated_at": existing.UpdatedAt,
	}, requestIP(r))
	go s.pushUninstallProtectionForGroup(context.Background(), groupID)
	s.handleGetDeviceGroupUninstallPassword(w, r)
}

func (s *Server) handleGetDeviceUninstallProtection(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	if _, err := s.queries.GetDeviceByID(r.Context(), deviceID); errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	} else if err != nil {
		s.logger.Error("consultar dispositivo para proteção de desinstalação", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"protection": s.deviceUninstallProtectionView(r.Context(), deviceID)})
}

func (s *Server) handlePutDeviceUninstallPassword(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	if _, err := s.queries.GetDeviceByID(r.Context(), deviceID); errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	} else if err != nil {
		s.logger.Error("consultar dispositivo para proteção de desinstalação", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	now := time.Now().UnixMilli()
	if !s.writeUninstallPasswordMutation(w, r, func(hash string) error {
		return s.queries.UpsertDeviceUninstallPassword(r.Context(), storegen.UpsertDeviceUninstallPasswordParams{
			DeviceID: deviceID, PasswordHash: hash, CreatedBy: nullString(current.User.ID), CreatedAt: now, UpdatedAt: now,
		})
	}) {
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "uninstall_protection.device_password_set", "device", deviceID, nil, requestIP(r))
	go s.pushUninstallProtection(context.Background(), deviceID)
	s.handleGetDeviceUninstallProtection(w, r)
}

func (s *Server) handleDeleteDeviceUninstallPassword(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	existing, err := s.queries.GetDeviceUninstallPassword(r.Context(), deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "uninstall_password_not_found", "o dispositivo não possui senha individual de desinstalação")
		return
	}
	if err != nil {
		s.logger.Error("ler senha de desinstalação do dispositivo", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := s.queries.DeleteDeviceUninstallPassword(r.Context(), deviceID); err != nil {
		s.logger.Error("remover senha de desinstalação do dispositivo", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "uninstall_protection.device_password_removed", "device", deviceID, map[string]any{
		"previous_updated_at": existing.UpdatedAt,
	}, requestIP(r))
	go s.pushUninstallProtection(context.Background(), deviceID)
	s.handleGetDeviceUninstallProtection(w, r)
}
