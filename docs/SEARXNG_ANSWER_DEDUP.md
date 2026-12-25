# SearXNG Answer Deduplication

SearXNG's DuckDuckGo engine often returns the same Wikipedia summary in both `answers` and `infoboxes` for entity queries (companies, people, places). Deduplication runs during response normalization (`normalizeResponse` → `deduplicateAnswers` → `answer.DeduplicateAnswers` in `internal/searxng/answer/deduplicate.go`) so both CLI and JSON/MCP outputs benefit from a single source of truth.

## Design Rules

- **No non-empty infoboxes → no-op**: original `answers` pass through unchanged.
- **Empty-text filter**: when dedup runs, answers with empty text are dropped regardless of engine.
- **DuckDuckGo-only gate**: non-empty answers from any engine other than `duckduckgo` (including empty or unknown `Engine`) pass through untouched. This avoids false positives such as dropping a calculator result `"4"` that happens to appear inside an infobox.
- **200-rune prefix match**: strip the `" More at Wikipedia"` suffix, take the first 200 runes via `TruncateRunes`, and check substring containment against infobox `content` (exact-case fast path, then lazy lowercased fallback).

## Bounded Work Cap

Because the loop is `O(len(answers) * len(infoboxes))` substring scans (up to two `strings.Contains` passes per pair), compact JSON payloads under `MaxResponseBodySize` (2 MiB) could still pack tens of thousands of entries. `normalizeResponse` trims both `Answers` and `Infoboxes` to **100 entries each** (`MaxAnswers`, `MaxInfoboxes`) and logs a warning *before* calling deduplication, bounding worst-case work to `100 × 100 × 2 = 20,000` scans while keeping `DeduplicateAnswers` a pure transform.
