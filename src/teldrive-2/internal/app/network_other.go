//go:build !windows

package app

import "net"

// platformInterfaceIPv4s lists non-loopback interface addresses in platform
// order on systems without the Windows adapter metadata API.
func platformInterfaceIPv4s() []net.IP {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var addrs []net.IP
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		assigned, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range assigned {
			if network, ok := addr.(*net.IPNet); ok && usableLANIPv4(network.IP) {
				addrs = append(addrs, network.IP)
			}
		}
	}
	return addrs
}
