# Documentation Index

Index of documentation for `searxng-mcp-go`.

## User & Technical Documentation

- [INSTALL.md](INSTALL.md) — Installation, environment variables, CLI flags, HTTP proxy setup, and MCP client configuration
- [MCP_TOOLS.md](MCP_TOOLS.md) — `search` tool schema, parameters, response shape, error formats, and retry behavior
- [OUTPUT_FORMAT.md](OUTPUT_FORMAT.md) — CLI text mode and JSON mode (`--json`) output formats
- [MCP_TESTING.md](MCP_TESTING.md) — Testing layers (`InMemoryTransport`, `CommandTransport`, subprocess tests, MCP Inspector)
- [SEARXNG_ANSWER_DEDUP.md](SEARXNG_ANSWER_DEDUP.md) — Deduplication of overlapping `answers` and `infoboxes` entries
- [SEARXNG_BOT_DETECTION.md](SEARXNG_BOT_DETECTION.md) — How SearXNG's limiter detects non-browser HTTP clients and how requests are sent

## Architecture Decision Records

- [adr/README.md](adr/README.md) — Index of all accepted Architecture Decision Records (ADRs)

## AI Agent Guides

- [../AGENTS.md](../AGENTS.md) — Top-level repository guide and hard rules for AI agents
- [agents/testing-and-server.md](agents/testing-and-server.md) — Verification gates, fuzzing policy, E2E boundaries, and local test server
- [agents/git-pr-ci.md](agents/git-pr-ci.md) — Git identity, tainted commits, PRs, triage labels, CI rules, and code review
- [agents/opencode.md](agents/opencode.md) — GitHub Actions OpenCode deltas and `/oc` dispatch comment rules
- [agents/release.md](agents/release.md) — Release workflow, required secrets, version rules, and static build tags
