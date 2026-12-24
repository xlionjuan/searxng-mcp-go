package searxng

import (
	"net"
	"net/netip"
	"slices"
	"strings"
)

// privatePrefixes enumerates all RFC-grounded IPv4 and IPv6 ranges exempt from
// the HTTP plaintext warning. Each entry corresponds 1-to-1 with ADR-003.
var privatePrefixes = []netip.Prefix{
	// IPv4 ranges (ADR-003)
	netip.MustParsePrefix("0.0.0.0/8"),          // RFC 1122 §3.2.1.3, RFC 6890 §2.1 (current network)
	netip.MustParsePrefix("10.0.0.0/8"),         // RFC 1918 §3 (private)
	netip.MustParsePrefix("100.64.0.0/10"),      // RFC 6598 (CGNAT / shared address space)
	netip.MustParsePrefix("127.0.0.0/8"),        // RFC 1122 §3.2.1.3, RFC 6890 §2.2 (loopback)
	netip.MustParsePrefix("169.254.0.0/16"),     // RFC 3927, RFC 6890 §2.4 (link-local)
	netip.MustParsePrefix("172.16.0.0/12"),      // RFC 1918 §3 (private)
	netip.MustParsePrefix("192.0.0.0/24"),       // RFC 6890 §2.5 (IETF protocol assignments)
	netip.MustParsePrefix("192.0.2.0/24"),       // RFC 5737 (TEST-NET-1)
	netip.MustParsePrefix("192.88.99.0/24"),     // RFC 7526 (6to4 anycast, deprecated)
	netip.MustParsePrefix("192.168.0.0/16"),     // RFC 1918 §3 (private)
	netip.MustParsePrefix("198.18.0.0/15"),      // RFC 2544, RFC 6890 §2.6 (benchmarking)
	netip.MustParsePrefix("198.51.100.0/24"),    // RFC 5737 (TEST-NET-2)
	netip.MustParsePrefix("203.0.113.0/24"),     // RFC 5737 (TEST-NET-3)
	netip.MustParsePrefix("224.0.0.0/4"),        // RFC 5771, RFC 6890 §2.7 (multicast)
	netip.MustParsePrefix("255.255.255.255/32"), // RFC 8190, RFC 6890 §2.8 (limited broadcast)

	// IPv6 ranges (ADR-003)
	netip.MustParsePrefix("::/128"),    // RFC 4291 §2.5.2 (unspecified)
	netip.MustParsePrefix("::1/128"),   // RFC 4291 §2.5.3 (loopback)
	netip.MustParsePrefix("fc00::/7"),  // RFC 4193 (unique local)
	netip.MustParsePrefix("fe80::/10"), // RFC 4291 §2.5.6 (link-local)
	netip.MustParsePrefix("ff00::/8"),  // RFC 4291 §2.7 (multicast)
}

// isPrivateHost reports whether the given host is RFC-grounded as a
// private/internal destination and therefore exempt from the HTTP warning.
//
// The contract is fully auditable against published RFCs and performs no DNS
// resolution:
//   - Hostname match: the exact name "localhost" or any name ending in
//     ".localhost" (RFC 6761 §6.3, Special-Use Domain Names).
//   - Literal IP match: the IPv4 and IPv6 ranges enumerated by
//     privatePrefixes, each backed by a published RFC.
//
// Any other hostname — including ".lan", ".local", ".internal", ".home",
// ".corp", ".intranet", and ".home.arpa" — is NOT considered private and
// will trigger the HTTP warning. See docs/adr/003-http-warning-for-non-private-hosts.md.
func isPrivateHost(host string) bool {
	splitHost, _, err := net.SplitHostPort(host)
	if err == nil {
		host = splitHost
	}

	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}

	// Strip any IPv6 zone ID (e.g. "fe80::1%eth0" -> "fe80::1" or
	// "2001:db8::1%eth0.localhost" -> "2001:db8::1") and classify literal IPs
	// before applying the hostname-only localhost rule. Any host containing '%'
	// that is not a valid IPv6 literal is rejected so a zone ID suffix cannot
	// spoof ".localhost".
	if baseHost, _, hasZone := strings.Cut(host, "%"); hasZone {
		addr, parseErr := netip.ParseAddr(baseHost)
		if parseErr != nil || !addr.Is6() {
			return false
		}

		return isPrivateIP(addr)
	}

	addr, parseErr := netip.ParseAddr(host)
	if parseErr == nil {
		return isPrivateIP(addr)
	}

	lowerHost := strings.ToLower(host)

	return lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".localhost")
}

func isPrivateIP(addr netip.Addr) bool {
	// Strip IPv6 zone ID and unmap IPv4-mapped IPv6 addresses
	// (e.g. "::ffff:127.0.0.1" -> "127.0.0.1") before matching against the
	// canonical prefix table.
	addr = addr.WithZone("").Unmap()

	return slices.ContainsFunc(privatePrefixes, func(prefix netip.Prefix) bool {
		return prefix.Contains(addr)
	})
}
