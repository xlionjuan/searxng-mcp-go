# ADR-001: Do Not Use PGO (Profile-Guided Optimization)

**Status:** Accepted | **Date:** 2026-04-16

**Context:** A modernization review proposed adding `-pgo=auto` to builds. However, `searxng-mcp-go` is dominated by external SearXNG network latency rather than local CPU, and CLI/MCP invocations lack representative continuous production profiles (manual runs or synthetic benchmarks risk optimizing the wrong hot paths).

**Decision:** Do not enable PGO or commit `.pgo` files. Maintain higher-leverage options instead (closer SearXNG instance, concurrent upstream queries, or caching if ever needed). Reconsider only if the project becomes a long-running deployment with representative production profiles and clear benchmark gains.
