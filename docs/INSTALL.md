# Installation and Configuration Guide

Authoritative reference for installation, environment variables, CLI flags, proxy setup, and validation behavior. See [README.md](../README.md) for the quick start.

## Installation

- **Homebrew (Linux x86_64/arm64, recommended):** `brew install --cask xlionjuan/tap/searxng-mcp-go`
- **Manual (Releases):** Download `searxng-mcp-go_v<VERSION>_linux_<amd64|arm64>.tar.zst` from [Releases](https://github.com/xlionjuan/searxng-mcp-go/releases), then extract:

```bash
tar --zstd -xvf searxng-mcp-go_v<VERSION>_linux_amd64.tar.zst
mkdir -p ~/.local/bin && mv searxng-mcp-go ~/.local/bin/
searxng-mcp-go --version
```

- **Other platforms (e.g., macOS):** build from source with `go build`.

MCP clients often omit your shell `PATH`; locate the absolute path with `which searxng-mcp-go` for `mcpServers.<name>.command`.

## Configuration

### SearXNG Instance & HTTP Warning

Set `SEARXNG_URL` (env) or `--searxng-url` (CLI). There is no default.

Using `http://` for a non-private host emits a non-suppressible warning on every invocation. A host is classified as private only via syntactic matching against RFC 6761 (`localhost`, `*.localhost`) and the literal IPv4/IPv6 ranges enumerated in [ADR-003](adr/003-http-warning-for-non-private-hosts.md) (no DNS resolution; `.local`/`.lan`/`.internal`/etc. trigger the warning). Warning suppression does not provide confidentiality for cleartext HTTP.

### Timeout & Max Retries

- **`SEARXNG_TIMEOUT` / `--timeout`** (default `8s`): per-request HTTP timeout (not overall search deadline). Must be a positive Go duration; zero is rejected. Ignored when a custom `HTTPClient` is passed programmatically.
- **`SEARXNG_MAX_RETRIES` / `--max-retries`** (default `5`): retries after the initial attempt, integer `0`–`20` (`0` disables retries).

### POST to GET Fallback

Requests use POST by default. On HTTP `405` or `501`, the server returns an actionable error unless you opt in via `SEARXNG_ALLOW_GET_FALLBACK=1` or `--allow-get-fallback`. GET puts search parameters in the URL (exposing them to SearXNG, proxies, CDNs, and access logs) and logs warnings on startup and on each fallback use. Use `--allow-get-fallback=false` to explicitly override `SEARXNG_ALLOW_GET_FALLBACK=1` in CLI mode.

Observable HTTP error messages preserve URL path diagnostics while redacting URL query parameters to `[REDACTED]` (including rejected redirects and failed GET fallback requests).

### HTTP Proxy

Honors `HTTP_PROXY`, `HTTPS_PROXY`, and `NO_PROXY` (and lowercase equivalents). Values are cached after first evaluation; runtime changes have no effect. In MCP client configs, place them in the `env` block.

### Debug Mode & Color

- **`DEBUG=1` / `--debug`**: opt-in only. Logs full queries and HTTP request/response details in plain text to stderr and exposes `unresponsive_engines` in JSON output ([ADR-006](adr/006-unresponsive-engines-debug-only.md)). Avoid in production or with sensitive queries.
- **`NO_COLOR` (non-empty) or `TERM=dumb`**: disables ANSI color escapes in error output.

## Priority & Invalid Value Handling

Priority is **CLI flag > environment variable > hardcoded default** for `--timeout` (`SEARXNG_TIMEOUT`, Go duration), `--max-retries` (`SEARXNG_MAX_RETRIES`, `0`–`20`), and `--allow-get-fallback` (`SEARXNG_ALLOW_GET_FALLBACK`, `0`/`1`).

- **Explicit CLI flag passed**: the server applies and validates the flag directly and **silently ignores the corresponding env var**—even if that env var is unparseable or out of range (no warning or error emitted for the overridden variable).
- **Unparseable env var (no overriding flag)** (e.g., `SEARXNG_TIMEOUT=abc`, `SEARXNG_MAX_RETRIES=abc`, `SEARXNG_ALLOW_GET_FALLBACK=true`): prints a warning to stderr and falls back to the built-in default; the process keeps running. Most MCP clients do not surface stderr.
- **Out-of-range env var (no overriding flag)** (e.g., `SEARXNG_TIMEOUT=0`, `SEARXNG_MAX_RETRIES=-1`): fails startup with an error to prevent silent misconfiguration.
- **Invalid CLI flag**:
  - *Parse error* (e.g., `--timeout=abc`): prints error + CLI help to stderr, exits non-zero before searching.
  - *Semantic error* (e.g., `--max-retries=-1`): prints error (no help) to stderr, exits non-zero before searching.

## MCP Stdio Mode & Stdin Preflight

Running with no CLI arguments enters MCP stdio mode (env-only configuration; see [ADR-004](adr/004-mcp-stdin-env-only.md)). Any argument (including `--help`, `--version`, or `--json`) selects CLI mode.

Before starting the server, stdin preflight applies a bounded structural check on the first line (fixed **1 MiB** JSON wire-byte cap, excluding an optional trailing newline):

- Accepts a legacy JSON-RPC 2.0 `initialize` request, a `server/discover` request, or a stateless request carrying `params._meta["io.modelcontextprotocol/protocolVersion"]`.
- Complete protocol metadata validation stays with the MCP SDK.
- Empty, non-MCP, malformed, or oversized first messages print `ERROR: stdin does not contain a valid MCP first message` to stderr and exit with code **2**.

## CLI Flags Example

```bash
searxng-mcp-go "query" --searxng-url=https://your-searxng.example.com --timeout=8s --max-retries=5
searxng-mcp-go "query" --allow-get-fallback
searxng-mcp-go "query" --debug
```

## Related

- [README.md](../README.md) — Quick start and troubleshooting
- [MCP_TOOLS.md](MCP_TOOLS.md) — `search` tool schema, errors, and retry behavior
- [OUTPUT_FORMAT.md](OUTPUT_FORMAT.md) — Output formats and limits
