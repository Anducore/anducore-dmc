//go:build linux

package serverupdate

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/anducore/anducore-dmc/packages/updatemeta"
	"golang.org/x/sys/unix"
)

const (
	linuxUpdateRequestFile   = "apply-request.json"
	linuxUpdateResultFile    = "apply-result.json"
	linuxUpdateRequestSchema = "dmc.server.update-request/v1"
	linuxUpdateResultSchema  = "dmc.server.update-result/v1"
)

var linuxUpdateStateDir = "/var/lib/dmc-server/server-updates"
var linuxHelperStagingDir = "/var/lib/dmc-server-update-helper"
var linuxSystemdPathActive = ensureLinuxUpdatePathActive

var ErrNoLinuxUpdateRequest = errors.New("não há solicitação de atualização pendente")

type linuxUpdateRequest struct {
	Schema      string              `json:"schema"`
	OperationID string              `json:"operation_id"`
	PackageFile string              `json:"package_file"`
	RequestedAt int64               `json:"requested_at"`
	Update      updatemeta.Manifest `json:"update"`
}

type linuxUpdateResult struct {
	Schema        string `json:"schema"`
	OperationID   string `json:"operation_id"`
	TargetVersion string `json:"target_version"`
	Success       bool   `json:"success"`
	Error         string `json:"error,omitempty"`
	LogFile       string `json:"log_file,omitempty"`
	FinishedAt    int64  `json:"finished_at"`
}

func WriteInstallerMetadata(packagePath string, manifest updatemeta.Manifest) error {
	encoded, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	return os.WriteFile(packagePath+".update.json", append(encoded, '\n'), 0o600)
}

func StartInstaller(packagePath, _ string) error {
	manifest, err := readInstallerMetadata(packagePath)
	if err != nil {
		return err
	}
	if manifest.OSType != "linux" || !linuxArchitectureSupported(manifest.Arch) || manifest.Arch != runtime.GOARCH {
		return fmt.Errorf("pacote de atualização incompatível com esta plataforma (%s/%s)", manifest.OSType, manifest.Arch)
	}
	if filepath.Clean(filepath.Dir(packagePath)) != filepath.Clean(linuxUpdateStateDir) {
		return errors.New("pacote de atualização fora da área controlada de atualização do servidor")
	}
	if filepath.Base(packagePath) != manifest.FileName {
		return errors.New("nome do pacote de atualização diverge do manifesto assinado")
	}
	if err := linuxSystemdPathActive(); err != nil {
		return err
	}
	operationID, err := linuxOperationID()
	if err != nil {
		return err
	}
	request := linuxUpdateRequest{
		Schema:      linuxUpdateRequestSchema,
		OperationID: operationID,
		PackageFile: manifest.FileName,
		RequestedAt: time.Now().UnixMilli(),
		Update:      manifest,
	}
	encoded, err := json.Marshal(request)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(linuxUpdateStateDir)
	if err != nil {
		return fmt.Errorf("abrir área controlada de atualização: %w", err)
	}
	defer root.Close()
	temporaryName := "." + linuxUpdateRequestFile + ".tmp"
	if err := root.WriteFile(temporaryName, append(encoded, '\n'), 0o600); err != nil {
		return fmt.Errorf("gravar solicitação de atualização: %w", err)
	}
	if err := root.Rename(temporaryName, linuxUpdateRequestFile); err != nil {
		_ = root.Remove(temporaryName)
		return fmt.Errorf("ativar solicitação de atualização: %w", err)
	}
	if directory, err := os.Open(linuxUpdateStateDir); err == nil {
		_ = directory.Sync()
		_ = directory.Close()
	}
	return nil
}

func readInstallerMetadata(packagePath string) (updatemeta.Manifest, error) {
	var manifest updatemeta.Manifest
	encoded, err := os.ReadFile(packagePath + ".update.json")
	if err != nil {
		return manifest, fmt.Errorf("ler metadados assinados do pacote: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return manifest, fmt.Errorf("decodificar metadados assinados do pacote: %w", err)
	}
	if err := updatemeta.ValidateServerUnsigned(manifest); err != nil {
		return manifest, err
	}
	return manifest, nil
}

func linuxArchitectureSupported(arch string) bool {
	return arch == "amd64" || arch == "arm64"
}

func linuxOperationID() (string, error) {
	randomBytes := make([]byte, 8)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", fmt.Errorf("gerar identificador da operação de atualização: %w", err)
	}
	return fmt.Sprintf("%d-%s", time.Now().Unix(), hex.EncodeToString(randomBytes)), nil
}

func ensureLinuxUpdatePathActive() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "systemctl", "is-active", "--quiet", "dmc-server-update-helper.path")
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("monitor systemd dmc-server-update-helper.path não está ativo: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func RunLinuxUpdateHelper(requestPath, updatePublicKey, currentVersion string, output io.Writer) error {
	if filepath.Base(requestPath) != linuxUpdateRequestFile {
		return errors.New("caminho de solicitação de atualização inválido")
	}
	stateDir := filepath.Dir(requestPath)
	root, err := os.OpenRoot(stateDir)
	if err != nil {
		return fmt.Errorf("abrir área controlada de atualização: %w", err)
	}
	defer root.Close()

	processingName := linuxUpdateRequestFile + ".processing"
	if err := root.Rename(linuxUpdateRequestFile, processingName); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ErrNoLinuxUpdateRequest
		}
		return fmt.Errorf("reivindicar solicitação de atualização: %w", err)
	}
	defer root.Remove(processingName)

	request, err := readLinuxUpdateRequest(root, processingName)
	if err != nil {
		writeLinuxUpdateResult(stateDir, linuxUpdateResult{Schema: linuxUpdateResultSchema, Success: false, Error: err.Error(), FinishedAt: time.Now().UnixMilli()})
		return err
	}
	logPath, logFile, logErr := openLinuxUpdateLog(request)
	if logErr != nil {
		writeLinuxUpdateResult(stateDir, linuxUpdateResult{Schema: linuxUpdateResultSchema, OperationID: request.OperationID, TargetVersion: request.Update.Version, Success: false, Error: logErr.Error(), FinishedAt: time.Now().UnixMilli()})
		return logErr
	}
	defer logFile.Close()
	logger := io.MultiWriter(output, logFile)

	err = applyLinuxUpdateRequest(root, request, updatePublicKey, currentVersion, logger)
	result := linuxUpdateResult{
		Schema:        linuxUpdateResultSchema,
		OperationID:   request.OperationID,
		TargetVersion: request.Update.Version,
		Success:       err == nil,
		LogFile:       logPath,
		FinishedAt:    time.Now().UnixMilli(),
	}
	if err != nil {
		result.Error = err.Error()
	}
	writeLinuxUpdateResult(stateDir, result)
	return err
}

func readLinuxUpdateRequest(root *os.Root, name string) (linuxUpdateRequest, error) {
	var request linuxUpdateRequest
	info, err := root.Lstat(name)
	if err != nil {
		return request, fmt.Errorf("ler solicitação de atualização: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() > 1024*1024 {
		return request, errors.New("solicitação de atualização inválida")
	}
	file, err := root.Open(name)
	if err != nil {
		return request, fmt.Errorf("abrir solicitação de atualização: %w", err)
	}
	defer file.Close()
	decoder := json.NewDecoder(io.LimitReader(file, 1024*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		return request, fmt.Errorf("decodificar solicitação de atualização: %w", err)
	}
	if request.Schema != linuxUpdateRequestSchema || !validLinuxOperationID(request.OperationID) || request.PackageFile == "" {
		return request, errors.New("solicitação de atualização incompleta ou inválida")
	}
	if request.PackageFile != request.Update.FileName {
		return request, errors.New("arquivo da solicitação diverge do manifesto assinado")
	}
	return request, nil
}

func validLinuxOperationID(value string) bool {
	if len(value) < 8 || len(value) > 64 {
		return false
	}
	for _, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '-' {
			continue
		}
		return false
	}
	return true
}

func openLinuxUpdateLog(request linuxUpdateRequest) (string, *os.File, error) {
	logDir := filepath.Join(linuxHelperStagingDir, "logs")
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		return "", nil, fmt.Errorf("criar diretório de logs da atualização: %w", err)
	}
	if err := os.Chmod(logDir, 0o700); err != nil {
		return "", nil, fmt.Errorf("restringir diretório de logs da atualização: %w", err)
	}
	name := "server-update-" + strings.ReplaceAll(request.Update.Version, ".", "-") + "-" + request.OperationID + ".log"
	path := filepath.Join(logDir, name)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return "", nil, fmt.Errorf("abrir log da atualização: %w", err)
	}
	return path, file, nil
}

func applyLinuxUpdateRequest(root *os.Root, request linuxUpdateRequest, updatePublicKey, currentVersion string, output io.Writer) error {
	logLinuxUpdate(output, "iniciando helper de atualização para %s", request.Update.Version)
	if err := updatemeta.VerifyServer(request.Update, updatePublicKey); err != nil {
		return fmt.Errorf("validação criptográfica dos metadados falhou: %w", err)
	}
	if request.Update.OSType != "linux" || request.Update.Arch != runtime.GOARCH || !linuxArchitectureSupported(request.Update.Arch) {
		return fmt.Errorf("pacote para plataforma incompatível (%s/%s)", request.Update.OSType, request.Update.Arch)
	}
	if !updatemeta.IsNewer(request.Update.Version, currentVersion) {
		return fmt.Errorf("versão de destino %s não é mais nova que a versão instalada %s", request.Update.Version, currentVersion)
	}
	stagedPath, err := stageVerifiedLinuxPackage(root, request)
	if err != nil {
		return err
	}
	defer os.Remove(stagedPath)
	if err := validateLinuxDebMetadata(stagedPath, request.Update, output); err != nil {
		return err
	}
	if err := runLinuxCommandLogged(output, "dpkg", "--force-confdef", "--force-confold", "-i", stagedPath); err != nil {
		logLinuxUpdate(output, "dpkg falhou; tentando reiniciar a versão anterior do serviço")
		_ = runLinuxCommandLogged(output, "systemctl", "start", "dmc-server.service")
		return fmt.Errorf("instalação do pacote DEB falhou: %w", err)
	}
	logLinuxUpdate(output, "pacote DEB instalado com sucesso")
	return nil
}

func stageVerifiedLinuxPackage(root *os.Root, request linuxUpdateRequest) (string, error) {
	if err := os.MkdirAll(linuxHelperStagingDir, 0o700); err != nil {
		return "", fmt.Errorf("criar área staging do helper: %w", err)
	}
	if err := os.Chmod(linuxHelperStagingDir, 0o700); err != nil {
		return "", fmt.Errorf("restringir área staging do helper: %w", err)
	}
	source, err := root.Open(request.PackageFile)
	if err != nil {
		return "", fmt.Errorf("abrir pacote de atualização: %w", err)
	}
	defer source.Close()
	temporaryPath := filepath.Join(linuxHelperStagingDir, "package-"+request.OperationID+".deb.tmp")
	finalPath := filepath.Join(linuxHelperStagingDir, "package-"+request.OperationID+".deb")
	_ = os.Remove(temporaryPath)
	target, err := os.OpenFile(temporaryPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", fmt.Errorf("criar cópia staging do pacote: %w", err)
	}
	removeTemporary := true
	defer func() {
		_ = target.Close()
		if removeTemporary {
			_ = os.Remove(temporaryPath)
		}
	}()
	hash := sha256.New()
	written, err := io.Copy(io.MultiWriter(target, hash), source)
	if err != nil {
		return "", fmt.Errorf("copiar pacote para área staging: %w", err)
	}
	if uint64(written) != request.Update.SizeBytes {
		return "", fmt.Errorf("tamanho do pacote diverge do manifesto assinado: esperado=%d recebido=%d", request.Update.SizeBytes, written)
	}
	if actual := hex.EncodeToString(hash.Sum(nil)); actual != strings.ToLower(request.Update.SHA256) {
		return "", errors.New("sha256 do pacote diverge do manifesto assinado")
	}
	if err := target.Sync(); err != nil {
		return "", err
	}
	if err := target.Close(); err != nil {
		return "", err
	}
	_ = os.Remove(finalPath)
	if err := os.Rename(temporaryPath, finalPath); err != nil {
		return "", fmt.Errorf("finalizar cópia staging do pacote: %w", err)
	}
	removeTemporary = false
	return finalPath, nil
}

func parseLinuxDebFields(output string, names []string) []string {
	lines := strings.Split(output, "\n")
	if len(lines) != len(names) {
		return nil
	}
	fields := make([]string, len(lines))
	for index, line := range lines {
		value := strings.TrimSpace(line)
		prefix := names[index] + ":"
		if strings.HasPrefix(value, prefix) {
			value = strings.TrimSpace(strings.TrimPrefix(value, prefix))
		}
		if value == "" {
			return nil
		}
		fields[index] = value
	}
	return fields
}

func validateLinuxDebMetadata(packagePath string, manifest updatemeta.Manifest, output io.Writer) error {
	command := exec.Command("dpkg-deb", "-f", packagePath, "Package", "Version", "Architecture")
	encoded, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("inspecionar metadados do pacote DEB: %w: %s", err, strings.TrimSpace(string(encoded)))
	}
	fields := parseLinuxDebFields(strings.TrimSpace(string(encoded)), []string{"Package", "Version", "Architecture"})
	if len(fields) != 3 {
		return errors.New("metadados do pacote DEB incompletos")
	}
	if fields[0] != "dmc-server" || fields[1] != manifest.Version || fields[2] != manifest.Arch {
		return fmt.Errorf("metadados do pacote DEB divergem do manifesto assinado: package=%s version=%s arch=%s", fields[0], fields[1], fields[2])
	}
	logLinuxUpdate(output, "metadados DEB conferidos: pacote=%s versão=%s arquitetura=%s", fields[0], fields[1], fields[2])
	return nil
}

func runLinuxCommandLogged(output io.Writer, name string, args ...string) error {
	logLinuxUpdate(output, "executando %s %s", name, strings.Join(args, " "))
	command := exec.Command(name, args...)
	command.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
	encoded, err := command.CombinedOutput()
	if len(encoded) > 0 {
		_, _ = output.Write(encoded)
		if encoded[len(encoded)-1] != '\n' {
			_, _ = output.Write([]byte("\n"))
		}
	}
	if err != nil {
		return fmt.Errorf("%s retornou erro: %w", name, err)
	}
	return nil
}

func writeLinuxUpdateResult(stateDir string, result linuxUpdateResult) {
	encoded, err := json.Marshal(result)
	if err != nil {
		return
	}
	directory, err := os.Open(stateDir)
	if err != nil {
		return
	}
	defer directory.Close()
	temporaryName := "." + linuxUpdateResultFile + ".tmp"
	_ = unix.Unlinkat(int(directory.Fd()), temporaryName, 0)
	fd, err := unix.Openat(int(directory.Fd()), temporaryName, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o644)
	if err != nil {
		return
	}
	file := os.NewFile(uintptr(fd), temporaryName)
	if file == nil {
		_ = unix.Close(fd)
		return
	}
	if err := file.Chmod(0o644); err != nil {
		_ = file.Close()
		_ = unix.Unlinkat(int(directory.Fd()), temporaryName, 0)
		return
	}
	if _, err := file.Write(append(encoded, '\n')); err == nil {
		_ = file.Sync()
	}
	if err := file.Close(); err != nil {
		_ = unix.Unlinkat(int(directory.Fd()), temporaryName, 0)
		return
	}
	if err := unix.Renameat(int(directory.Fd()), temporaryName, int(directory.Fd()), linuxUpdateResultFile); err != nil {
		_ = unix.Unlinkat(int(directory.Fd()), temporaryName, 0)
		return
	}
	_ = directory.Sync()
}

func logLinuxUpdate(output io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(output, time.Now().UTC().Format(time.RFC3339)+" "+format+"\n", args...)
}

func ConsumeLinuxUpdateResultFailure(stateDir, targetVersion string) (string, bool) {
	root, err := os.OpenRoot(stateDir)
	if err != nil {
		return "", false
	}
	defer root.Close()
	encoded, err := root.ReadFile(linuxUpdateResultFile)
	if err != nil || len(encoded) > 1024*1024 {
		return "", false
	}
	var result linuxUpdateResult
	if err := json.Unmarshal(encoded, &result); err != nil {
		return "", false
	}
	if result.Schema != linuxUpdateResultSchema || result.TargetVersion != targetVersion || result.Success || result.Error == "" {
		return "", false
	}
	_ = root.Remove(linuxUpdateResultFile)
	return result.Error, true
}
