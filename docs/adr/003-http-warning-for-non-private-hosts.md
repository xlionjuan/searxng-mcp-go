# ADR-003: HTTP Warning for Non-Private Hosts

**Status:** Accepted

**Context:** Cleartext `http://` exposes search queries to interception. An earlier hand-maintained TLD suffix list (`.lan`, `.internal`, `.local`, `.home`, `.corp`, `.intranet`) drifted, lacked RFC grounding, and could not be audited (e.g., `.local` is mDNS link-local under RFC 6762, not a private-network guarantee, and `.home` is deprecated under RFC 8375).

**Decision:** Emit a non-suppressible warning on every invocation when `http://` targets a non-private host (no opt-out). `isPrivateHost()` is purely syntactic (no DNS resolution, no suffix allowlist) and returns `true` iff the host matches:

- **Hostname (RFC 6761 §6.3):** `localhost` (case-insensitive) or `*.localhost`.
- **IPv4:** `0.0.0.0/8` (RFC 1122/6890), `10.0.0.0/8` (RFC 1918), `100.64.0.0/10` (RFC 6598), `127.0.0.0/8` (RFC 1122/6890), `169.254.0.0/16` (RFC 3927), `172.16.0.0/12` (RFC 1918), `192.0.0.0/24` (RFC 6890), `192.0.2.0/24` (RFC 5737), `192.88.99.0/24` (RFC 7526), `192.168.0.0/16` (RFC 1918), `198.18.0.0/15` (RFC 2544), `198.51.100.0/24` (RFC 5737), `203.0.113.0/24` (RFC 5737), `224.0.0.0/4` (RFC 5771), `255.255.255.255/32` (RFC 8190).
- **IPv6:** `::`, `::1`, `fc00::/7` (RFC 4193), `fe80::/10`, `ff00::/8` (RFC 4291).

**Deliberately excluded:** `*.lan`, `*.internal`, `*.local`, `*.home`, `*.corp`, `*.intranet`, and `*.home.arpa`. Users on private LAN hostnames must bind to a literal RFC 1918/4193 address, use `localhost`, or terminate TLS.

**Rejected alternatives:** Blocking HTTP entirely (breaks internal testing); adding an env-var opt-out (defeats visibility); keeping a speculative TLD list or adding `.home.arpa` (unmaintainable/bypassable); resolving DNS to inspect IPs (introduces TOCTOU and resolver variance; see [ADR-007](007-no-dns-rebinding.md)).
