# Glossary

Domain vocabulary for `searxng-mcp-go`. Use these terms consistently across issues, PRs, code, and docs.

## Non-Obvious Terms

- **SearXNGSearcher**: HTTP search client configured for a SearXNG instance. `Close()` releases owned idle connections and cancels in-flight searches ([ADR-012](docs/adr/012-close-cancels-inflight-searches.md)). _Avoid_: `Searcher`.
- **SearchArgs**: Validated input parameters for a search operation. _Avoid_: `SearchParams`.
- **Answer**: Structured union for direct SearXNG answers (IP, hash, calculator, timezone, translation, weather); normalization derives a display `answer` fallback for typed answers omitting legacy text. _Avoid_: `Instant Answer`.
- **UnresponsiveEngines**: `[engine_name, error_message]` pairs for engines that failed during a query—serialized in JSON only in **Debug Mode** ([ADR-006](docs/adr/006-unresponsive-engines-debug-only.md)). _Avoid_: `DeadEngines`, `FailedEngines`.
- **CLI Mode / MCP Mode**: Mutually exclusive execution modes. Any CLI argument selects CLI Mode; zero arguments select env-only MCP stdio Mode ([ADR-004](docs/adr/004-mcp-stdin-env-only.md)).
- **Debug Mode**: Enabled by `--debug` or `DEBUG=1`; logs plain-text queries/HTTP details to stderr and exposes **UnresponsiveEngines** in JSON.
- **HTMLResponseError**: Distinct from `SearXNGError` (not wrapped in it); signals SearXNG returned HTML instead of JSON (`format=json` likely disabled).
- **Deduplicate**: Filters DuckDuckGo **Answer** entries overlapping **Infobox** content (first 200 runes + lowercase fallback) only when at least one non-empty infobox exists; empty-text answers are dropped first, and non-empty non-DuckDuckGo answers pass through. _Avoid_: `Dedup` in docs.
- **Browser Headers**: Chrome-like headers applied to search requests to satisfy SearXNG's limiter; update `defaultChromeVersion` only on blocking evidence ([SEARXNG_BOT_DETECTION.md](docs/SEARXNG_BOT_DETECTION.md)). _Avoid_: `BotHeaders`, `StealthHeaders`, `setBrowserHeaders`.
- **GET Fallback**: Opt-in POST→GET retry on HTTP `405`/`501` (`SEARXNG_ALLOW_GET_FALLBACK=1` or `--allow-get-fallback`, which overrides the env var in CLI Mode). Disabled by default ([ADR-009](docs/adr/009-disable-get-fallback-by-default.md)). _Avoid_: `POSTtoGETFallback`.
- **Private Host Detection**: Syntactic-only check suppressing the cleartext HTTP warning for `localhost`, `*.localhost`, and the RFC IP ranges in [ADR-003](docs/adr/003-http-warning-for-non-private-hosts.md). No DNS resolution; `.local`/`.lan`/etc. trigger the warning.
- **MCP Stdin Preflight**: Bounded structural gate on the first stdin line in MCP Mode (1 MiB JSON wire-byte cap excluding trailing newline); accepts legacy `initialize`, `server/discover`, or stateless `params._meta["io.modelcontextprotocol/protocolVersion"]`. Full validation stays with the MCP SDK. _Avoid_: `prepareMCPStdin`.
- **MaxContentRunes**: 4000-rune truncation applied only in CLI text formatting; JSON and MCP modes return un-truncated normalized content ([ADR-011](docs/adr/011-max-content-runes-cli-only.md)).

## Flagged Ambiguities

1. **"Answer"**: Refers both to the normalized instant-answer union entry and to SearXNG's top-level `answers` JSON array (distinct from SearXNG's legacy flat-string `{"answer": "..."}` format).
2. **"Searcher" vs `SearXNGSearcher`**: Only `SearXNGSearcher` is an exported domain type.
3. **`NumberOfResults` normalization**: SearXNG may return `0` even when results exist; normalization silently substitutes `len(results)`.
4. **`corrections` excluded**: SearXNG's spelling-correction array is intentionally dropped in all modes ([ADR-005](docs/adr/005-no-corrections.md)).
5. **`UnresponsiveEngines` exposure**: Always captured internally, never printed to CLI text output; included in debug JSON and logged to stderr in CLI text mode.
6. **Unknown engines/categories silently ignored by SearXNG**: SearXNG falls back to defaults (`wikipedia` / `general`) with `warnings: []`; this server cannot detect or warn about it.
