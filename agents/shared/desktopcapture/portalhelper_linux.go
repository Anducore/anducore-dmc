//go:build linux

package desktopcapture

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// Captura de tela em sessões Wayland pelo portal XDG
// (org.freedesktop.portal.Screenshot), o único mecanismo legítimo remanescente
// no GNOME atual: a interface privada do shell aceita somente os backends de
// portal e o daemon de teclas de mídia, e nem o gnome-screenshot consegue mais
// utilizá-la.
//
// O portal exige permissão registrada no permission store da sessão. Processos
// fora de sandbox recebem o app-id vazio (""). O helper semeia a permissão
// "yes" para o app-id vazio antes da primeira captura — decisão consciente do
// produto: o agente é software de gerenciamento instalado pelo administrador e
// a autorização efetiva ao usuário local é governada pela política de
// consentimento do DMC (indicação/consentimento), que permanece íntegra acima
// desta camada. Sem a semeadura, o backend GNOME exibe um diálogo interativo
// do sistema a cada captura, inviabilizando máquinas não supervisionadas —
// exatamente o cenário que a política por dispositivo precisa atender.

const (
	portalPermissionTable = "screenshot"
	portalPermissionID    = "screenshot"
	portalCaptureTimeout  = 15 * time.Second
)

func portalSessionBus() (*dbus.Conn, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("conectar ao barramento de sessão do usuário: %w", err)
	}
	return conn, nil
}

// ensurePortalScreenshotPermission garante a permissão de captura no
// permission store da sessão. Falhas são devolvidas ao chamador porque sem a
// permissão o backend cai no caminho interativo, mas a captura ainda é
// tentada pelo chamador como contingência.
func ensurePortalScreenshotPermission(conn *dbus.Conn) error {
	store := conn.Object("org.freedesktop.impl.portal.PermissionStore", "/org/freedesktop/impl/portal/PermissionStore")
	current := make(map[string][]string)
	variant := dbus.Variant{}
	call := store.Call("org.freedesktop.impl.portal.PermissionStore.Lookup", 0, portalPermissionTable, portalPermissionID)
	if call.Err == nil && len(call.Body) >= 1 {
		if permissions, ok := call.Body[0].(map[string][]string); ok {
			current = permissions
		}
		if len(call.Body) >= 2 {
			if v, ok := call.Body[1].(dbus.Variant); ok {
				variant = v
			}
		}
	}
	for _, permission := range current[""] {
		if permission == "yes" {
			return nil
		}
	}
	permissions := map[string][]string{"": {"yes"}}
	if set := store.Call("org.freedesktop.impl.portal.PermissionStore.Set", 0, portalPermissionTable, true, portalPermissionID, permissions, variant); set.Err != nil {
		return fmt.Errorf("registrar permissão de captura no portal da sessão: %w", set.Err)
	}
	return nil
}

// probePortalXDG verifica se o portal de captura está presente na sessão sem
// executar captura. Usado pela sondagem de capacidades, executada dentro da
// sessão gráfica do usuário.
func probePortalXDG() error {
	conn, err := portalSessionBus()
	if err != nil {
		return err
	}
	defer conn.Close()
	var hasOwner bool
	if err := conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, "org.freedesktop.portal.Desktop").Store(&hasOwner); err != nil {
		return fmt.Errorf("consultar presença do portal no barramento: %w", err)
	}
	if !hasOwner {
		return fmt.Errorf("o serviço org.freedesktop.portal.Desktop não está presente na sessão")
	}
	return nil
}

// capturePortalXDG executa uma captura única pela interface Screenshot do
// portal e escreve o PNG resultante em output. Deve rodar dentro da sessão
// gráfica do usuário (helper), nunca como root.
func capturePortalXDG(output io.Writer) error {
	conn, err := portalSessionBus()
	if err != nil {
		return err
	}
	defer conn.Close()

	if err := ensurePortalScreenshotPermission(conn); err != nil {
		// A captura ainda é tentada: alguns backends concedem permissão por
		// outros meios ou podem já tê-la persistida por versão anterior.
		_, _ = fmt.Fprintln(os.Stderr, "aviso: "+err.Error())
	}

	if err := conn.AddMatchSignal(
		dbus.WithMatchInterface("org.freedesktop.portal.Request"),
		dbus.WithMatchMember("Response"),
	); err != nil {
		return fmt.Errorf("registrar escuta de resposta do portal: %w", err)
	}
	return capturePortalXDGOnBus(conn, output)
}

// capturePortalXDGOnBus executa uma captura única reutilizando uma conexão de
// barramento já aberta e com a escuta de resposta registrada. O streaming
// contínuo usa este caminho para não repetir autenticação D-Bus por frame.
func capturePortalXDGOnBus(conn *dbus.Conn, output io.Writer) error {
	signals := make(chan *dbus.Signal, 8)
	conn.Signal(signals)
	defer conn.RemoveSignal(signals)

	tokenBytes := make([]byte, 8)
	if _, err := rand.Read(tokenBytes); err != nil {
		return err
	}
	token := "dmc" + hex.EncodeToString(tokenBytes)
	options := map[string]dbus.Variant{
		"interactive":  dbus.MakeVariant(false),
		"handle_token": dbus.MakeVariant(token),
	}
	portal := conn.Object("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop")
	call := portal.Call("org.freedesktop.portal.Screenshot.Screenshot", 0, "", options)
	if call.Err != nil {
		return fmt.Errorf("solicitar captura ao portal da sessão: %w", call.Err)
	}
	if len(call.Body) == 0 {
		return fmt.Errorf("o portal não retornou o identificador da requisição")
	}
	requestPath, ok := call.Body[0].(dbus.ObjectPath)
	if !ok {
		return fmt.Errorf("identificador de requisição do portal em formato inesperado")
	}

	deadline := time.After(portalCaptureTimeout)
	for {
		select {
		case signal := <-signals:
			if signal == nil || signal.Path != requestPath || len(signal.Body) < 2 {
				continue
			}
			response, ok := signal.Body[0].(uint32)
			if !ok {
				continue
			}
			if response != 0 {
				return fmt.Errorf("o portal recusou ou cancelou a captura (código %d)", response)
			}
			results, ok := signal.Body[1].(map[string]dbus.Variant)
			if !ok {
				return fmt.Errorf("resultado do portal em formato inesperado")
			}
			uriVariant, ok := results["uri"]
			if !ok {
				return fmt.Errorf("o portal não retornou o arquivo de imagem")
			}
			uri, ok := uriVariant.Value().(string)
			if !ok || uri == "" {
				return fmt.Errorf("endereço do arquivo de imagem inválido")
			}
			return readPortalCaptureFile(uri, output)
		case <-deadline:
			return fmt.Errorf("o portal não respondeu dentro do tempo limite")
		}
	}
}

func readPortalCaptureFile(uri string, output io.Writer) error {
	if !strings.HasPrefix(uri, "file://") {
		return fmt.Errorf("endereço de imagem do portal não é arquivo local")
	}
	path, err := url.PathUnescape(strings.TrimPrefix(uri, "file://"))
	if err != nil {
		return fmt.Errorf("decodificar endereço da imagem do portal: %w", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("ler imagem produzida pelo portal: %w", err)
	}
	// O backend GNOME grava sempre no mesmo caminho fixo da pasta de imagens
	// do usuário; removemos o resíduo para não acumular capturas na home.
	defer os.Remove(path)
	if len(data) == 0 {
		return fmt.Errorf("imagem produzida pelo portal está vazia")
	}
	if len(data) > maxCapturePNGBytes {
		return fmt.Errorf("imagem produzida pelo portal excede o limite seguro")
	}
	if _, err := output.Write(data); err != nil {
		return fmt.Errorf("gravar imagem de captura: %w", err)
	}
	return nil
}
