package inventory

import (
	"net"
	"strings"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

func networkAddressFamily(address net.Addr) string {
	var ip net.IP
	switch value := address.(type) {
	case *net.IPNet:
		ip = value.IP
	case *net.IPAddr:
		ip = value.IP
	}
	if ip == nil {
		text := strings.SplitN(address.String(), "/", 2)[0]
		if zoneIndex := strings.IndexByte(text, '%'); zoneIndex >= 0 {
			text = text[:zoneIndex]
		}
		ip = net.ParseIP(text)
	}
	if ip == nil {
		return "other"
	}
	if ip.To4() != nil {
		return "ipv4"
	}
	return "ipv6"
}

func collectNetworkInterfaces() []*agentv1.NetworkInterfaceInventory {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	result := make([]*agentv1.NetworkInterfaceInventory, 0, len(interfaces))
	for _, item := range interfaces {
		addresses := make([]string, 0)
		ipv4Addresses := make([]string, 0)
		ipv6Addresses := make([]string, 0)
		if interfaceAddresses, err := item.Addrs(); err == nil {
			addresses = make([]string, 0, len(interfaceAddresses))
			for _, address := range interfaceAddresses {
				text := address.String()
				addresses = append(addresses, text)
				switch networkAddressFamily(address) {
				case "ipv4":
					ipv4Addresses = append(ipv4Addresses, text)
				case "ipv6":
					ipv6Addresses = append(ipv6Addresses, text)
				}
			}
		}
		result = append(result, &agentv1.NetworkInterfaceInventory{
			Name: item.Name, MacAddress: item.HardwareAddr.String(), Mtu: uint32(item.MTU), IsUp: item.Flags&net.FlagUp != 0,
			Addresses: addresses, Ipv4Addresses: ipv4Addresses, Ipv6Addresses: ipv6Addresses,
		})
	}
	return result
}
