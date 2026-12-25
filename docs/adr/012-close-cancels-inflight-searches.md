# ADR-012: `SearXNGSearcher.Close` Cancels In-Flight Searches

**Status:** Accepted (revised 2026-07-20, amended 2026-12-24) | **Date:** 2026-06-07

**Context:** `SearXNGSearcher.Close()` previously only closed idle HTTP connections, leaving in-flight searches and retry backoffs running until caller timeout.

**Decision:**

- **Lifecycle context (`searcherCtx` / `searcherCancel`)**: initialized in `NewSearXNGSearcher` and canceled once via `sync.Once` in `Close()`. `Search()` derives a per-call context via `searchContext` and registers `context.AfterFunc` so closure cancels in-flight HTTP calls and retry waits with zero happy-path goroutine overhead.
- **Intentional `//nolint:containedctx`**: `searcherCtx` holds object lifecycle state (like `exec.Command`/`sql.DB`), not request-scoped data. Construct searchers via `NewSearXNGSearcher`; direct struct literals in internal tests are allowed only when lifecycle methods are not exercised (or when testing the nil guard).
- **Ownership**: `Close()` closes idle transport connections only when `ownsTransport == true` (never caller-supplied `Config.HTTPClient` transports).
- **Immediate MCP shutdown**: in `mcp.go`, `runMCPServerWithContext` registers `context.AfterFunc(ctx, ...)` to call `closeSearcher(searchProvider)` immediately on `SIGINT`/`SIGTERM` instead of waiting for `server.Run` to return, using a `closeDone` channel when `stopClose()` returns `false`. This aborts in-flight searches cleanly even while stdin remains open.

**Supersedes:** An initial `done chan struct{}` proposal, dropped in favor of standard context idioms and zero-overhead `context.AfterFunc`.
