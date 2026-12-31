package app

import (
	"net"
	"testing"
)

func TestLooksLikeVirtualAdapter(t *testing.T) {
	t.Parallel()
	for _, description := range []string{
		"FlClash Tunnel",
		"Wintun Userspace Tunnel",
		"VirtualBox Host-Only Ethernet Adapter",
		"VMware Virtual Ethernet Adapter for VMnet8",
		"Hyper-V Virtual Ethernet Adapter",
		"Tailscale Tunnel",
		"Clash Meta",
	} {
		if !looksLikeVirtualAdapter(description) {
			t.Errorf("virtual adapter %q was accepted", description)
		}
	}
	for _, description := range []string{
		"Marvell AVASTAR Wireless-AC Network Controller",
		"Realtek PCIe GbE Family Controller",
		"Intel(R) Wi-Fi 6 AX201 160MHz",
	} {
		if looksLikeVirtualAdapter(description) {
			t.Errorf("physical adapter %q was rejected", description)
		}
	}
}

func TestUsableLANIPv4DoesNotHardcodeSubnets(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"169.254.1.2", "127.0.0.1", "0.0.0.0", "224.0.0.1"} {
		if usableLANIPv4(net.ParseIP(value)) {
			t.Errorf("%s should not be advertised as a LAN address", value)
		}
	}
	for _, value := range []string{"192.168.101.80", "192.168.1.23", "10.20.30.40", "172.16.1.8", "198.18.0.1"} {
		if !usableLANIPv4(net.ParseIP(value)) {
			t.Errorf("%s should be a usable IPv4 address", value)
		}
	}
}
