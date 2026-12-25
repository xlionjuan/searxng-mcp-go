# ADR-004: MCP Stdin Mode Is Detected From Input

**Status:** Accepted | **Date:** 2026-04-19

**Context:** Mixing CLI flags and MCP stdio mode invites silent misconfiguration (ignored flags) and hangs when non-MCP data is piped on stdin.

**Decision:** Any CLI argument (including `--help`, `--version`, `--json`) selects CLI mode. Launching with **no arguments** selects MCP stdio mode, configured exclusively via environment variables (`SEARXNG_URL`, `SEARXNG_TIMEOUT`, `SEARXNG_MAX_RETRIES`, `SEARXNG_ALLOW_GET_FALLBACK`, `DEBUG`). Before starting the MCP SDK, stdin preflight enforces a fixed **1 MiB** wire-byte cap (excluding an optional trailing newline) on the first JSON line and checks that it matches a legacy `initialize` request, `server/discover`, or a stateless request with `params._meta["io.modelcontextprotocol/protocolVersion"]`. Full protocol metadata validation stays with the MCP SDK; invalid or oversized input prints `ERROR: stdin does not contain a valid MCP first message` to stderr and exits with code 2.

**Consequences:** Unambiguous configuration contract and fast failure on non-MCP input, at the cost of disallowing CLI flags in MCP mode.
