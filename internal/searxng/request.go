package searxng

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// defaultChromeVersion is the Chrome major version used in browser-emulation
// headers. Bump this when SearXNG's limiter starts blocking the current version.
var defaultChromeVersion = "147"

// defaultUserAgent is the full User-Agent string, composed from
// defaultChromeVersion so that a version bump keeps UA and Sec-Ch-Ua in sync.
var defaultUserAgent = "Mozilla/5.0 (X11; Linux x86_64)" +
	" AppleWebKit/537.36 (KHTML, like Gecko)" +
	" Chrome/" + defaultChromeVersion + ".0.0.0 Safari/537.36"

// defaultSecChUa is the Sec-Ch-Ua header value, composed from
// defaultChromeVersion to stay in sync with defaultUserAgent (ADR-015).
var defaultSecChUa = `"Google Chrome";v="` + defaultChromeVersion +
	`", "Not.A/Brand";v="8", "Chromium";v="` + defaultChromeVersion + `"`

// defaultBrowserHeaders holds the pre-canonicalized browser-emulation headers
// cloned onto outgoing requests to avoid repeated Header.Set allocations.
var defaultBrowserHeaders = http.Header{
	"User-Agent": {defaultUserAgent},
	"Accept": {
		"text/html,application/xhtml+xml,application/xml;q=0.9," +
			"image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7",
	},
	"Accept-Language":    {"en-US,en;q=0.9"},
	"Sec-Fetch-Mode":     {"navigate"},
	"Sec-Fetch-Dest":     {"document"},
	"Sec-Fetch-Site":     {"none"},
	"Sec-Fetch-User":     {"?1"},
	"Sec-Ch-Ua":          {defaultSecChUa},
	"Sec-Ch-Ua-Mobile":   {"?0"},
	"Sec-Ch-Ua-Platform": {`"Linux"`},
	"Priority":           {"u=0, i"},
}

// defaultPOSTHeaders holds the pre-canonicalized headers for POST search
// requests (Content-Type plus the 11 browser-emulation headers) so cloning
// replaces 12 Header.Set calls and per-header slice allocations.
var defaultPOSTHeaders = func() http.Header {
	hdr := defaultBrowserHeaders.Clone()
	hdr.Set("Content-Type", "application/x-www-form-urlencoded")

	return hdr
}()

// postRequestHeaderCount is the exact number of headers set on a POST search
// request (Content-Type plus the 11 browser-emulation headers).
const postRequestHeaderCount = 12

var errSearchEndpointNotPrecomputed = errors.New("search endpoint not precomputed")

// computeSearchEndpoint clones parsed and normalizes its path so the returned
// URL points at the SearXNG /search endpoint with no query string or fragment.
// This is called once at searcher construction time after validateBaseURL.
func computeSearchEndpoint(parsed *url.URL) *url.URL {
	endpoint := parsed.Clone()
	endpoint.RawQuery = ""
	endpoint.Fragment = ""

	trimmedPath := strings.TrimRight(endpoint.Path, "/")

	lastSegment := trimmedPath
	if _, segment, found := strings.CutLast(trimmedPath, "/"); found {
		lastSegment = segment
	}

	if lastSegment != "search" {
		if trimmedPath == "" {
			endpoint.Path = "/search"
		} else {
			endpoint.Path = trimmedPath + "/search"
		}
	} else {
		endpoint.Path = trimmedPath
	}

	return endpoint
}

// encodeSearchParams encodes SearchArgs as application/x-www-form-urlencoded
// form data in strict lexicographical key order (categories, engines, format,
// language, pageno, q, safesearch, time_range) so its output is byte-for-byte
// identical to url.Values.Encode() without allocating a map or key slice.
func encodeSearchParams(args *SearchArgs) string {
	const (
		fixedOverhead  = 40
		intBufCapacity = 20
		decimalBase    = 10
	)

	var (
		buf    strings.Builder
		numBuf [intBufCapacity]byte
	)

	buf.Grow(
		fixedOverhead +
			len(args.Categories) +
			len(args.Engines) +
			len(args.Language) +
			len(args.Query) +
			len(args.TimeRange),
	)

	if args.Categories != "" {
		buf.WriteString("categories=")
		buf.WriteString(url.QueryEscape(args.Categories))
		buf.WriteByte('&')
	}

	if args.Engines != "" {
		buf.WriteString("engines=")
		buf.WriteString(url.QueryEscape(args.Engines))
		buf.WriteByte('&')
	}

	buf.WriteString("format=json&")

	if args.Language != "" {
		buf.WriteString("language=")
		buf.WriteString(url.QueryEscape(args.Language))
		buf.WriteByte('&')
	}

	if args.Pageno != nil {
		buf.WriteString("pageno=")
		buf.Write(strconv.AppendInt(numBuf[:0], int64(*args.Pageno), decimalBase))
		buf.WriteByte('&')
	}

	buf.WriteString("q=")
	buf.WriteString(url.QueryEscape(args.Query))
	buf.WriteString("&safesearch=")
	buf.Write(strconv.AppendInt(numBuf[:0], int64(args.SafeSearch), decimalBase))

	if args.TimeRange != "" {
		buf.WriteString("&time_range=")
		buf.WriteString(url.QueryEscape(args.TimeRange))
	}

	return buf.String()
}

// buildSearchRequest constructs an HTTP request for searching SearXNG.
// It uses the precomputed search endpoint string and only encodes per-request
// form parameters; the endpoint path is never re-derived here.
func (s *SearXNGSearcher) buildSearchRequest(ctx context.Context, args *SearchArgs) (*http.Request, string, error) {
	if s.searchEndpoint == nil {
		return nil, "", NewSearXNGError(0, "", "", errSearchEndpointNotPrecomputed)
	}

	endpointStr := s.searchEndpointStr
	if endpointStr == "" {
		endpointStr = s.searchEndpoint.String()
	}

	postBodyStr := encodeSearchParams(args)

	postReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpointStr, strings.NewReader(postBodyStr))
	if err != nil {
		return nil, "", NewSearXNGError(0, "", "", fmt.Errorf("%w: %w", errRequestCreateFailed, err))
	}

	postReq.Header = defaultPOSTHeaders.Clone()
	// Refresh the two ADR-015 dynamic values in-place (zero extra allocs) so
	// test overrides of defaultUserAgent / defaultSecChUa still take effect.
	postReq.Header["User-Agent"][0] = defaultUserAgent
	postReq.Header["Sec-Ch-Ua"][0] = defaultSecChUa

	return postReq, postBodyStr, nil
}

// setBrowserHeaders sets browser-like HTTP headers to bypass SearXNG bot detection.
func setBrowserHeaders(req *http.Request) {
	if len(req.Header) == 0 {
		req.Header = defaultBrowserHeaders.Clone()
	} else {
		for key, vals := range defaultBrowserHeaders {
			req.Header[key] = slices.Clone(vals)
		}
	}

	req.Header["User-Agent"][0] = defaultUserAgent
	req.Header["Sec-Ch-Ua"][0] = defaultSecChUa
}
