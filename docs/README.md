# Documentation Index

Index of documentation for `searxng-mcp-go`.

## User & Technical Documentation

- [INSTALL.md](INSTALL.md) — Installation, environment variables, CLI flags, HTTP proxy setup, and MCP client configuration
- [MCP_TOOLS.md](MCP_TOOLS.md) — `search` tool schema, parameters, response shape, error formats, and retry behavior
- [OUTPUT_FORMAT.md](OUTPUT_FORMAT.md) — CLI text mode and JSON mode (`--json`) output formats
- [MCP_TESTING.md](MCP_TESTING.md) — Testing layers (`InMemoryTransport`, `CommandTransport`, subprocess tests, MCP Inspector)
- [PROMPT_INJECTION_SAFETY.md](PROMPT_INJECTION_SAFETY.md) — External content warnings and prompt-injection safety background
- [SEARXNG_ANSWER_DEDUP.md](SEARXNG_ANSWER_DEDUP.md) — Deduplication of overlapping `answers` and `infoboxes` entries
- [SEARXNG_BOT_DETECTION.md](SEARXNG_BOT_DETECTION.md) — How SearXNG's limiter detects non-browser HTTP clients and how requests are sent
- [SEARXNG_RESPONSE_FIELDS.md](SEARXNG_RESPONSE_FIELDS.md) — Analysis of optional `corrections` and `answers` fields in SearXNG JSON responses
- [SEARXNG_TEST_QUERIES.md](SEARXNG_TEST_QUERIES.md) — Reference queries for inspecting raw SearXNG JSON responses

## Architecture Decision Records

- [adr/README.md](adr/README.md) — Index of all accepted Architecture Decision Records (ADRs)

## Historical Research & Snapshots

These documents are preserved for historical context and reference only; they may not reflect the current codebase.

- [research/AI_UX_TEST_GUIDE.md](research/AI_UX_TEST_GUIDE.md) — Exploratory AI-driven UX testing workflow
- [research/LANGUAGE_PARAMETER_RESEARCH.md](research/LANGUAGE_PARAMETER_RESEARCH.md) — Point-in-time comparison queries for `lang` vs `language`
- [research/REPORT_PERF_2026-04-19.md](research/REPORT_PERF_2026-04-19.md) — Pre-refactoring performance profiling review (2026-04-19)
- [research/research-external-content-json-boundary-marking.md](research/research-external-content-json-boundary-marking.md) — Snapshot survey of external-content boundary-marking approaches (2026-05-10)

## AI Agent Guides

- [../AGENTS.md](../AGENTS.md) — Top-level repository guide and rules for AI agents
- [agents/](agents/) — Task-specific guides (verification, PRs, CI, E2E tests, test server, releases, issue triage)
