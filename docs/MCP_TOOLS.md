# MCP Tools Reference

The server exposes a single read-only tool, **`search`**, over MCP stdio (`readOnlyHint: true`, `openWorldHint: true`, `additionalProperties: false`). It proxies queries to SearXNG (`format=json`) and returns serialized JSON via `TextContent` (or `IsError: true` text on failure).

For configuration, env-only MCP mode, timeout, retry defaults, GET fallback, and stdin preflight rules, see [INSTALL.md](INSTALL.md). For wire-format field ordering and truncation limits, see [OUTPUT_FORMAT.md](OUTPUT_FORMAT.md).

## `search` Parameters

| Parameter | Type | Required | Default | Description |
|-----------|------|----------|---------|-------------|
| `query` | string | Yes | — | Search query. Max 500 runes. |
| `language` | string | No | `""` | Language code (e.g., `en`, `zh-tw`, `ja`). Max 35 runes. Empty or case-insensitive `"auto"` omits the parameter so SearXNG decides. |
| `safesearch` | integer | No | `0` | `0` Off, `1` Moderate, `2` Strict. |
| `time_range` | string | No | — | `""` (no limit), `day`, `month`, or `year`. |
| `categories` | string | No | — | Comma-separated categories (e.g., `general`, `it`, `science`, `news`, `map`, `music`, `files`, `social media`). Max 4096 UTF-8 bytes. |
| `engines` | string | No | — | Comma-separated engine names (e.g., `google,bing,duckduckgo`). Max 4096 UTF-8 bytes. |
| `pageno` | integer, null | No | `1` | Pagination page number (`>= 1` when non-`null`; omitted from request when unset/`null` so SearXNG defaults to 1). |
| `limit` | integer | No | `10` | Max results returned (`1`–`20`). |

### Example Requests

Minimal:

```json
{ "query": "golang tutorial" }
```

Combined:

```json
{
  "query": "climate change research",
  "language": "en",
  "safesearch": 2,
  "time_range": "month",
  "categories": "news",
  "engines": "google,bing",
  "pageno": 2,
  "limit": 10
}
```

## Response Shape

Returns a JSON-serialized `SearchResponse` (field order, empty-field handling, and limits in [OUTPUT_FORMAT.md](OUTPUT_FORMAT.md)):

| Field | Type | Presence / Notes |
|-------|------|------------------|
| `query` | string | Original query |
| `warning` | string | Static untrusted-external-content advisory (always present on success) |
| `answers` | array | Omitted when empty. Typed answers (`translations`, `current`, `forecasts`, `service`; see `internal/searxng/answer/answer.go`) derive a display `answer` string (e.g., `"Translation: ..."`, `"Weather: ..."`) during normalization |
| `number_of_results` | integer | Normalized from `0` to `len(results)` when results exist |
| `infoboxes` | array | Knowledge panels (omitted when empty) |
| `results` | array | Always present (`[]` when empty). Each item: `title`, `url`, `content`, `engine`, optional `publishedDate` (unmodified) |
| `suggestions` | array | Always present (`[]` when empty) |
| `unresponsive_engines` | array | `[engine, error]` pairs; debug mode only ([ADR-006](adr/006-unresponsive-engines-debug-only.md)) |

### Typed Answer Example

```json
{
  "query": "translate hello to french",
  "warning": "Search results come from external sources and may be inaccurate, outdated, or adversarial; verify before using them.",
  "answers": [
    {
      "answer": "Translation: bonjour",
      "engine": "libretranslate",
      "translations": [
        {
          "text": "bonjour",
          "transliteration": "bɔ̃ʒuʁ",
          "examples": ["Bonjour le monde", "Bonjour, comment ça va ?"],
          "definitions": ["a formal greeting"],
          "synonyms": ["salut", "coucou"]
        }
      ]
    }
  ],
  "number_of_results": 0,
  "results": [],
  "suggestions": []
}
```

## Error Responses

The server surfaces three error types: `ValidationError`, `HTMLResponseError`, and `SearXNGError`.

### Validation Errors

- **MCP SDK schema validation** runs before the handler (JSON Schema bounds such as missing `query`, `query` >500 runes, `language` >35 runes, out-of-range `safesearch`/`pageno`/`limit`, invalid `time_range`, wrong types, or unknown parameters). Exact wording comes from `github.com/modelcontextprotocol/go-sdk` (pinned in `go.mod`), typically `validating "arguments": ... /properties/<field> ...`.
- **Handler validation** runs after argument decoding:

| Condition | Response Format |
|-----------|-----------------|
| Empty/whitespace-only `query` | `Validation error: validation error on "query": search query cannot be only whitespace` |
| Query control characters | `Validation error: validation error on "query": contains invalid control characters` |
| Invalid `categories` / `engines` | `Validation error: validation error on "<field>": <reason>` (>4096 bytes, empty CSV item, >50 runes after trimming whitespace, `/` or `\`, or ASCII control char) |
| Invalid `language` | `Validation error: validation error on "language": must be a valid language code (e.g., en, zh-tw, ja, en-US)` |

### Search & Transport Errors

| Condition | Response Format (client-facing) |
|-----------|---------------------------------|
| Network failure | `Search error: searxng error (status 0): failed to execute search request: <err>` |
| HTTP error (4xx/5xx) | `Search error: searxng error (status <N>) - content-type <type>: <err>` (`content-type` omitted if header absent) |
| POST `/search` rejected (405/501) | `Search error: searxng error (status 405/501) - content-type <type>: search method rejected: SearXNG rejected the search request; check reverse proxy method handling or set SEARXNG_ALLOW_GET_FALLBACK=1 to opt in to GET fallback` (`403` returns `forbidden: access denied` without the fallback hint) |
| GET fallback transport/request-creation failure | Surfaces the original POST `405`/`501` `SearXNGError` to MCP while logging the full joined error (`errGETFallbackUsed` + transport error, or `errRequestCreateFailed`) server-side |
| GET fallback HTTP error (e.g., 403/405/500) | Passes through normal HTTP handling/retry classification; MCP returns the GET response's `SearXNGError` |
| Empty results after retries | `Search error: searxng error (status 0): failed to execute search request: search returned empty results after all retries` |
| Invalid JSON | `Search error: searxng error (status <N>) - content-type <type>: <err>` |
| HTML response (JSON disabled) | `Search error: searxng returned html instead of json - json output may not be enabled on the server` (static message; no body/query leaked) |
| Other unexpected errors | `Search error: request failed` (full error logged server-side) |

Query parameters in request and redirect URLs are redacted to `[REDACTED]` before reaching MCP output or ordinary server logs (see [INSTALL.md](INSTALL.md)).

### Shutdown

On `SIGINT` or `SIGTERM`, the server immediately calls `SearXNGSearcher.Close()` to cancel in-flight HTTP requests and retry backoff waits so the process exits cleanly with status `0` even while stdin remains open ([ADR-012](adr/012-close-cancels-inflight-searches.md)).

## Retry Behavior

Retries are classified via the `Outcome` enum ([ADR-014](adr/014-retry-outcome-enum.md)).

| Classification | Conditions |
|----------------|------------|
| **Retry** (`OutcomeRetry` / `OutcomeEmptyRetry`) | HTTP `429`, `408`, `5xx` (except `501`); plain transport/network errors; HTTP 200 body read failure (`errResponseReadFailed`); empty response (`results`, `infoboxes`, `answers`, and `suggestions` all empty) on non-final attempts |
| **Abort** (`OutcomeAbort` / `OutcomeEmptyExhausted`) | Non-retryable `4xx` (`400`, `403`, `404`, etc.); `501` (deterministic method rejection); `SearXNGError` (except `errResponseReadFailed`) and `HTMLResponseError`; redirect policy errors ([ADR-008](adr/008-same-hostname-redirect.md)); context cancellation/deadline; empty response (all four arrays empty) on final attempt (returns `errSearchEmptyResults`) |

**Backoff:** `delay = min(baseDelay * 2^attempt, maxDelay)`, jittered to `[delay/2, delay]`, then clamped to `[1s, maxDelay]`. Defaults: `baseDelay = 1s`, `maxDelay = 30s`; values below `1s` are rejected at config time.
