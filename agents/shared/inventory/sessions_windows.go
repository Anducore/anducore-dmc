//go:build windows

package inventory

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	wtsapi32DLL                    = windows.NewLazySystemDLL("wtsapi32.dll")
	procWTSEnumerateSessions       = wtsapi32DLL.NewProc("WTSEnumerateSessionsW")
	procWTSFreeMemory              = wtsapi32DLL.NewProc("WTSFreeMemory")
	procWTSQuerySessionInformation = wtsapi32DLL.NewProc("WTSQuerySessionInformationW")
)

const (
	wtsConnectStateActive       = 0
	wtsConnectStateConnected    = 1
	wtsConnectStateDisconnected = 4

	wtsInfoUserName           = 5
	wtsInfoDomainName         = 7
	wtsInfoClientProtocolType = 16
	wtsInfoLogonTime          = 18

	windowsFiletimeEpochOffset100ns = 116444736000000000
)

type wtsSessionInfo struct {
	SessionID      uint32
	WinStationName *uint16
	State          uint32
}

type wtsSessionSnapshot struct {
	SessionID      uint32
	WinStationName string
	State          uint32
}

func windowsLogonFiletimeToUnixMilli(value uint64) int64 {
	if value <= windowsFiletimeEpochOffset100ns {
		return 0
	}
	return int64((value - windowsFiletimeEpochOffset100ns) / 10000)
}

func wtsFreeMemory(pointer unsafe.Pointer) {
	if pointer != nil {
		_, _, _ = procWTSFreeMemory.Call(uintptr(pointer))
	}
}

func enumerateWTSSessions() ([]wtsSessionSnapshot, error) {
	var raw *wtsSessionInfo
	var count uint32
	result, _, callErr := procWTSEnumerateSessions.Call(
		0,
		0,
		1,
		uintptr(unsafe.Pointer(&raw)),
		uintptr(unsafe.Pointer(&count)),
	)
	if result == 0 {
		if callErr != syscall.Errno(0) {
			return nil, callErr
		}
		return nil, syscall.EINVAL
	}
	if raw == nil || count == 0 {
		return nil, nil
	}
	defer wtsFreeMemory(unsafe.Pointer(raw))
	sessions := make([]wtsSessionSnapshot, 0, count)
	for _, row := range unsafe.Slice(raw, int(count)) {
		stationName := ""
		if row.WinStationName != nil {
			stationName = windows.UTF16PtrToString(row.WinStationName)
		}
		sessions = append(sessions, wtsSessionSnapshot{SessionID: row.SessionID, WinStationName: stationName, State: row.State})
	}
	return sessions, nil
}

func queryWTSSessionString(sessionID uint32, infoClass uint32) (string, error) {
	var buffer *uint16
	var byteCount uint32
	result, _, callErr := procWTSQuerySessionInformation.Call(
		0,
		uintptr(sessionID),
		uintptr(infoClass),
		uintptr(unsafe.Pointer(&buffer)),
		uintptr(unsafe.Pointer(&byteCount)),
	)
	if result == 0 {
		if callErr != syscall.Errno(0) {
			return "", callErr
		}
		return "", syscall.EINVAL
	}
	if buffer == nil || byteCount < 2 {
		return "", nil
	}
	defer wtsFreeMemory(unsafe.Pointer(buffer))
	return strings.TrimSpace(windows.UTF16PtrToString(buffer)), nil
}

func queryWTSSessionUint32(sessionID uint32, infoClass uint32) (uint32, error) {
	var buffer *uint32
	var byteCount uint32
	result, _, callErr := procWTSQuerySessionInformation.Call(
		0,
		uintptr(sessionID),
		uintptr(infoClass),
		uintptr(unsafe.Pointer(&buffer)),
		uintptr(unsafe.Pointer(&byteCount)),
	)
	if result == 0 {
		if callErr != syscall.Errno(0) {
			return 0, callErr
		}
		return 0, syscall.EINVAL
	}
	if buffer == nil || byteCount < 4 {
		return 0, fmt.Errorf("resposta curta da sessão")
	}
	defer wtsFreeMemory(unsafe.Pointer(buffer))
	return *buffer, nil
}

func queryWTSSessionLogonTime(sessionID uint32) int64 {
	var buffer *uint64
	var byteCount uint32
	result, _, _ := procWTSQuerySessionInformation.Call(
		0,
		uintptr(sessionID),
		uintptr(wtsInfoLogonTime),
		uintptr(unsafe.Pointer(&buffer)),
		uintptr(unsafe.Pointer(&byteCount)),
	)
	if result == 0 || buffer == nil || byteCount < 8 {
		return 0
	}
	defer wtsFreeMemory(unsafe.Pointer(buffer))
	return windowsLogonFiletimeToUnixMilli(*buffer)
}

func windowsSessionState(state uint32) string {
	switch state {
	case wtsConnectStateActive, wtsConnectStateConnected:
		return "active"
	case wtsConnectStateDisconnected:
		return "disconnected"
	default:
		return "other"
	}
}

func windowsSessionType(sessionID uint32, winStationName string) string {
	protocolType, err := queryWTSSessionUint32(sessionID, wtsInfoClientProtocolType)
	if err == nil {
		switch protocolType {
		case 0:
			return "console"
		case 2:
			return "rdp"
		}
	}
	normalized := strings.ToLower(winStationName)
	if strings.Contains(normalized, "rdp") {
		return "rdp"
	}
	if strings.Contains(normalized, "console") {
		return "console"
	}
	return "unknown"
}

func readWindowsLastLoggedInUser() string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Authentication\LogonUI`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	for _, valueName := range []string{"LastLoggedOnUser", "LastLoggedOnSAMUser"} {
		value, _, err := key.GetStringValue(valueName)
		if err == nil && strings.TrimSpace(value) != "" {
			value = strings.TrimSpace(value)
			if strings.HasPrefix(value, `.\`) {
				if hostname, hostErr := windows.ComputerName(); hostErr == nil && hostname != "" {
					return hostname + `\` + strings.TrimPrefix(value, `.\`)
				}
			}
			return value
		}
	}
	return ""
}

func collectWindowsUserSessions() *agentv1.UserSessionsReport {
	report := &agentv1.UserSessionsReport{
		TimestampMs:                  time.Now().UnixMilli(),
		CollectionState:              "unavailable",
		LastLoggedInUser:             readWindowsLastLoggedInUser(),
		SupportsDisconnectedSessions: true,
	}
	rows, err := enumerateWTSSessions()
	if err != nil {
		return report
	}
	partial := false
	for _, row := range rows {
		username, err := queryWTSSessionString(row.SessionID, wtsInfoUserName)
		if err != nil {
			partial = true
			continue
		}
		if username == "" {
			continue
		}
		domain, domainErr := queryWTSSessionString(row.SessionID, wtsInfoDomainName)
		if domainErr != nil {
			partial = true
		}
		report.Sessions = append(report.Sessions, &agentv1.DeviceUserSession{
			Username:    username,
			Domain:      domain,
			SessionId:   strconv.FormatUint(uint64(row.SessionID), 10),
			State:       windowsSessionState(row.State),
			SessionType: windowsSessionType(row.SessionID, row.WinStationName),
			LogonTimeMs: queryWTSSessionLogonTime(row.SessionID),
		})
	}
	if partial {
		report.CollectionState = "partial"
	} else {
		report.CollectionState = "ok"
	}
	return report
}

func (c *windowsCollector) CollectUserSessions(ctx context.Context) (*agentv1.UserSessionsReport, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}
	return collectWindowsUserSessions(), nil
}
