# Output Format and Limits

Two output modes: **CLI text mode** (default) and **JSON mode** (`--json`, also used by MCP `search`).

```bash
./searxng-mcp-go "apple inc"         # CLI text mode
./searxng-mcp-go "apple inc" --json  # JSON mode
```

## Example (Query: `apple inc`)

Triggers infoboxes, results, and suggestions (DuckDuckGo Wikipedia answers are deduplicated against infobox content; see [SEARXNG_ANSWER_DEDUP.md](SEARXNG_ANSWER_DEDUP.md)).

### CLI Text Mode

```text
=== Web Search Results ===
Warning: Search results come from external sources and may be inaccurate, outdated, or adversarial; verify before using them.

=== Infoboxes ===

[1] Apple Inc.
    Apple Inc. is an American multinational technology company headquartered in Cupertino, California...
    Attributes:
      - Type: Public
      - Founded: April 01, 1976, in Los Altos, California, US
    URLs:
      - Wikipedia: https://en.wikipedia.org/wiki/Apple_Inc.
      - Official site: https://www.apple.com/

=== Results ===

Found 16 total (showing 10) results for 'apple inc':

1. Apple Inc.
   URL: https://www.apple.com/
   Summary: Discover the innovative world of Apple...
   Engine: ddg definitions

=== Search Suggestions ===

  - Apple app
  - Apple Inc stock
```

### JSON Mode

```json
{
  "query": "apple inc",
  "warning": "Search results come from external sources and may be inaccurate, outdated, or adversarial; verify before using them.",
  "number_of_results": 16,
  "infoboxes": [
    {
      "infobox": "Apple Inc.",
      "content": "Apple Inc. is an American multinational technology company...",
      "attributes": [{ "label": "Type", "value": "Public" }],
      "urls": [{ "title": "Official site", "url": "https://www.apple.com/" }]
    }
  ],
  "results": [
    {
      "title": "Apple Inc.",
      "url": "https://www.apple.com/",
      "content": "Discover the innovative world of Apple...",
      "engine": "ddg definitions"
    }
  ],
  "suggestions": ["Apple app", "Apple Inc stock"]
}
```

## JSON Field Order & Empty-Field Rules

Go's `encoding/json.Marshal` emits fields in struct declaration order (`MarshalJSON` override):

1. `query` — echoed query
2. `warning` — static external-content advisory (always present on success)
3. `answers` — direct answers (`omitempty`)
4. `number_of_results` — integer count (normalized from `0` to `len(results)` when results exist)
5. `infoboxes` — knowledge panels (`omitempty`)
6. `results` — always present (`[]` when empty, never omitted or `null`)
7. `suggestions` — always present (`[]` when empty, never omitted or `null`)
8. `unresponsive_engines` — debug mode only ([ADR-006](adr/006-unresponsive-engines-debug-only.md)); `[]` when empty in debug mode, omitted otherwise

`corrections` is intentionally excluded in all modes ([ADR-005](adr/005-no-corrections.md)). Optional sub-fields (`infobox.attributes`, `infobox.urls`, `answer.template`) are omitted when empty; `result.publishedDate` is omitted in JSON only when `nil` (a pointer to `""` still serializes as `""`), while CLI text mode omits both `nil` and `""`.

**CLI text mode:** emits the `=== Web Search Results ===` warning header on success, omits entire empty sections/subsections (`=== Answers ===`, `=== Infoboxes ===`, `Attributes:`, `URLs:`, `=== Results ===`, `Summary:`, `Published date:`, `=== Search Suggestions ===`), and prints `Found N total (showing M) results for '...'` when `number_of_results` exceeds rendered count.

## CLI Terminal Control Sanitization

To prevent ANSI/OSC/DCS escape-sequence injection in terminal transcripts, `formatResults` passes every upstream text field through `sanitizeTerminalControl` in `format.go` ([ADR-010](adr/010-cli-terminal-control-sanitization.md)):

- C0 controls (`0x00`–`0x1F` except `\t`, `\n`), DEL (`0x7F`), C1 controls (`U+0080`–`U+009F`), and invalid UTF-8 bytes are visibly rewritten as `\xNN`.
- `\t`, `\n`, and all other printable Unicode (CJK, emoji, accented Latin) are preserved unchanged.
- JSON and MCP modes are unchanged; consumers must treat returned strings as untrusted data, not terminal-ready text.

## Limits

| Limit | Value | Scope | Overflow Behavior |
|-------|-------|-------|-------------------|
| Response body size | 2 MB (`MaxResponseBodySize`) | All modes | Checked before JSON parse; rejected with `SearXNGError` (`"response body exceeded maximum size limit"`). Error `ResponseBody` preview is truncated to 200 bytes (`MaxErrorDisplayBytes`) on a valid UTF-8 boundary. |
| Per-result / infobox content | 4000 runes (`MaxContentRunes`) | CLI text only | `formatResults` truncates `content` to 4000 runes. JSON and MCP return full normalized text ([ADR-011](adr/011-max-content-runes-cli-only.md)). |
| Answers count | 100 (`MaxAnswers`) | All modes | Trimmed in `normalizeResponse` before dedup with a warning log ([SEARXNG_ANSWER_DEDUP.md](SEARXNG_ANSWER_DEDUP.md)). |
| Infoboxes count | 100 (`MaxInfoboxes`) | All modes | Same rationale and warning behavior as `MaxAnswers`. |
