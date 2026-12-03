// Package probe is how the Monitor Engine reaches a target: the outbound
// target policy (ADR 0017), name resolution with serve-stale (ADR 0019), the
// TCP, ICMP (ADR 0016) and HTTP (ADR 0020) probers and the probe health loop
// (self-test and breaker canaries).
package probe

import "net/netip"

// Policy decides which resolved addresses a probe may contact. Monitoring
// targets private networks on purpose, so the policy only denies addresses
// that are never a legitimate device: link-local, cloud metadata and platform
// endpoints, multicast, broadcast and unspecified. Loopback is allowed only in
// development (GOOPS_ENV=development), so a production server cannot probe
// itself.
type Policy struct {
	// AllowLoopback admits 127.0.0.0/8 and ::1.
	AllowLoopback bool
}

// deniedPrefixes complements the netip class checks in Allowed with fixed
// addresses and ranges that the standard library does not classify.
// Link-local (which holds 169.254.169.254), multicast, loopback and the
// unspecified addresses are covered by those class checks.
var deniedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),          // "this network"; 0.0.0.0 reaches the local host on Linux
	netip.MustParsePrefix("255.255.255.255/32"), // limited broadcast
	netip.MustParsePrefix("100.100.100.200/32"), // Alibaba Cloud metadata
	netip.MustParsePrefix("168.63.129.16/32"),   // Azure platform endpoint (WireServer)
	netip.MustParsePrefix("fd00:ec2::254/128"),  // AWS metadata over IPv6
}

// nat64 is the well-known NAT64 prefix (RFC 6052); it embeds an IPv4 address
// in its last 32 bits.
var nat64 = netip.MustParsePrefix("64:ff9b::/96")

// Allowed reports whether a probe may connect to addr. IPv4-mapped and NAT64
// addresses are judged by the IPv4 address they embed, so ::ffff:169.254.169.254
// is denied like 169.254.169.254.
func (p Policy) Allowed(addr netip.Addr) bool {
	addr = embeddedIPv4(addr.WithZone(""))
	if !addr.IsValid() {
		return false
	}
	if addr.IsLoopback() {
		return p.AllowLoopback
	}
	if addr.IsUnspecified() || addr.IsLinkLocalUnicast() || addr.IsMulticast() ||
		addr.IsLinkLocalMulticast() || addr.IsInterfaceLocalMulticast() {
		return false
	}
	for _, prefix := range deniedPrefixes {
		if prefix.Contains(addr) {
			return false
		}
	}
	return true
}

func embeddedIPv4(addr netip.Addr) netip.Addr {
	addr = addr.Unmap()
	if addr.Is6() && nat64.Contains(addr) {
		b := addr.As16()
		return netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})
	}
	return addr
}
