//go:build windows

package app

import (
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	ifTypeEthernet = 6
	ifTypeWiFi     = 71
)

// platformInterfaceIPv4s asks the Windows IP Helper API for adapter metadata.
// net.Interfaces only exposes friendly names such as "以太网", which cannot tell
// a VirtualBox host-only adapter apart from the real Ethernet cable. The
// description and gateway list can.
func platformInterfaceIPv4s() []net.IP {
	const flags = windows.GAA_FLAG_INCLUDE_GATEWAYS
	var size uint32
	err := windows.GetAdaptersAddresses(windows.AF_INET, flags, 0, nil, &size)
	if err != nil && err != windows.ERROR_BUFFER_OVERFLOW {
		return nil
	}
	if size == 0 {
		return nil
	}
	buffer := make([]byte, size)
	first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buffer[0]))
	if err := windows.GetAdaptersAddresses(windows.AF_INET, flags, 0, first, &size); err != nil {
		return nil
	}

	var withGateway, withoutGateway []net.IP
	for adapter := first; adapter != nil; adapter = adapter.Next {
		if adapter.OperStatus != windows.IfOperStatusUp {
			continue
		}
		if adapter.IfType != ifTypeEthernet && adapter.IfType != ifTypeWiFi {
			continue
		}
		description := windows.UTF16PtrToString(adapter.Description)
		friendly := windows.UTF16PtrToString(adapter.FriendlyName)
		if looksLikeVirtualAdapter(description) || looksLikeVirtualAdapter(friendly) {
			continue
		}
		for unicast := adapter.FirstUnicastAddress; unicast != nil; unicast = unicast.Next {
			ip := unicast.Address.IP()
			if !usableLANIPv4(ip) {
				continue
			}
			copied := append(net.IP(nil), ip.To4()...)
			if adapter.FirstGatewayAddress != nil {
				withGateway = append(withGateway, copied)
			} else {
				withoutGateway = append(withoutGateway, copied)
			}
		}
	}
	// A real adapter with a default gateway is reachable from the LAN. Only if
	// there is none fall back to physical adapters without one.
	return append(withGateway, withoutGateway...)
}
