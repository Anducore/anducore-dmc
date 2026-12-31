package httpapi

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"google.golang.org/protobuf/encoding/protojson"
)

// Conexão RDP direta como método alternativo de acesso remoto (roadmap R2):
// o servidor gera um arquivo .rdp apontando para o melhor endereço conhecido
// do dispositivo e o navegador o entrega ao cliente RDP local (mstsc no
// Windows, cliente Microsoft Remote Desktop nas demais plataformas). Nenhuma
// credencial transita pelo servidor — a autenticação fica inteiramente entre
// a estação do operador e o dispositivo. Em hosts multi-sessão (RDS) o
// logon RDP é também o mecanismo legítimo de criar uma sessão nova, que
// passa a aparecer no seletor de sessão da visualização remota; em estações
// de trabalho o Windows pode desconectar a sessão do console — a interface
// deixa isso explícito.

// rdpAddressPattern cobre hostnames, IPv4, IPv6 entre colchetes e porta
// opcional — o mesmo vocabulário aceito por "full address:s:" do mstsc.
func rdpTargetAddressValid(address string) bool {
	if address == "" || len(address) > 253 {
		return false
	}
	for _, char := range address {
		valid := (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') || char == '.' || char == '-' ||
			char == '_' || char == ':' || char == '[' || char == ']'
		if !valid {
			return false
		}
	}
	return true
}

// rdpInventoryAddress escolhe o endereço mais provável de ser alcançável pelo
// operador: primeiro IPv4 de interface ativa que não seja loopback nem
// link-local, preferindo a primeira não link-local de cada interface na
// ordem reportada pelo inventário do agente.
func rdpInventoryAddress(reportJSON string) string {
	if strings.TrimSpace(reportJSON) == "" {
		return ""
	}
	var report agentv1.InventoryReport
	if err := protojson.Unmarshal([]byte(reportJSON), &report); err != nil {
		return ""
	}
	for _, iface := range report.NetworkInterfaces {
		if !iface.GetIsUp() {
			continue
		}
		for _, raw := range iface.Addresses {
			host, _, err := net.ParseCIDR(strings.TrimSpace(raw))
			if err != nil {
				continue
			}
			ip := host.To4()
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
				continue
			}
			return ip.String()
		}
	}
	return ""
}

func sanitizeRdpFileName(host string) string {
	var builder strings.Builder
	for _, char := range strings.ToLower(strings.TrimSpace(host)) {
		if (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9') || char == '-' || char == '.' {
			builder.WriteRune(char)
		}
	}
	name := strings.Trim(builder.String(), ".-")
	if name == "" {
		name = "dispositivo"
	}
	if len(name) > 60 {
		name = name[:60]
	}
	return name
}

func (s *Server) handleDeviceRdpFile(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	device, err := s.queries.GetDeviceByID(r.Context(), deviceID)
	if err != nil {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	}
	if status, code, message := s.validateDeviceRemoteAccess(r.Context(), current.User, device, remoteAccessPermissionDesktop); code != "" {
		writeError(w, status, code, message)
		return
	}
	if !strings.Contains(strings.ToLower(device.OsType.String), "windows") {
		writeError(w, http.StatusConflict, "rdp_unsupported", "a conexão RDP direta é aplicável a dispositivos Windows")
		return
	}

	var request struct {
		Address string `json:"address"`
	}
	if r.Body != nil {
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		// Corpo vazio é aceito — a resolução automática faz o resto.
		if err := decoder.Decode(&request); err != nil && err.Error() != "EOF" {
			writeError(w, http.StatusBadRequest, "invalid_request", "pedido inválido")
			return
		}
	}
	address := strings.TrimSpace(request.Address)
	if address != "" && !rdpTargetAddressValid(address) {
		writeError(w, http.StatusBadRequest, "invalid_address", "endereço de destino inválido")
		return
	}
	source := "operator"
	if address == "" {
		if row, err := s.queries.GetDeviceInventory(r.Context(), deviceID); err == nil {
			address = rdpInventoryAddress(row.ReportJson)
		}
		source = "inventory"
	}
	if address == "" {
		address = strings.TrimSpace(device.Hostname.String)
		source = "hostname"
	}
	if address == "" || !rdpTargetAddressValid(address) {
		writeError(w, http.StatusConflict, "rdp_target_unknown", "nenhum endereço conhecido do dispositivo — informe host ou IP manualmente")
		return
	}

	fileName := "dmc-" + sanitizeRdpFileName(device.Hostname.String) + ".rdp"
	// prompt for credentials garante que o cliente RDP peça usuário/senha
	// localmente; authentication level 2 exige NLA sem impedir hosts antigos
	// configurados de outra forma (o cliente negocia o suportado).
	content := strings.Join([]string{
		"full address:s:" + address,
		"prompt for credentials:i:1",
		"authentication level:i:2",
		"session bpp:i:32",
		"screen mode id:i:2",
		"desktopwidth:i:0",
		"desktopheight:i:0",
	}, "\r\n") + "\r\n"

	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.rdp_file_requested", "device", deviceID, map[string]any{
		"address": address, "address_source": source,
	}, "")

	w.Header().Set("Content-Type", "application/rdp")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fileName))
	w.Header().Set("X-DMC-RDP-Address", address)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(content))
}
