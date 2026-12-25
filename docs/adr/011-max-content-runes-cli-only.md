# ADR-011: Share `TruncateRunes` Helper; `MaxContentRunes` Is CLI-Only

**Status:** Accepted | **Date:** 2026-06-05

**Context:** Two separate rune-truncation helpers existed in the formatter and deduplication code, inviting drift. Meanwhile, `MaxContentRunes` (4000) was documented as a post-normalization cap even though it was applied only during CLI text formatting.

**Decision:** Consolidate rune-safe truncation into `internal/searxng/answer/truncate.go` (re-exported via forwarding adapter `searxng.TruncateRunes`) for both `formatResults` and answer deduplication. Keep `MaxContentRunes` strictly a **CLI text formatting limit**—JSON and MCP modes return un-truncated normalized content.

**Consequences:** Single source of truth for rune slicing without changing CLI/JSON/MCP output. If JSON/MCP output ever needs content truncation, introduce a separate constant rather than widening `MaxContentRunes`.
