# SearXNG MCP Server (searxng-mcp-go)

A Model Context Protocol (MCP) server and CLI tool that proxies web search requests to a SearXNG meta-search engine instance and returns formatted results.

## Language

### Core Types

**SearXNGSearcher**: The HTTP search client configured with a base URL that communicates with a SearXNG instance to execute queries. Closing a **SearXNGSearcher** releases owned idle HTTP connections and cancels in-flight searches; see `docs/adr/012-close-cancels-inflight-searches.md`.
_Avoid_: Searcher (ambiguous — appears only in docstrings, not as a separate exported type)

**Config**: The connection parameters for a SearXNG instance — a base URL, per-request HTTP timeout duration, retry limits and backoff bounds, an optional custom HTTP client, and the opt-in **GET Fallback** flag.

**SearchArgs**: All input parameters for a search operation — query, language code, SafeSearch level, time range, categories, engines, page number, and result limit.
_Avoid_: SearchParams

**SearchResponse**: The complete, normalized response from SearXNG, containing the query string, external-content warning, **Answer**s, result count, **Infobox**es, **SearchResult**s, **Suggestion**s, and **UnresponsiveEngines** diagnostics.

**SearchResult**: A single web result returned by a search engine — title, URL, content summary, engine name, and optional publication date.

### Response Components

**Answer**: A direct instant answer from SearXNG (e.g., IP address, hash digest, calculator result, timezone, translation, weather), modeled as a structured union carrying answer text, engine, optional template, URL, translations, weather current/forecasts, and service metadata. For typed answers that omit the legacy answer text, response normalization derives a human-readable display fallback.
_Avoid_: Instant Answer (SearXNG internal term; not used in Go types)

**Infobox**: A structured knowledge panel from SearXNG containing a title, body content, **InfoboxAttribute** pairs, and **InfoboxURL** entries — typically derived from Wikipedia or Wikidata for entity queries (people, companies, locations).

**InfoboxAttribute**: A single key–value attribute pair within an **Infobox** (e.g., `Founded: April 01, 1976`).

**InfoboxURL**: A titled URL entry within an **Infobox** (e.g., `Wikipedia: https://en.wikipedia.org/wiki/Apple_Inc.`).

**Suggestion**: An alternative search query suggested by upstream search engines when the original query could be refined.

**UnresponsiveEngines**: A list of `[engine_name, error_message]` pairs for search engines that failed during a query — only exposed in JSON output when **Debug Mode** is active; see `docs/adr/006-unresponsive-engines-debug-only.md`.
_Avoid_: DeadEngines, FailedEngines

### Operation Modes

**CLI Mode**: An operation mode where the program accepts command-line arguments, executes a one-shot search, prints formatted text (or JSON with `--json`) to stdout, and exits.

**MCP Mode**: An operation mode where the program starts a stdio JSON-RPC server implementing the Model Context Protocol, handling `search` tool calls and returning JSON responses; accepts no CLI arguments, only environment variables (see `docs/adr/004-mcp-stdin-env-only.md`).

**Debug Mode**: An operational mode activated by `--debug` or `DEBUG=1` that logs HTTP request/response details and raw JSON body previews to stderr and gates exposure of **UnresponsiveEngines** in JSON output.

**CLIFlags**: The parsed command-line flags combining **SearchArgs** parameters with output-format (`--json`), help, version, debug, custom SearXNG URL, per-request timeout (`--timeout`), retry count (`--max-retries`), and opt-in **GET Fallback** (`--allow-get-fallback`) controls.

### Error Types

**ValidationError**: An error raised when user-supplied **SearchArgs** fail pre-request validation rules (e.g., empty query, excessive length, invalid time range, control characters).

**SearXNGError**: An error originating from the SearXNG service layer, carrying HTTP status code, response content type, a truncated body preview, and the underlying cause.

**HTMLResponseError**: An error type distinct from **SearXNGError**, returned when the SearXNG server responds with an HTML page instead of JSON — signaling that `format=json` is likely not enabled on the instance.

### Search Behavior

**Deduplicate**: The process of filtering out DuckDuckGo **Answer** entries whose text overlaps with **Infobox** content (specifically, DuckDuckGo returning the same Wikipedia summary in both), using prefix matching on the first 200 runes with a lowercase fallback. It runs only when at least one non-empty infobox text exists — otherwise original answers pass through unchanged. When it runs, empty-text answers are dropped before the engine gate; remaining answers are checked only when the engine is `duckduckgo`, and non-DuckDuckGo answers with non-empty text pass through.
_Avoid_: Dedup (internal function name; prefer the full term in docs)

**Browser Headers**: Chrome-like HTTP headers (`User-Agent`, `Accept`, `Sec-*` family, `Priority`) applied to every search request to avoid SearXNG's limiter and bot-detection rejections; see `docs/adr/015-chrome-version-policy.md`.
_Avoid_: BotHeaders, StealthHeaders, setBrowserHeaders (internal helper name)

**GET Fallback**: The opt-in compatibility mechanism that re-issues a failed POST search as a GET request when the SearXNG instance returns HTTP 405 (Method Not Allowed) or 501 (Not Implemented). Disabled by default and enabled only via explicit opt-in (`SEARXNG_ALLOW_GET_FALLBACK=1`, CLI `--allow-get-fallback` which overrides the env var in **CLI Mode**, or **Config** opt-in for library callers) because GET places search parameters in the URL; see `docs/adr/009-disable-get-fallback-by-default.md`.
_Avoid_: POSTtoGETFallback (internal test function name)

**Private Host Detection**: The RFC-grounded classification that suppresses the HTTP warning when the configured SearXNG URL points to a private/internal destination. A host is private iff the literal name is `localhost` or ends in `.localhost` (RFC 6761 §6.3), or the literal IP falls inside the private/loopback/link-local/ULA/CGNAT/multicast/broadcast ranges enumerated in `docs/adr/003-http-warning-for-non-private-hosts.md`. No DNS resolution is performed, so names like `printer.local` or `nas.lan` trigger the warning because no cited RFC reserves those suffixes for private networks.

**MCP Stdin Preflight**: The startup stdin inspection in **MCP Mode** that enforces a fixed 1 MiB wire-byte bound on the first JSON message (excluding an optional trailing newline delimiter) and runs a safe structural MCP gate accepting a legacy JSON-RPC 2.0 `initialize` request, `server/discover`, or a stateless request carrying `params._meta["io.modelcontextprotocol/protocolVersion"]`; complete protocol metadata validation stays with the MCP SDK. Prevents the server from hanging when piped non-MCP input.
_Avoid_: prepareMCPStdin (internal helper name)

### Constants

**MaxContentRunes**: The truncation limit of 4000 Unicode runes applied only by **CLI Mode** text formatting to the content field of **SearchResult**s and **Infobox**es. It is strictly a terminal rendering budget — JSON output and **MCP Mode** return the full un-truncated normalized **SearchResponse**; see `docs/adr/011-max-content-runes-cli-only.md`.

## Relationships

- **SearXNGSearcher** is configured by **Config** and executes a search with **SearchArgs**, returning a **SearchResponse**.
- **SearchResponse** contains the query string, external-content warning, and zero or more **SearchResult**s, **Answer**s, **Infobox**es, **Suggestion**s, and **UnresponsiveEngines** entries.
- **Answer**s are **Deduplicate**d against **Infobox** content to remove overlapping DuckDuckGo Wikipedia summaries; non-DuckDuckGo answers are not filtered.
- **Browser Headers** are applied by **SearXNGSearcher** to every HTTP request made during search execution.
- **SearXNGSearcher** uses **GET Fallback** only when the SearXNG instance rejects POST with 405 or 501 and **Config** explicitly enables it.
- Closing a **SearXNGSearcher** cancels active searches via an internal shutdown signal so in-flight calls return promptly instead of waiting for upstream completion.
- **CLI Mode** and **MCP Mode** are mutually exclusive — any CLI argument activates **CLI Mode**, while zero arguments activate **MCP Mode** with **MCP Stdin Preflight**.
- **Debug Mode** gates exposure of **UnresponsiveEngines** in JSON output and enables verbose HTTP logging to stderr.
- **CLIFlags** maps to **SearchArgs** plus mode-selection, transport, and retry controls (`--json`, `--help`, `--version`, `--debug`, `--searxng-url`, `--timeout`, `--max-retries`, `--allow-get-fallback`).
- **ValidationError** is returned when **SearchArgs** fail pre-request validation before any HTTP call.
- **SearXNGError** and **HTMLResponseError** are distinct, independent error types: **SearXNGError** represents service-layer and HTTP-level failures from SearXNG, while **HTMLResponseError** represents an HTML response returned instead of JSON (it is not a **SearXNGError** and does not carry **SearXNGError** status/content-type details).
- **Config** reads the SearXNG URL from **CLIFlags** or `SEARXNG_URL` (failing if neither is set) and enables **GET Fallback** only when explicitly opted in.

## Example dialogue

> **Dev:** "Why did the CLI mode search return HTML instead of JSON?"
>
> **Domain expert:** "That's an **HTMLResponseError** — the SearXNG instance at that **Config** URL doesn't have `format=json` enabled. Check the server's settings. The **SearXNGSearcher** tries a **POST** first. If POST is rejected with 405 or 501, fix the reverse proxy or explicitly enable **GET Fallback** with `SEARXNG_ALLOW_GET_FALLBACK=1`; an HTML response is not a method issue — it's the SearXNG config."
>
> **Dev:** "And I see duplicate answers in the output for DuckDuckGo queries. What's that about?"
>
> **Domain expert:** "The **Deduplicate** step handles that. DuckDuckGo puts the same Wikipedia snippet in both the **Answer** and the **Infobox**. When non-empty infobox content exists, empty answers are dropped first; remaining answers are checked only if they come from the `duckduckgo` engine — if the answer text is a prefix of any infobox content, it's filtered out. Non-empty non-DuckDuckGo answers pass through."
>
> **Dev:** "I ran a query with `--debug` and saw my search query logged in plain text. Is that safe?"
>
> **Domain expert:** "**Debug Mode** logs the full HTTP request body, so yes — avoid sensitive queries. Also note that `--debug` gates the **UnresponsiveEngines** field in JSON output; without it you won't see which engines failed."
>
> **Dev:** "The server at `192.168.1.50` uses plain HTTP. There's no warning, but the same instance at `search.example.com` does warn. And I just noticed that `printer.local` also warns now — it used to be quiet. Why?"
>
> **Domain expert:** "That's **Private Host Detection**. The HTTP warning is suppressed only for RFC-grounded private destinations: literal `localhost` / `*.localhost` (RFC 6761) and literal addresses inside the private/loopback/link-local/ULA/CGNAT/multicast/broadcast ranges listed in ADR-003. There is no DNS resolution and no private-TLD allowlist. `192.168.1.50` matches RFC 1918 and is silent; `search.example.com` is a public name and warns. `printer.local` is not considered private by this check — RFC 6762 defines `.local` as a multicast-DNS link-local namespace, not a private-network indicator — so it now triggers the warning too. If you don't want the warning for a LAN-only host, either bind SearXNG to a literal RFC 1918 address or put TLS in front of it."

## Flagged ambiguities

1. **"Answer" ambiguity**: **Answer** refers both to the normalized instant-answer union entry (which derives display text for typed answers lacking legacy text) and to the top-level `answers` array in the SearXNG JSON response. SearXNG documentation also mentions a legacy flat-string `{"answer": "..."}` format, which is distinct from the typed entry used here.

2. **"Searcher" vs "SearXNGSearcher"**: The broader term "Searcher" appears in docstrings and developer discussion but is not a separate exported concept — only **SearXNGSearcher** exists in the domain API.

3. **`NumberOfResults` post-processing**: SearXNG may return `number_of_results = 0` even when results exist. Response normalization silently corrects this to the actual result count when results are non-empty, so consumers cannot treat it as an unmodified pass-through from SearXNG.

4. **`corrections` explicitly excluded**: The SearXNG response includes a `corrections` string array (spelling corrections from search engines), but this field is intentionally absent from **SearchResponse** per ADR-005 — it is not exposed in any output mode.

5. **`UnresponsiveEngines` conditional exposure**: **UnresponsiveEngines** is always captured during normalization but serialized to JSON only in **Debug Mode**. In **CLI Mode** text output, it is never printed to stdout — it appears only in stderr debug logs.

6. **Unknown engines/categories silently ignored by SearXNG**: When `engines` or `categories` contains unknown names, SearXNG silently falls back to defaults (`wikipedia` for engines, `general` for categories) and returns results with `warnings: []` — no error or warning is emitted. The MCP server cannot detect this, so consumers should not treat returned results as confirmation that a requested engine or category was used.
