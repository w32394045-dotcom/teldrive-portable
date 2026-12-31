package app

import (
	"net"
	"strings"
)

// looksLikeVirtualAdapter rejects adapters that exist only inside this PC:
// proxy TUN interfaces (Clash/FlClash/Mihomo), VPNs, hypervisor/WSL/Docker
// switches and host-only adapters. Such an address looks like a private LAN IP
// on this machine but no phone or other device on the Wi-Fi can reach it.
func looksLikeVirtualAdapter(description string) bool {
	text := strings.ToLower(strings.TrimSpace(description))
	if text == "" {
		return true
	}
	for _, marker := range []string{
		"flclash", "clash", "mihomo", "clash meta", "tunnel", "wintun", "wireguard",
		"tailscale", "zerotier", "openvpn", "tap-windows", "tap adapter", "vpn",
		"virtualbox", "vmware", "hyper-v", "vethernet", "wsl", "docker", "loopback",
		"npcap", "bluetooth", "teredo", "isatap", "6to4", "anyconnect", "fortinet",
		"globalprotect", "cloudflare warp", "sangfor", "easyconnect",
	} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	// Plain "TUN" / "TAP" interface names, while not rejecting ordinary words
	// such as "Fortune" or "TAP" inside a vendor name.
	for _, word := range strings.FieldsFunc(text, func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9')
	}) {
		if word == "tun" || word == "tap" || word == "meta" || word == "vpn" {
			return true
		}
	}
	return false
}

// usableLANIPv4 rejects only addresses that can never identify this machine on
// a LAN (loopback, link-local, multicast, unspecified). It deliberately does
// not hardcode a home subnet: real LANs may use any private or routed range.
// Virtual adapters are recognised by their type/description/gateway instead.
func usableLANIPv4(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil || v4.IsLoopback() || v4.IsLinkLocalUnicast() || v4.IsLinkLocalMulticast() ||
		v4.IsMulticast() || v4.IsUnspecified() {
		return false
	}
	return true
}
