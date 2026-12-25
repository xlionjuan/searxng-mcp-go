# Security Policy

## Supported Versions

Only the latest release and the `main` branch receive security fixes.

## Reporting a Vulnerability

Please report suspected security vulnerabilities privately through GitHub
Security Advisories (Private Vulnerability Reporting) for this repository:

- https://github.com/xlionjuan/searxng-mcp-go/security/advisories/new

If private vulnerability reporting is unavailable or you cannot use GitHub
Security Advisories, open a minimal issue asking maintainers for a private
contact channel **without** posting exploit details, proof-of-concept payloads,
or sensitive data in public issues or pull requests.

When reporting, include:

- Affected version or commit
- Impact and affected mode (CLI or MCP stdio)
- Minimal reproduction steps (avoid including live secrets or private search queries)

## External Content Warning

Search results come from untrusted external web sources and may contain prompt-injection attempts. Every normalized response sets the static `warning` JSON field (`ExternalContentWarning` in `internal/searxng/response.go`), and CLI text output prints a `=== Web Search Results ===` header with that notice. This project intentionally avoids boundary markers or LLM-specific token stripping because their effectiveness depends on downstream client system prompts.

## Security Design & References

- [ADR-003: HTTP Warning for Non-Private Hosts](docs/adr/003-http-warning-for-non-private-hosts.md) — Cleartext HTTP warning policy and RFC-grounded private-host criteria
- [ADR-007: No DNS Rebinding Protection in SSRF Defense](docs/adr/007-no-dns-rebinding.md) — SSRF threat-model boundary and explicit non-goals
- [ADR-008: Same-Hostname-Only Redirect Policy](docs/adr/008-same-hostname-redirect.md) — Redirect restriction preventing cross-host redirects and scheme downgrades
- [ADR-009: Disable GET Fallback by Default](docs/adr/009-disable-get-fallback-by-default.md) — Avoiding query exposure in URLs and upstream logs unless explicitly opted in
- [ADR-010: Neutralize Terminal Control Sequences in CLI Text Output](docs/adr/010-cli-terminal-control-sanitization.md) — Defending terminal users against escape-sequence injection in search results
