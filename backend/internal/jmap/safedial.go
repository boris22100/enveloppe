package jmap

import (
	"fmt"
	"net"
	"syscall"
)

// safeControl retourne une fonction Control pour net.Dialer. Elle est appelée
// APRÈS résolution DNS, juste avant connexion : elle refuse donc aussi les
// rebinding DNS qui pointent un nom public vers une IP interne (E1).
func safeControl() func(network, address string, c syscall.RawConn) error {
	return func(_ string, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return fmt.Errorf("adresse sortante invalide %q", address)
		}
		ip := net.ParseIP(host)
		if ip == nil {
			return fmt.Errorf("adresse sortante non résolue en IP %q", host)
		}
		if isForbiddenIP(ip) {
			return fmt.Errorf("connexion refusée vers une adresse interdite")
		}
		return nil
	}
}

// isForbiddenIP refuse loopback, unspecified, link-local, privé (RFC 1918),
// CGNAT (100.64.0.0/10), multicast, broadcast et ULA IPv6 (fc00::/7).
func isForbiddenIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsPrivate() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		// CGNAT / carrier-grade NAT : 100.64.0.0/10
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
		if ip4.Equal(net.IPv4bcast) {
			return true
		}
		return false
	}
	// IPv6 : Unique Local Address fc00::/7
	if len(ip) == net.IPv6len {
		return ip[0]&0xfe == 0xfc
	}
	return false
}
