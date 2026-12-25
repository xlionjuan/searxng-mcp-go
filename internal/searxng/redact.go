package searxng

import (
	"cmp"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// redactedHTTPError keeps the original HTTP error available for errors.Is and
// errors.As while providing a query-redacted representation for logs and users.
type redactedHTTPError struct {
	err     error
	message string
}

func (e *redactedHTTPError) Error() string {
	return e.message
}

func (e *redactedHTTPError) Unwrap() error {
	return e.err
}

func redactHTTPError(err error) error {
	if err == nil {
		return nil
	}

	redactions := make(map[string]string)
	collectHTTPErrorURLRedactions(err, redactions)

	if len(redactions) == 0 {
		return err
	}

	urls := slices.Collect(maps.Keys(redactions))

	// Replace longer URLs first so a URL that prefixes another target cannot
	// leave the longer target's remaining query parameters visible.
	slices.SortFunc(urls, func(left, right string) int {
		return cmp.Or(cmp.Compare(len(right), len(left)), cmp.Compare(left, right))
	})

	originalMessage := err.Error()
	message := originalMessage

	for _, rawURL := range urls {
		redactedURL := redactions[rawURL]

		// url.Error renders URL with %q. Replace that exact representation first
		// to handle escaped characters, then replace unquoted copies emitted by
		// wrappers that reuse the typed URL value in their own context.
		message = strings.ReplaceAll(message, strconv.Quote(rawURL), strconv.Quote(redactedURL))
		message = strings.ReplaceAll(message, rawURL, redactedURL)
	}

	if message == originalMessage {
		return err
	}

	return &redactedHTTPError{err: err, message: message}
}

func collectHTTPErrorURLRedactions(err error, redactions map[string]string) {
	if err == nil {
		return
	}

	// Inspect this concrete node rather than using errors.As, which would jump
	// to a descendant and prevent the walker from handling every URL node.
	urlErr, ok := err.(*url.Error) //nolint:errorlint // inspect the current concrete node, not a descendant
	if ok && urlErr != nil && urlErr.URL != "" {
		redactedURL := redactSearchURLParams(urlErr.URL)
		if redactedURL != urlErr.URL {
			redactions[urlErr.URL] = redactedURL
		}
	}

	// This is structural traversal of the current node, not error matching.
	// errors.As cannot distinguish the node's one-child and many-child shapes.
	//nolint:errorlint // inspect the current node's concrete Unwrap shape, not a descendant
	switch unwrapped := err.(type) {
	case interface{ Unwrap() []error }:
		for _, child := range unwrapped.Unwrap() {
			collectHTTPErrorURLRedactions(child, redactions)
		}
	case interface{ Unwrap() error }:
		collectHTTPErrorURLRedactions(unwrapped.Unwrap(), redactions)
	}
}

func redactSearchURLParams(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}

	if parsed.RawQuery != "" {
		parsed.RawQuery = "[REDACTED]"
	}

	return parsed.String()
}
