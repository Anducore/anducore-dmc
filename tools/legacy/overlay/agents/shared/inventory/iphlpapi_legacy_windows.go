package inventory

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Shim de IP Helper API para o build legado: golang.org/x/sys nas versões
// compatíveis com Go 1.20 não exporta GetIfTable2/MibIfTable2. Usa-se
// GetIfTable2 (presente desde o Vista — o Ex exige Windows 10 1709+ e não
// existe no Server 2012 R2), que retorna a mesma MIB_IF_TABLE2 completa.
const (
	ifMaxStringSize        = 256
	ifMaxPhysAddressLength = 32
)

type mibIfRow2 struct {
	InterfaceLuid               uint64
	InterfaceIndex              uint32
	InterfaceGuid               windows.GUID
	Alias                       [ifMaxStringSize + 1]uint16
	Description                 [ifMaxStringSize + 1]uint16
	PhysicalAddressLength       uint32
	PhysicalAddress             [ifMaxPhysAddressLength]uint8
	PermanentPhysicalAddress    [ifMaxPhysAddressLength]uint8
	Mtu                         uint32
	Type                        uint32
	TunnelType                  uint32
	MediaType                   uint32
	PhysicalMediumType          uint32
	AccessType                  uint32
	DirectionType               uint32
	InterfaceAndOperStatusFlags uint8
	OperStatus                  uint32
	AdminStatus                 uint32
	MediaConnectState           uint32
	NetworkGuid                 windows.GUID
	ConnectionType              uint32
	TransmitLinkSpeed           uint64
	ReceiveLinkSpeed            uint64
	InOctets                    uint64
	InUcastPkts                 uint64
	InNUcastPkts                uint64
	InDiscards                  uint64
	InErrors                    uint64
	InUnknownProtos             uint64
	InUcastOctets               uint64
	InMulticastOctets           uint64
	InBroadcastOctets           uint64
	OutOctets                   uint64
	OutUcastPkts                uint64
	OutNUcastPkts               uint64
	OutDiscards                 uint64
	OutErrors                   uint64
	OutUcastOctets              uint64
	OutMulticastOctets          uint64
	OutBroadcastOctets          uint64
	OutQLen                     uint64
}

type mibIfTable2 struct {
	NumEntries uint32
	Table      [1]mibIfRow2
}

var (
	modIphlpapi      = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetIfTable2  = modIphlpapi.NewProc("GetIfTable2")
	procFreeMibTable = modIphlpapi.NewProc("FreeMibTable")
)

func getIfTable2() (*mibIfTable2, error) {
	var table *mibIfTable2
	result, _, callErr := procGetIfTable2.Call(uintptr(unsafe.Pointer(&table)))
	if result != 0 {
		if callErr != syscall.Errno(0) {
			return nil, callErr
		}
		return nil, syscall.Errno(result)
	}
	return table, nil
}

func freeMibTable(table *mibIfTable2) {
	_, _, _ = procFreeMibTable.Call(uintptr(unsafe.Pointer(table)))
}
