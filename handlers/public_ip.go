package handlers

import (
	"net"
	"net/netip"
)

// File imports use this baseline. Restore links and the DNS guide also
// exclude special-purpose ranges in isPublicAddress.
func isBlockedRemoteImportIP(ip net.IP) bool {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	addr = addr.Unmap()
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() ||
		addr.IsMulticast() || addr.IsUnspecified() {
		return true
	}
	blocked := []string{
		"100.64.0.0/10",
		"169.254.0.0/16",
		"0.0.0.0/8",
		"::/128",
		"fc00::/7",
		"fe80::/10",
	}
	for _, cidr := range blocked {
		prefix := netip.MustParsePrefix(cidr)
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// Use only globally routed addresses and exclude IPv6 transition prefixes
// that can encode other destinations.
func isPublicAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.Zone() != "" || isBlockedRemoteImportIP(net.IP(ip.AsSlice())) {
		return false
	}
	if ip.Is6() {
		return netip.MustParsePrefix("2000::/3").Contains(ip) &&
			!netip.MustParsePrefix("2001::/23").Contains(ip) &&
			!netip.MustParsePrefix("2001:db8::/32").Contains(ip) &&
			!netip.MustParsePrefix("2002::/16").Contains(ip) &&
			!netip.MustParsePrefix("3fff::/20").Contains(ip)
	}
	for _, prefix := range []string{"192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4"} {
		if netip.MustParsePrefix(prefix).Contains(ip) {
			return false
		}
	}
	return true
}
