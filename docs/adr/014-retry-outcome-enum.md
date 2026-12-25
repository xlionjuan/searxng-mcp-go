# ADR-014: Retry Outcome Enum

**Status:** Accepted | **Date:** 2026-06-12 (extended 2026-07-13)

**Context:** The retry loop previously relied on a bare `errEmptyResponse` sentinel and an undocumented assumption that `isRetryableError` retried any non-`*SearXNGError` error (issue #247). Furthermore, exhausting retries on empty results originally returned a zero-result success instead of the documented error path (issue #475).

**Decision:** Replace ad hoc error inspection with an explicit five-value `Outcome` enum (`OutcomeSuccess`, `OutcomeRetry`, `OutcomeEmptyRetry`, `OutcomeAbort`, `OutcomeEmptyExhausted`) produced by `classifyOutcome` and consumed by `ShouldRetry`:

- HTTP `408`, `429`, `5xx` (except `501`), plain transport errors, and HTTP 200 body read failures (`errResponseReadFailed`) map to `OutcomeRetry`.
- Non-retryable `4xx`, `501` (deterministic method rejection), `SearXNGError` (except `errResponseReadFailed`), `HTMLResponseError`, redirect policy errors, and context cancellation map to `OutcomeAbort`.
- Empty responses map to `OutcomeEmptyRetry` before the final attempt and **`OutcomeEmptyExhausted`** when `attempt >= maxRetries`, returning wrapped `errSearchEmptyResults` instead of silently succeeding.
