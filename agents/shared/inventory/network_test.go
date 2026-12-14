package inventory

import (
	"net"
	"testing"
)

func testIPNetwork(t *testing.T, value string) *net.IPNet {
	t.Helper()
	_, network, err := net.ParseCIDR(value)
	if err != nil {
		t.Fatalf("parse CIDR %q: %v", value, err)
	}
	return network
}

func TestNetworkAddressFamily(t *testing.T) {
	tests := []struct {
		name    string
		address net.Addr
		want    string
	}{
		{name: "ipv4", address: testIPNetwork(t, "192.168.10.20/24"), want: "ipv4"},
		{name: "ipv6", address: testIPNetwork(t, "fe80::1234/64"), want: "ipv6"},
		{name: "ipv4 mapped", address: testIPNetwork(t, "::ffff:192.168.10.20/128"), want: "ipv4"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := networkAddressFamily(test.address); got != test.want {
				t.Fatalf("família=%q, esperado %q", got, test.want)
			}
		})
	}
}

func TestCollectNetworkInterfacesSeparatesFamilies(t *testing.T) {
	interfaces := collectNetworkInterfaces()
	if len(interfaces) == 0 {
		t.Skip("nenhuma interface disponível neste ambiente")
	}
	for _, networkInterface := range interfaces {
		if len(networkInterface.Ipv4Addresses)+len(networkInterface.Ipv6Addresses) > len(networkInterface.Addresses) {
			t.Fatalf("interface %s tem mais endereços classificados que endereços totais", networkInterface.Name)
		}
		for _, address := range networkInterface.Ipv4Addresses {
			parsed, _, err := net.ParseCIDR(address)
			if err != nil || parsed.To4() == nil {
				t.Fatalf("endereço IPv4 inválido na interface %s: %q", networkInterface.Name, address)
			}
		}
	}
}
