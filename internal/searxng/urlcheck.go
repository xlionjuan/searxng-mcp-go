package searxng

import (
	"errors"
	"fmt"
	"net/url"
)

var (
	errBaseURLEmpty         = errors.New("baseurl cannot be empty")
	errInvalidURL           = errors.New("invalid URL")
	errUnsupportedURLScheme = errors.New("url must use http or https scheme")
	errURLMissingHost       = errors.New("url must include a host (e.g., search.example.com)")
	errURLHasUserInfo       = errors.New("url must not contain userinfo (user:password@host)")
)

// validateBaseURL parses and validates baseURL, returning the parsed URL on success.
func validateBaseURL(baseURL string) (*url.URL, error) {
	if baseURL == "" {
		return nil, errBaseURLEmpty
	}

	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidURL, err)
	}

	if parsed.Scheme != schemeHTTP && parsed.Scheme != schemeHTTPS {
		return nil, errUnsupportedURLScheme
	}

	if parsed.Host == "" {
		return nil, errURLMissingHost
	}

	if parsed.User != nil {
		return nil, errURLHasUserInfo
	}

	return parsed, nil
}
