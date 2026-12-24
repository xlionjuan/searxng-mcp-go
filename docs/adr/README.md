# Architecture Decision Records

Index of active ADRs in `docs/adr/`.

| # | Title | Status |
|---|---|---|
| [001](001-no-pgo.md) | Do Not Use PGO (Profile-Guided Optimization) | Accepted |
| [003](003-http-warning-for-non-private-hosts.md) | HTTP Warning for Non-Private Hosts | Accepted |
| [004](004-mcp-stdin-env-only.md) | MCP Stdin Mode Is Detected From Input | Accepted |
| [005](005-no-corrections.md) | Do Not Expose `corrections` | Accepted |
| [006](006-unresponsive-engines-debug-only.md) | Expose `unresponsive_engines` Only in Debug Mode | Accepted |
| [007](007-no-dns-rebinding.md) | No DNS Rebinding Protection in SSRF Defense | Accepted (redirect policy superseded by ADR-008) |
| [008](008-same-hostname-redirect.md) | Same-Hostname-Only Redirect Policy | Accepted |
| [009](009-disable-get-fallback-by-default.md) | Disable GET Fallback by Default | Accepted |
| [010](010-cli-terminal-control-sanitization.md) | Neutralize Terminal Control Sequences in CLI Text Output | Accepted |
| [011](011-max-content-runes-cli-only.md) | Share `TruncateRunes` Helper; `MaxContentRunes` Is CLI-Only | Accepted |
| [012](012-close-cancels-inflight-searches.md) | `SearXNGSearcher.Close` Cancels In-Flight Searches | Accepted (amended 2026-07-20, 2026-12-24) |
| [013](013-paramdef-data-form.md) | ParamDef as Data Form with Per-Consumer Renderers | Accepted (revised 2026-06-12) |
| [014](014-retry-outcome-enum.md) | Retry Outcome Enum | Accepted |
| [015](015-chrome-version-policy.md) | Chrome Version Extraction and Update Policy | Accepted |

Numbering skips `002`: a placeholder (`002-missing.md`) recording that the number was skipped was removed in commit `8c5e3367`.
