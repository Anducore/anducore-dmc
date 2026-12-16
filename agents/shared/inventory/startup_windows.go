//go:build windows

package inventory

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const windowsStartupDisabledSubkey = "AnducoreDMC-Disabled"

type windowsStartupLocation struct {
	hive      registry.Key
	hiveName  string
	path      string
	mechanism string
	scope     string
	user      string
	idUser    string
}

type windowsStartupReference struct {
	item          *agentv1.StartupProgram
	hive          registry.Key
	currentPath   string
	canonicalPath string
	valueName     string
	enabled       bool
}

func windowsStartupSystemLocations() []windowsStartupLocation {
	locations := make([]windowsStartupLocation, 0, 8)
	for _, suffix := range []string{`SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, `SOFTWARE\Microsoft\Windows\CurrentVersion\RunOnce`, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Run`, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\RunOnce`} {
		mechanism := "registry_run"
		if strings.HasSuffix(suffix, "RunOnce") {
			mechanism = "registry_runonce"
		}
		locations = append(locations, windowsStartupLocation{
			hive: registry.LOCAL_MACHINE, hiveName: "HKLM", path: suffix, mechanism: mechanism, scope: "system",
		})
	}
	return locations
}

func windowsStartupAccountName(sidText string) string {
	sid, err := windows.StringToSid(sidText)
	if err != nil {
		return sidText
	}
	account, domain, _, err := sid.LookupAccount("")
	if err != nil || account == "" {
		return sidText
	}
	if domain != "" {
		return domain + `\` + account
	}
	return account
}

func windowsStartupUserLocations() ([]windowsStartupLocation, bool) {
	usersKey, err := registry.OpenKey(registry.USERS, "", registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil, true
	}
	defer usersKey.Close()
	sids, err := usersKey.ReadSubKeyNames(0)
	if err != nil {
		return nil, true
	}
	locations := make([]windowsStartupLocation, 0, len(sids)*4)
	for _, sid := range sids {
		if !strings.HasPrefix(sid, "S-1-5-21-") || strings.HasSuffix(strings.ToLower(sid), "_classes") {
			continue
		}
		for _, suffix := range []string{`Software\Microsoft\Windows\CurrentVersion\Run`, `Software\Microsoft\Windows\CurrentVersion\RunOnce`, `Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Run`, `Software\WOW6432Node\Microsoft\Windows\CurrentVersion\RunOnce`} {
			mechanism := "registry_run"
			if strings.HasSuffix(suffix, "RunOnce") {
				mechanism = "registry_runonce"
			}
			locations = append(locations, windowsStartupLocation{
				hive: registry.USERS, hiveName: "HKU", path: sid + `\` + suffix, mechanism: mechanism, scope: "user", user: windowsStartupAccountName(sid), idUser: sid,
			})
		}
	}
	return locations, false
}

func readWindowsStartupValues(key registry.Key) ([]string, error) {
	names, err := key.ReadValueNames(0)
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	return names, nil
}

func scanWindowsStartupLocation(location windowsStartupLocation) ([]windowsStartupReference, error) {
	references := make([]windowsStartupReference, 0)
	locationLabel := location.hiveName + `\` + location.path
	scanKey := func(path string, enabled bool) error {
		key, err := registry.OpenKey(location.hive, path, registry.QUERY_VALUE)
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		defer key.Close()
		names, err := readWindowsStartupValues(key)
		if err != nil {
			return err
		}
		for _, valueName := range names {
			if valueName == "" {
				continue
			}
			command, _, err := key.GetStringValue(valueName)
			if err != nil {
				continue
			}
			if len(command) > 4096 {
				command = command[:4096]
			}
			idUser := location.idUser
			if idUser == "" {
				idUser = location.user
			}
			id := startupProgramID(location.mechanism, location.scope, idUser, locationLabel, valueName)
			item := &agentv1.StartupProgram{
				Id: id, Name: valueName, Command: command, Scope: location.scope, Mechanism: location.mechanism,
				Location: locationLabel, User: location.user, Enabled: enabled, CanToggle: true,
			}
			references = append(references, windowsStartupReference{
				item: item, hive: location.hive, currentPath: path, canonicalPath: location.path, valueName: valueName, enabled: enabled,
			})
		}
		return nil
	}
	if err := scanKey(location.path, true); err != nil {
		return references, err
	}
	if err := scanKey(location.path+`\`+windowsStartupDisabledSubkey, false); err != nil {
		return references, err
	}
	return references, nil
}

func scanWindowsStartupPrograms() ([]windowsStartupReference, []string, bool) {
	locations := windowsStartupSystemLocations()
	userLocations, userEnumerationFailed := windowsStartupUserLocations()
	locations = append(locations, userLocations...)
	missingSources := []string{"startup_folder", "scheduled_tasks", "offline_user_hives"}
	hadErrors := userEnumerationFailed
	if userEnumerationFailed {
		missingSources = appendMissingStartupSource(missingSources, "loaded_user_hives")
	}
	references := make([]windowsStartupReference, 0, 64)
	for _, location := range locations {
		locationReferences, err := scanWindowsStartupLocation(location)
		references = append(references, locationReferences...)
		if err != nil {
			hadErrors = true
		}
	}
	byID := make(map[string]windowsStartupReference, len(references))
	for _, reference := range references {
		current, exists := byID[reference.item.Id]
		if !exists || (!current.enabled && reference.enabled) {
			byID[reference.item.Id] = reference
		}
	}
	unique := make([]windowsStartupReference, 0, len(byID))
	for _, reference := range byID {
		unique = append(unique, reference)
	}
	sort.Slice(unique, func(i, j int) bool {
		if unique[i].item.Scope != unique[j].item.Scope {
			return unique[i].item.Scope < unique[j].item.Scope
		}
		return strings.ToLower(unique[i].item.Name) < strings.ToLower(unique[j].item.Name)
	})
	return unique, missingSources, hadErrors
}

func collectWindowsStartupPrograms() *agentv1.StartupProgramInventory {
	references, missingSources, hadErrors := scanWindowsStartupPrograms()
	items := make([]*agentv1.StartupProgram, 0, len(references))
	for _, reference := range references {
		items = append(items, reference.item)
	}
	return finishStartupProgramInventory(items, missingSources, hadErrors)
}

func findWindowsStartupProgram(programID string) (windowsStartupReference, error) {
	references, _, _ := scanWindowsStartupPrograms()
	for _, reference := range references {
		if reference.item.Id == programID {
			return reference, nil
		}
	}
	return windowsStartupReference{}, errors.New("programa de inicialização não encontrado ou inventário desatualizado")
}

func writeWindowsStartupRegistryString(key registry.Key, name, value string, valueType uint32) error {
	if valueType == registry.EXPAND_SZ {
		return key.SetExpandStringValue(name, value)
	}
	return key.SetStringValue(name, value)
}

func removeWindowsStartupDisabledSubkeyIfEmpty(hive registry.Key, canonicalPath string) {
	disabledPath := canonicalPath + `\` + windowsStartupDisabledSubkey
	key, err := registry.OpenKey(hive, disabledPath, registry.QUERY_VALUE)
	if err != nil {
		return
	}
	names, err := key.ReadValueNames(0)
	_ = key.Close()
	if err == nil && len(names) == 0 {
		_ = registry.DeleteKey(hive, disabledPath)
	}
}

func moveWindowsStartupRegistryValue(reference windowsStartupReference, enable bool) error {
	sourceKey, err := registry.OpenKey(reference.hive, reference.currentPath, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("abrir origem no registro: %w", err)
	}
	defer sourceKey.Close()
	command, valueType, err := sourceKey.GetStringValue(reference.valueName)
	if err != nil {
		return fmt.Errorf("ler valor de inicialização: %w", err)
	}

	var targetKey registry.Key
	if enable {
		targetKey, err = registry.OpenKey(reference.hive, reference.canonicalPath, registry.QUERY_VALUE|registry.SET_VALUE)
		if err != nil {
			return fmt.Errorf("abrir destino no registro: %w", err)
		}
	} else {
		parentKey, parentErr := registry.OpenKey(reference.hive, reference.canonicalPath, registry.QUERY_VALUE|registry.SET_VALUE|registry.CREATE_SUB_KEY)
		if parentErr != nil {
			return fmt.Errorf("abrir chave ativa no registro: %w", parentErr)
		}
		var openedExisting bool
		targetKey, openedExisting, err = registry.CreateKey(parentKey, windowsStartupDisabledSubkey, registry.QUERY_VALUE|registry.SET_VALUE)
		_ = parentKey.Close()
		_ = openedExisting
		if err != nil {
			return fmt.Errorf("criar chave reversível de desativação: %w", err)
		}
	}
	defer targetKey.Close()

	if existingCommand, existingType, targetErr := targetKey.GetStringValue(reference.valueName); targetErr == nil {
		if existingCommand != command || existingType != valueType {
			return errors.New("já existe um valor diferente com o mesmo nome no destino; a alteração foi recusada para evitar sobrescrita")
		}
	} else if !errors.Is(targetErr, registry.ErrNotExist) {
		return fmt.Errorf("verificar colisão no destino: %w", targetErr)
	}
	if err := writeWindowsStartupRegistryString(targetKey, reference.valueName, command, valueType); err != nil {
		return fmt.Errorf("gravar valor no destino: %w", err)
	}
	if err := sourceKey.DeleteValue(reference.valueName); err != nil {
		return fmt.Errorf("remover valor da origem após copiar: %w", err)
	}
	if enable {
		removeWindowsStartupDisabledSubkeyIfEmpty(reference.hive, reference.canonicalPath)
	}
	return nil
}

// ApplyStartupProgramOperation alterna entradas Run/RunOnce movendo o valor para
// uma subchave controlada pelo DMC. Valores em subchaves não são executados pelo
// Windows, o que torna a desativação reversível sem apagar o comando original.
func (c *windowsCollector) ApplyStartupProgramOperation(ctx context.Context, request *agentv1.StartupProgramOperationRequest) *agentv1.StartupProgramOperationResult {
	result := &agentv1.StartupProgramOperationResult{RequestId: request.GetRequestId(), State: "failed", TimestampMs: time.Now().UnixMilli()}
	operation := strings.ToLower(strings.TrimSpace(request.GetOperation()))
	if operation != "enable" && operation != "disable" {
		result.Error = "operação deve ser enable ou disable"
		return result
	}
	select {
	case <-ctx.Done():
		result.Error = "operação cancelada"
		return result
	default:
	}
	reference, err := findWindowsStartupProgram(request.GetProgramId())
	if err != nil {
		result.Error = err.Error()
		return result
	}
	if !reference.item.CanToggle {
		result.State = "unsupported"
		result.Error = "este mecanismo não permite alteração reversível por este agente"
		result.Program = reference.item
		return result
	}
	wantEnabled := operation == "enable"
	if reference.enabled != wantEnabled {
		if err := moveWindowsStartupRegistryValue(reference, wantEnabled); err != nil {
			result.Error = err.Error()
			return result
		}
	}
	if updated, err := findWindowsStartupProgram(request.GetProgramId()); err == nil {
		result.Program = updated.item
	} else {
		result.Program = reference.item
		result.Program.Enabled = wantEnabled
	}
	result.State = "ok"
	return result
}
