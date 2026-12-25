# MCP Testing Guide

Pick the lowest test layer that meaningfully verifies the behavior. See [agents/testing-and-server.md](agents/testing-and-server.md) for verification gates, E2E exception boundaries, and local SearXNG server setup.

## Test Layers

| Layer | Method | Files | What it catches |
|-------|--------|-------|-----------------|
| Unit | Direct handler call | `mcp_tool_test.go`, `internal/searxng/*_test.go` | Search logic, validation, JSON shape |
| MCP integration | `mcp.NewInMemoryTransports()` (in-process `net.Pipe`) | `mcp_tool_test.go` | Protocol wiring, tool registration, schema, session lifecycle |
| Subprocess (default `go test ./...`) | `exec.CommandContext` (no live SearXNG) | `e2e_exitcode_test.go`, `e2e_cli_test.go`, `e2e_mockserver_test.go` | Exit codes, stdin preflight, `SIGINT` cancellation (`os.Pipe` + `IOTransport`), flag parsing, deterministic `publishedDate` propagation (mock `httptest.Server`) |
| MCP E2E (`-tags=e2e`) | `mcp.CommandTransport` (subprocess) | `e2e_mcp_test.go`, `e2e_functional_test.go`, `e2e_error_test.go`, `e2e_lifecycle_test.go` | Real stdio framing, env startup, lifecycle, live SearXNG behavior |
| MCP E2E stress (`-tags='e2e stress'`) | `mcp.CommandTransport` (subprocess) | `e2e_stress_test.go` | Concurrent searches, lifecycle races, goroutine-leak guard |
| Manual / smoke | MCP Inspector, CI shell smoke | `.github/workflows/e2e.yml` | Interactive inspection, deterministic exit-code checks |

One-shot `echo '{...}' | ./searxng-mcp-go` is unreliable for stateful MCP sessions (which require persistent bidirectional stdio and `go-sdk` v1.7+ `server/discover` / `initialize` negotiation). Use `CommandTransport` for protocol sessions, or a synchronized subprocess harness for first-message/stateless checks.

## Shared E2E Environment & Helpers

- **`E2E_MCP_BINARY`**: optional path to a prebuilt binary consumed by `CommandTransport` E2E suites (CI sets `./searxng-mcp-go` once). When unset, `buildE2EMCPBinary` builds once into a cached temp dir. Ungated subprocess tests (`e2e_exitcode_test.go`, `e2e_cli_test.go`, `e2e_mockserver_test.go`) always build per-test in `t.TempDir()` regardless of `E2E_MCP_BINARY`.
- **`SEARXNG_MAX_RETRIES=2`**: injected by `e2eMCPEnv` (in `e2e_helper_test.go`) instead of the production default `5` to bound wall-clock time while still exercising retry paths. Do not lower to `0` or raise without reason.

```bash
go build -o ./searxng-mcp-go .
E2E_MCP_BINARY=$PWD/searxng-mcp-go SEARXNG_URL=http://127.0.0.1:8888 \
  go test -tags=e2e -run TestMCPStdioE2E -count=1 .
```

## MCP Inspector (Manual Testing)

```bash
SEARXNG_URL=http://127.0.0.1:8888 npx @modelcontextprotocol/inspector ./searxng-mcp-go
```

## Key Gotchas

1. **Server must `Connect` before Client** — `go-sdk` v1.7+ clients send `server/discover` first and may fall back to `initialize`, so the server must be listening for either.
2. **Always call `serverSession.Wait()` in cleanup** — ensures the server goroutine exits cleanly.
3. **Call `clientSession.Close()` before `serverSession.Wait()`** — the client initiates shutdown.
