# ADR-009: Disable GET Fallback by Default

**Status:** Accepted | **Date:** 2026-06-04

**Context:** Previously, HTTP `405`/`501` responses to POST `/search` silently fell back to GET, copying the `q` parameter (potentially sensitive AI prompts) into URLs logged by SearXNG, reverse proxies, CDNs, and Go error strings.

**Decision:** Disable POST→GET fallback by default. On `405`/`501`, return an actionable `SearXNGError` directing operators to fix proxy POST handling or explicitly opt in via `SEARXNG_ALLOW_GET_FALLBACK=1` (or CLI `--allow-get-fallback`). When enabled, warn on startup and on every fallback attempt, and redact URL query parameters in returned/logged errors.

**Rejected alternatives:** Keeping fallback on with error redaction only (still leaks queries to upstream URLs/logs); removing fallback entirely (drops temporary escape hatch for broken proxies); build-tag-only opt-in (impractical for binary distributions); negative flag `SEARXNG_DISABLE_GET_FALLBACK` (security-sensitive path must be opt-in).
