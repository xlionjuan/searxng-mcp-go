# searxng-mcp-go

A Model Context Protocol (MCP) server and CLI tool that proxies web search requests to a [SearXNG](https://github.com/searxng/searxng) meta-search engine instance.

- **CLI mode**: pass any argument (including `--help`, `--version`, or `--json`) for a one-shot search and exit.
- **MCP stdio mode**: run with no arguments for integration with MCP clients (Claude Desktop, Cursor, etc.). Exposes a single `search` tool; see [docs/MCP_TOOLS.md](docs/MCP_TOOLS.md).

## Requirements

- A **SearXNG instance** with API access and JSON output enabled (`search.formats` includes `json`). There is no default instance.
- **Distribution**: prebuilt binaries and Homebrew cask target Linux (`x86_64` / `arm64`) only. macOS and other platforms can build from source with `go build`.

## Installation

```bash
# Homebrew (Linux, recommended)
brew install --cask xlionjuan/tap/searxng-mcp-go
```

Or download `searxng-mcp-go_*.tar.zst` from [Releases](https://github.com/xlionjuan/searxng-mcp-go/releases) and extract it into your `PATH`. See [docs/INSTALL.md](docs/INSTALL.md) for manual steps, proxy configuration, HTTP warnings, and validation rules.

## Quick Start

```bash
# 1. Verify installation and connectivity
searxng-mcp-go --version
SEARXNG_URL=http://localhost:8888 searxng-mcp-go "hello world"

# 2. Get the absolute binary path (MCP clients often lack your shell PATH)
which searxng-mcp-go
```

Add to your MCP client's `mcpServers` config using the absolute path:

```json
{
  "mcpServers": {
    "searxng": {
      "command": "/home/linuxbrew/.linuxbrew/bin/searxng-mcp-go",
      "env": {
        "SEARXNG_URL": "http://localhost:8888"
      }
    }
  }
}
```

## CLI Examples

```bash
searxng-mcp-go "golang programming"
searxng-mcp-go "machine learning" --json
searxng-mcp-go "AI news" --time_range day --language en
```

Run `searxng-mcp-go --help` for all flags, or see [docs/OUTPUT_FORMAT.md](docs/OUTPUT_FORMAT.md) for output formats and limits.

## Environment Variables

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `SEARXNG_URL` | **Yes** | — | SearXNG instance URL |
| `SEARXNG_TIMEOUT` | No | `8s` | Per-request HTTP timeout (positive Go duration) |
| `SEARXNG_MAX_RETRIES` | No | `5` | Max retries after initial search attempt (`0`–`20`) |
| `SEARXNG_ALLOW_GET_FALLBACK` | No | `0` | Set to `1` to opt in to POST→GET fallback on HTTP 405/501 (exposes queries in URLs/logs) |
| `DEBUG` | No | — | Set to `1` to log queries and HTTP details in plain text to stderr; avoid with sensitive queries |

**Priority:** CLI flag > environment variable > hardcoded default. For invalid-value handling, CLI override precedence, HTTP proxy setup, and MCP stdin preflight details, see [docs/INSTALL.md](docs/INSTALL.md).

## Troubleshooting

| Symptom | Likely cause |
|---------|-------------|
| MCP client cannot start the server | Binary not in client `PATH`; use the absolute path from `which searxng-mcp-go` |
| `SEARXNG_URL` missing | No default instance; set `SEARXNG_URL` or pass `--searxng-url` |
| Connection refused / timeout | Instance unreachable; check URL/network or adjust `SEARXNG_TIMEOUT` |
| HTTP `405` or `501` from search | Proxy/instance rejects POST `/search`. Fix POST handling, or opt in via `SEARXNG_ALLOW_GET_FALLBACK=1` if URL query logging is acceptable |
| HTML returned instead of JSON | Enable `json` under `search.formats` in SearXNG `settings.yml` |
| Empty or invalid query/parameter | See parameter rules in [docs/MCP_TOOLS.md](docs/MCP_TOOLS.md) |

## Documentation

- [docs/README.md](docs/README.md) — Documentation index
- [docs/INSTALL.md](docs/INSTALL.md) — Installation, configuration, proxy, and validation rules
- [docs/MCP_TOOLS.md](docs/MCP_TOOLS.md) — `search` tool schema, errors, and retry behavior
- [docs/OUTPUT_FORMAT.md](docs/OUTPUT_FORMAT.md) — CLI text and JSON output formats and limits
- [docs/adr/README.md](docs/adr/README.md) — Architecture Decision Records (ADRs)
- [SECURITY.md](SECURITY.md) — Vulnerability reporting and security design references
- [AGENTS.md](AGENTS.md) — Repository guide for AI agents
