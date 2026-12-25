# ADR-010: Neutralize Terminal Control Sequences in CLI Text Output

**Status:** Accepted | **Date:** 2026-06-04

**Context:** CLI text output writes untrusted SearXNG fields after HTML-entity unescaping (`&#x1b;` → literal ESC), allowing malicious upstreams to inject ANSI/OSC 52 escape sequences into terminal transcripts (CAND-33fe0b85-RUNTIME-001).

**Decision:** In `format.go`, pass every user-controlled text field in `formatResults` through `sanitizeTerminalControl` (with a zero-allocation `firstUnsafeControlIndex` fast path). Visibly encode C0 controls (except `\t`, `\n`), DEL (`0x7F`), C1 controls (`U+0080`–`U+009F`), and invalid UTF-8 bytes as `\xNN` while preserving printable Unicode (CJK, emoji, accented Latin). Leave the data model, JSON mode, and MCP mode untouched.

**Rationale:** Scopes mitigation to the terminal rendering surface and preserves forensic visibility (`\x1b[31mred` instead of silent stripping). Revisit only if ANSI output is ever required (with a TTY-only allowlist and opt-out flag).
