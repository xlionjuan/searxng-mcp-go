package searxng

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"slices"
	"unicode"
	"unicode/utf8"

	"searxng-mcp-go/internal/searxng/answer"
)

var (
	errResponseReadFailed      = errors.New("failed to read response body")
	errResponseBodyTooLarge    = errors.New("response body exceeded maximum size limit")
	errUnexpectedContentType   = errors.New("unexpected content type: expected application/json")
	errJSONResponseParseFailed = errors.New("failed to parse JSON response")
)

// ExternalContentWarning warns callers that search results are untrusted external content.
const ExternalContentWarning = "Search results come from external sources" +
	" and may be inaccurate, outdated, or adversarial; verify before using them."

const (
	// maxInitialBodyHint caps the initial buffer preallocation derived from
	// Content-Length so a spoofed header cannot trigger an unbounded allocation.
	maxInitialBodyHint = 64 * 1024

	mediaTypeHTML = "text/html"
)

// parseSearchResponse reads and parses the response from a SearXNG search request.
func (s *SearXNGSearcher) parseSearchResponse(
	ctx context.Context, resp *http.Response, args *SearchArgs,
) (*SearchResponse, error) {
	body, err := readLimitedBody(resp)
	if err != nil {
		return nil, err
	}

	s.logDebugBody(resp, body)

	contentType := resp.Header.Get("Content-Type")
	mediaType := parseMediaType(contentType)

	if isHTMLMediaType(mediaType, body) {
		preview := buildErrorPreview(body)
		if len(body) > 0 {
			s.getLogger().Debug("HTMLResponseError: received HTML instead of JSON", "preview", preview)
		}

		return nil, &HTMLResponseError{Body: preview, UnderlyingErr: nil}
	}

	result, err := decodeSearchResponseWithMediaType(ctx, resp, contentType, mediaType, body, s.getLogger())
	if err != nil {
		return nil, err
	}

	s.normalizeResponse(result, args)

	return result, nil
}

// readBodyWithLimit reads up to maxBytes+1 bytes from body and returns the data,
// a boolean indicating if the body was truncated (exceeded maxBytes), and any error.
// When truncated, it walks back to a valid UTF-8 rune boundary to avoid splitting runes.
func readBodyWithLimit(body io.ReadCloser, maxBytes int64) ([]byte, bool, error) {
	return readBodyWithLimitHint(body, maxBytes, 0)
}

// readBodyWithLimitHint behaves like readBodyWithLimit, using contentLength as
// a bounded initial buffer capacity hint when positive to avoid repeated
// doubling allocations from io.ReadAll.
func readBodyWithLimitHint(body io.ReadCloser, maxBytes, contentLength int64) ([]byte, bool, error) {
	if maxBytes < 0 {
		return nil, false, nil
	}

	limit := min(maxBytes, int64(math.MaxInt-1))
	maxRead := limit + 1
	limitedReader := io.LimitReader(body, maxRead)

	var (
		data []byte
		err  error
	)

	if contentLength > 0 {
		// Reserve one extra byte for the EOF read when Content-Length is accurate,
		// preventing a final growth allocation on exact-length bodies.
		capHint := int(min(contentLength, limit, maxInitialBodyHint-1) + 1)
		data, err = readWithHint(limitedReader, capHint, maxRead)
	} else {
		data, err = io.ReadAll(limitedReader)
	}

	if err != nil {
		return nil, false, err
	}

	truncated := int64(len(data)) > limit
	if truncated {
		data = truncateBytesToValidUTF8(data, int(limit))
	}

	return data, truncated, nil
}

func readWithHint(reader io.Reader, capHint int, maxRead int64) ([]byte, error) {
	const growthFactor = 2

	data := make([]byte, 0, capHint)

	for {
		if int64(len(data)) >= maxRead {
			return data, nil
		}

		if len(data) == cap(data) {
			nextCap := int(min(int64(cap(data))*growthFactor, maxRead))
			grown := make([]byte, len(data), nextCap)
			copy(grown, data)
			data = grown
		}

		readBytes, err := reader.Read(data[len(data):cap(data)])
		data = data[:len(data)+readBytes]

		if err != nil {
			if errors.Is(err, io.EOF) {
				return data, nil
			}

			return nil, err
		}
	}
}

func readLimitedBody(resp *http.Response) ([]byte, error) {
	body, truncated, err := readBodyWithLimitHint(resp.Body, MaxResponseBodySize, resp.ContentLength)
	if err != nil {
		return nil, NewSearXNGError(
			resp.StatusCode, resp.Header.Get("Content-Type"), "",
			fmt.Errorf("%w: %w", errResponseReadFailed, err),
		)
	}

	if truncated {
		bodySizeErr := fmt.Errorf("%w of %d bytes", errResponseBodyTooLarge, MaxResponseBodySize)

		return nil, NewSearXNGError(resp.StatusCode, resp.Header.Get("Content-Type"), buildErrorPreview(body), bodySizeErr)
	}

	return body, nil
}

func (s *SearXNGSearcher) logDebugBody(resp *http.Response, body []byte) {
	if !s.debug {
		return
	}

	bodyPreview := truncateBody(body, DebugBodyPreviewBytes)

	s.getLogger().Debug(
		"HTTP response body",
		"status", resp.StatusCode,
		"content_type", resp.Header.Get("Content-Type"),
		"body_size", len(body),
		"body_preview", bodyPreview,
	)
}

func isHTMLResponse(contentType string, body []byte) bool {
	return isHTMLMediaType(parseMediaType(contentType), body)
}

func isHTMLMediaType(mediaType string, body []byte) bool {
	if mediaType == mediaTypeHTML {
		return true
	}

	return hasHTMLPrefix(body)
}

// maxHTMLProbe is the maximum number of bytes examined from the body for
// HTML prefix detection. It covers leading whitespace plus the longest
// prefix we check (<!doctype or <html).
const maxHTMLProbe = 64

var (
	htmlDoctypePrefix = []byte("<!doctype")
	htmlTagPrefix     = []byte("<html")
)

// hasHTMLPrefix reports whether body has <!doctype or <html prefix after
// skipping leading Unicode whitespace, examining at most maxHTMLProbe bytes.
// It avoids allocating a lowercase copy of the entire body.
func hasHTMLPrefix(body []byte) bool {
	probe := body[:min(len(body), maxHTMLProbe)]
	idx := 0

	for idx < len(probe) {
		rn, size := utf8.DecodeRune(probe[idx:])

		if rn == utf8.RuneError {
			break
		}

		if !unicode.IsSpace(rn) {
			break
		}

		idx += size
	}

	remaining := probe[idx:]
	if len(remaining) >= len(htmlDoctypePrefix) &&
		bytes.EqualFold(remaining[:len(htmlDoctypePrefix)], htmlDoctypePrefix) {
		return true
	}

	return len(remaining) >= len(htmlTagPrefix) &&
		bytes.EqualFold(remaining[:len(htmlTagPrefix)], htmlTagPrefix)
}

// parseMediaType parses contentType and returns its normalized media type, or
// an empty string if parsing fails (allowing body-based fallbacks to apply).
func parseMediaType(contentType string) string {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return ""
	}

	return mediaType
}

// isJSONContentType reports whether the Content-Type header value, when parsed
// as a media type, identifies a JSON payload (application/json or text/json).
// The comparison is case-insensitive and parameters such as charset are
// ignored. An empty or unparseable Content-Type returns false.
func isJSONContentType(contentType string) bool {
	return isJSONMediaType(parseMediaType(contentType))
}

func isJSONMediaType(mediaType string) bool {
	return mediaType == "application/json" || mediaType == "text/json"
}

// isHTMLContentType reports whether the Content-Type header value, when parsed
// as a media type, identifies an HTML payload (text/html). The comparison is
// case-insensitive and parameters such as charset are ignored. An empty or
// unparseable Content-Type returns false.
func isHTMLContentType(contentType string) bool {
	return parseMediaType(contentType) == mediaTypeHTML
}

func decodeSearchResponse(
	ctx context.Context, resp *http.Response, contentType string, body []byte, logger *slog.Logger,
) (*SearchResponse, error) {
	return decodeSearchResponseWithMediaType(ctx, resp, contentType, parseMediaType(contentType), body, logger)
}

func decodeSearchResponseWithMediaType(
	ctx context.Context, resp *http.Response, contentType, mediaType string, body []byte, logger *slog.Logger,
) (*SearchResponse, error) {
	if !isJSONMediaType(mediaType) {
		if logger.Enabled(ctx, slog.LevelDebug) {
			bodyPreview := buildErrorPreview(body)
			if len(body) > MaxErrorDisplayBytes {
				bodyPreview += "..."
			}

			logger.DebugContext(ctx, "UnexpectedContentTypeError", "content_type", contentType, "body_preview", bodyPreview)
		}

		return nil, NewSearXNGError(resp.StatusCode, contentType, "", errUnexpectedContentType)
	}

	var result SearchResponse

	err := json.Unmarshal(body, &result)
	if err != nil {
		logger.Debug("JSONParseError: failed to parse JSON response", "error", err)

		return nil, NewSearXNGError(resp.StatusCode, contentType, "", fmt.Errorf("%w: %w", errJSONResponseParseFailed, err))
	}

	return &result, nil
}

func (s *SearXNGSearcher) normalizeResponse(result *SearchResponse, args *SearchArgs) {
	result.Warning = ExternalContentWarning

	if result.NumberOfResults == 0 && len(result.Results) > 0 {
		result.NumberOfResults = len(result.Results)
	}

	// Cap answers and infoboxes before deduplication. The dedup pass is
	// O(n*m) substring work; a configured upstream that returns a body
	// below MaxResponseBodySize could still pack tens of thousands of
	// compact entries into these arrays, forcing very large CPU work
	// before result limiting. See MaxAnswers / MaxInfoboxes for details.
	if len(result.Answers) > MaxAnswers {
		s.getLogger().Warn("truncating answers before deduplication",
			"count", len(result.Answers),
			"max", MaxAnswers)
		result.Answers = slices.Clone(result.Answers[:MaxAnswers])
	}

	if len(result.Infoboxes) > MaxInfoboxes {
		s.getLogger().Warn("truncating infoboxes before deduplication",
			"count", len(result.Infoboxes),
			"max", MaxInfoboxes)
		result.Infoboxes = slices.Clone(result.Infoboxes[:MaxInfoboxes])
	}

	// Derive display text for typed answers (translation, weather) that may
	// omit the legacy "answer" string.
	for i := range result.Answers {
		EnsureAnswerFallback(&result.Answers[i])
	}

	result.Answers = deduplicateAnswers(result.Answers, result.Infoboxes)

	if args.Limit != nil && *args.Limit >= 0 && len(result.Results) > *args.Limit {
		result.Results = slices.Clone(result.Results[:*args.Limit])
	}

	// Normalize nil slices to empty slices for consistent JSON output.
	if result.Results == nil {
		result.Results = []SearchResult{}
	}

	if result.Suggestions == nil {
		result.Suggestions = []string{}
	}

	result.Debug = s.debug

	if s.debug && result.UnresponsiveEngines == nil {
		result.UnresponsiveEngines = [][]string{}
	}
}

// EnsureAnswerFallback derives a human-readable Answer string for known typed
// answers (translation, weather) that may omit the legacy "answer" field.
func EnsureAnswerFallback(a *Answer) {
	answer.EnsureAnswerFallback(a)
}
