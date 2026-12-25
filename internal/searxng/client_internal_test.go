package searxng

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"searxng-mcp-go/internal/testhelper"
)

// --- validateBaseURL tests ---

func TestValidateBaseURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		url     string
		wantErr string
	}{
		{name: "empty", url: "", wantErr: "baseurl cannot be empty"},
		{name: "invalid URL", url: "://invalid", wantErr: "invalid URL"},
		{name: "unsupported scheme", url: "ftp://example.com", wantErr: "url must use http or https scheme"},
		{name: "missing host", url: "https:///search", wantErr: "url must include a host"},
		{name: "valid https", url: "https://search.example.com", wantErr: ""},
		{name: "valid http", url: "http://127.0.0.1:8080", wantErr: ""},
		{name: "valid with path", url: "https://example.com/searxng", wantErr: ""},
		{name: "rejects userinfo", url: "https://user:***@example.com/search", //nolint:gosec // password in test URL
			wantErr: "url must not contain userinfo"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assertValidateBaseURL(t, tt.url, tt.wantErr)
		})
	}
}

func assertValidateBaseURL(t *testing.T, rawURL, wantErr string) {
	t.Helper()

	parsed, err := validateBaseURL(rawURL)
	if wantErr == "" {
		if err != nil {
			t.Fatalf("validateBaseURL(%q) = %v, want nil", rawURL, err)
		}

		if parsed == nil {
			t.Fatalf("validateBaseURL(%q) parsed URL = nil, want non-nil", rawURL)
		}

		return
	}

	if err == nil {
		t.Fatalf("validateBaseURL(%q) = nil, want error containing %q", rawURL, wantErr)
	}

	if parsed != nil {
		t.Fatalf("validateBaseURL(%q) parsed URL = %v, want nil on error", rawURL, parsed)
	}

	if !strings.Contains(err.Error(), wantErr) {
		t.Fatalf("validateBaseURL(%q) = %q, want error containing %q", rawURL, err.Error(), wantErr)
	}
}

// --- isPrivateHost IPv4 / IPv6 tests ---

func TestIsPrivateHost(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		host string
		want bool
	}{
		// Hostname-based private (RFC 6761 §6.3)
		{name: "localhost", host: "localhost", want: true},
		{name: "subdomain localhost", host: "foo.localhost", want: true},
		{name: "uppercase localhost", host: "LOCALHOST", want: true},
		// Non-RFC suffixes — no longer treated as private (ADR-003).
		{name: "lan suffix is not private", host: "nas.lan", want: false},
		{name: "internal suffix is not private", host: "db.internal", want: false},
		{name: "local suffix is not private", host: "printer.local", want: false},
		{name: "home suffix is not private", host: "router.home", want: false},
		{name: "corp suffix is not private", host: "wiki.corp", want: false},
		{name: "intranet suffix is not private", host: "wiki.intranet", want: false},
		{name: "home.arpa suffix is not private", host: "nas.home.arpa", want: false},
		// IPv4 private (RFC 1918, RFC 1122, RFC 5737, RFC 6598, RFC 6890, RFC 8190)
		{name: "10.x.x.x", host: "10.0.0.1", want: true},
		{name: "172.16.0.0", host: "172.16.0.1", want: true},
		{name: "172.31.255.255", host: "172.31.255.255", want: true},
		{name: "192.168.0.0", host: "192.168.1.1", want: true},
		{name: "127.0.0.1 loopback", host: "127.0.0.1", want: true},
		{name: "127.255.255.255 loopback", host: "127.255.255.255", want: true},
		// IPv6 private (RFC 4291, RFC 4193)
		{name: "IPv6 loopback", host: "::1", want: true},
		{name: "bracketed IPv6 loopback", host: "[::1]", want: true},
		{name: "IPv6 unique-local fc00", host: "fc00::1", want: true},
		{name: "bracketed IPv6 unique-local fc00", host: "[fc00::1]", want: true},
		{name: "IPv6 unique-local fd00", host: "fd12:3456::1", want: true},
		{name: "IPv6 link-local fe80", host: "fe80::1", want: true},
		{name: "bracketed IPv6 link-local with encoded zone", host: "[fe80::1%25eth0]", want: true},
		// Public
		{name: "public IPv4", host: "8.8.8.8", want: false},
		{name: "public domain", host: "example.com", want: false},
		{name: "172.32.x.x is public", host: "172.32.0.1", want: false},
		{name: "192.167.x.x is public", host: "192.167.1.1", want: false},
		{name: "IPv6 global unicast", host: "2001:4860:4860::8888", want: false},
		// With port
		{name: "localhost with port", host: "localhost:8080", want: true},
		{name: "10.0.0.1 with port", host: "10.0.0.1:9090", want: true},
		{name: "bracketed IPv6 loopback with port", host: "[::1]:8080", want: true},
		{name: "public with port", host: "example.com:443", want: false},
		{name: "IPv6 link-local with raw zone id", host: "fe80::1%eth0", want: true},
		{name: "bracketed IPv6 with raw zone id and port", host: "[fe80::1%eth0]:8080", want: true},
		{name: "IPv4-mapped IPv6 loopback", host: "::ffff:127.0.0.1", want: true},
		{name: "bracketed IPv4-mapped IPv6 private with port", host: "[::ffff:10.0.0.1]:8080", want: true},
		{name: "IPv4-mapped IPv6 public", host: "::ffff:8.8.8.8", want: false},
		{name: "non-RFC suffix with port", host: "printer.local:8080", want: false},
		// Additional IPv4 private/reserved RFC ranges (RFC 1122, 5737, 6598, 6890, 8190)
		{name: "0.0.0.0/8 current network", host: "0.0.0.1", want: true},
		{name: "100.64.0.0/10 CGNAT start", host: "100.64.0.1", want: true},
		{name: "100.127.255.255 CGNAT end", host: "100.127.255.255", want: true},
		{name: "169.254.0.0/16 link-local", host: "169.254.1.1", want: true},
		{name: "192.0.0.0/24 IETF", host: "192.0.0.1", want: true},
		{name: "192.0.2.0/24 TEST-NET-1", host: "192.0.2.1", want: true},
		{name: "192.88.99.0/24 relay anycast", host: "192.88.99.1", want: true},
		{name: "198.18.0.0/15 benchmarking start", host: "198.18.0.1", want: true},
		{name: "198.19.255.255 benchmarking end", host: "198.19.255.255", want: true},
		{name: "198.51.100.0/24 TEST-NET-2", host: "198.51.100.1", want: true},
		{name: "203.0.113.0/24 TEST-NET-3", host: "203.0.113.1", want: true},
		{name: "224.0.0.0/4 multicast start", host: "224.0.0.1", want: true},
		{name: "239.255.255.255 multicast end", host: "239.255.255.255", want: true},
		{name: "255.255.255.255/32 limited broadcast", host: "255.255.255.255", want: true},
		{name: "172.15.x.x is public", host: "172.15.0.1", want: false},
		{name: "1.1.1.1 is public", host: "1.1.1.1", want: false},
		{name: "192.0.1.1 is public", host: "192.0.1.1", want: false},
		{name: "192.0.3.1 is public", host: "192.0.3.1", want: false},
		{name: "192.88.98.1 is public", host: "192.88.98.1", want: false},
		{name: "192.88.100.1 is public", host: "192.88.100.1", want: false},
		// Additional IPv6 ranges
		{name: "IPv6 link-local fe81", host: "fe81::1", want: true},
		{name: "IPv6 unspecified ::", host: "::", want: true},
		{name: "IPv6 multicast ff02::1", host: "ff02::1", want: true},
		{name: "IPv6 multicast ff00::", host: "ff00::", want: true},
		{name: "IPv6 global 2607::", host: "2607:f8b0::1", want: false},
		// IPv6 zone ID / .localhost spoofing edge cases (ADR-003)
		{name: "public IPv6 with zone ending in .localhost", host: "2001:db8::1%eth0.localhost", want: false},
		{
			name: "bracketed public IPv6 with encoded zone ending in .localhost",
			host: "[2001:db8::1%25eth0.localhost]",
			want: false,
		},
		{
			name: "bracketed public IPv6 with encoded zone ending in .localhost and port",
			host: "[2001:db8::1%25eth0.localhost]:8080",
			want: false,
		},
		{name: "public IPv6 documentation address", host: "2001:db8::1", want: false},
		{name: "bracketed public IPv6 documentation address", host: "[2001:db8::1]", want: false},
		{name: "link-local IPv6 with zone ending in .localhost", host: "fe80::1%eth0.localhost", want: true},
		{
			name: "bracketed link-local IPv6 with encoded zone ending in .localhost",
			host: "[fe80::1%25eth0.localhost]",
			want: true,
		},
		{name: "loopback IPv6 with zone id", host: "::1%lo0", want: true},
		{name: "bracketed loopback IPv6 with encoded zone id", host: "[::1%25lo0]", want: true},
		{name: "invalid host with zone ending in .localhost", host: "not-an-ip%eth0.localhost", want: false},
		{name: "localhost with zone ending in .localhost", host: "localhost%eth0.localhost", want: false},
		{name: "IPv4 with zone ending in .localhost", host: "127.0.0.1%eth0.localhost", want: false},
		{
			name: "IPv4-mapped IPv6 loopback with zone ending in .localhost",
			host: "::ffff:127.0.0.1%eth0.localhost",
			want: true,
		},
		{
			name: "IPv4-mapped IPv6 public with zone ending in .localhost",
			host: "::ffff:8.8.8.8%eth0.localhost",
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := isPrivateHost(tt.host); got != tt.want {
				t.Fatalf("isPrivateHost(%q) = %v, want %v", tt.host, got, tt.want)
			}
		})
	}
}

func TestNewSearXNGSearcher_HTTPWarningZoneID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		rawURL   string
		wantWarn bool
	}{
		{
			name:     "public IPv6 with zone ending in .localhost warns",
			rawURL:   "http://[2001:db8::1%25eth0.localhost]",
			wantWarn: true,
		},
		{
			name:     "public IPv6 without zone warns",
			rawURL:   "http://[2001:db8::1]",
			wantWarn: true,
		},
		{
			name:     "link-local IPv6 with zone ending in .localhost does not warn",
			rawURL:   "http://[fe80::1%25eth0.localhost]",
			wantWarn: false,
		},
		{
			name:     "loopback IPv6 with zone does not warn",
			rawURL:   "http://[::1%25lo0]",
			wantWarn: false,
		},
		{
			name:     "localhost does not warn",
			rawURL:   "http://localhost:8080",
			wantWarn: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer

			logger := slog.New(slog.NewTextHandler(&buf, nil))

			searcher, err := NewSearXNGSearcher(&Config{
				SearXNGURL: tt.rawURL,
				Logger:     logger,
			}, false)
			if err != nil {
				t.Fatalf("NewSearXNGSearcher(%q) error = %v, want nil", tt.rawURL, err)
			}

			t.Cleanup(func() {
				closeErr := searcher.Close()
				if closeErr != nil {
					t.Errorf("searcher.Close() error = %v", closeErr)
				}
			})

			gotWarn := strings.Contains(buf.String(), "Using HTTP for non-private host")
			if gotWarn != tt.wantWarn {
				t.Fatalf("HTTP warning for %q = %v, want %v (logs: %q)", tt.rawURL, gotWarn, tt.wantWarn, buf.String())
			}
		})
	}
}

// --- enforceSearchRedirectPolicy tests ---

//nolint:gocognit,gocyclo // table-driven test covers redirect host, scheme, port, and method policy
func TestEnforceSearchRedirectPolicy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		reqMethod     string
		reqURL        string
		viaMethod     string
		viaURL        string
		viaCount      int
		rawReqURL     *url.URL
		rawViaURL     *url.URL
		wantErr       error
		wantErrSubstr string
	}{
		{
			name: "same host", reqURL: "https://search.example.com/search?q=test",
			viaURL: "https://search.example.com/search",
		},
		{
			name: "block different host", reqURL: "https://evil.com/phishing",
			viaURL: "https://search.example.com/search", wantErrSubstr: "redirect to different host blocked",
		},
		{
			name: "block too many redirects", reqURL: "https://search.example.com/result",
			viaURL: "https://search.example.com/step", viaCount: 10, wantErr: errTooManyRedirects,
		},
		{name: "no via requests passes", reqURL: "https://search.example.com/search?q=test"},
		{
			name: "allow case-variant host", reqURL: "https://search.Example.com/result",
			viaURL: "https://search.example.com/search",
		},
		{
			name: "allow case-variant host with port", reqURL: "https://Search.Example.COM:8443/result",
			viaURL: "https://search.example.com:8443/search",
		},
		{
			name: "block https to http downgrade", reqURL: "http://search.example.com/result",
			viaURL: "https://search.example.com/search", wantErr: errRedirectSchemeDowngrade,
			wantErrSubstr: "https -> http",
		},
		{
			name: "block case-variant scheme downgrade", reqURL: "HTTP://search.example.com/result",
			viaURL: "HTTPS://search.example.com/search", wantErr: errRedirectSchemeDowngrade,
		},
		{
			name: "block scheme downgrade with port", reqURL: "http://search.example.com:8443/result",
			viaURL: "https://search.example.com:8443/search", wantErr: errRedirectSchemeDowngrade,
		},
		{
			name: "allow http to https upgrade", reqURL: "https://search.example.com/result",
			viaURL: "http://search.example.com/search",
		},
		{
			name: "allow http to http same host", reqURL: "http://search.example.com/result",
			viaURL: "http://search.example.com/search",
		},
		{
			name: "allow https to https same host", reqURL: "https://search.example.com/result",
			viaURL: "https://search.example.com/search",
		},
		// Default port stripping (issue #242)
		{
			name: "allow :443 to no-port", reqURL: "https://search.example.com/result",
			viaURL: "https://search.example.com:443/search",
		},
		{
			name: "allow no-port to :443", reqURL: "https://search.example.com:443/result",
			viaURL: "https://search.example.com/search",
		},
		{
			name: "allow :80 to no-port", reqURL: "http://search.example.com/result",
			viaURL: "http://search.example.com:80/search",
		},
		{
			name: "allow no-port to :80", reqURL: "http://search.example.com:80/result",
			viaURL: "http://search.example.com/search",
		},
		{
			name:      "allow uppercase HTTPS :443 to no-port",
			rawReqURL: &url.URL{Scheme: "HTTPS", Host: "search.example.com", Path: "/result"},
			rawViaURL: &url.URL{Scheme: "HTTPS", Host: "search.example.com:443", Path: "/search"},
		},
		{
			name:      "allow uppercase HTTP :80 to no-port",
			rawReqURL: &url.URL{Scheme: "HTTP", Host: "search.example.com", Path: "/result"},
			rawViaURL: &url.URL{Scheme: "HTTP", Host: "search.example.com:80", Path: "/search"},
		},
		{
			name: "block non-default port mismatch", reqURL: "https://search.example.com/result",
			viaURL: "https://search.example.com:8080/search", wantErrSubstr: "redirect to different host blocked",
		},
		{
			name: "allow IPv6 :443 to no-port", reqURL: "https://[::1]/search",
			viaURL: "https://[::1]:443/search",
		},
		{
			name: "allow IPv6 no-port to :443", reqURL: "https://[::1]:443/search",
			viaURL: "https://[::1]/search",
		},
		{
			name: "block IPv6 cross-host redirect", reqURL: "https://[::2]/search",
			viaURL: "https://[::1]:443/search", wantErrSubstr: "redirect to different host blocked",
		},
		// Method preservation
		{
			name: "block POST to GET redirect", reqMethod: http.MethodGet,
			reqURL: "https://search.example.com/result", viaMethod: http.MethodPost,
			viaURL: "https://search.example.com/search", wantErr: errRedirectMethodChanged,
			wantErrSubstr: "POST -> GET",
		},
		{
			name: "allow POST to POST redirect", reqMethod: http.MethodPost,
			reqURL: "https://search.example.com/result", viaMethod: http.MethodPost,
			viaURL: "https://search.example.com/search",
		},
		{
			name: "allow GET to GET redirect", reqMethod: http.MethodGet,
			reqURL: "https://search.example.com/result", viaMethod: http.MethodGet,
			viaURL: "https://search.example.com/search",
		},
		{
			name: "allow unset via method", reqMethod: http.MethodGet,
			reqURL: "https://search.example.com/result", viaURL: "https://search.example.com/search",
		},
		{
			name: "scheme downgrade checked before method change", reqMethod: http.MethodGet,
			reqURL: "http://search.example.com/result", viaMethod: http.MethodPost,
			viaURL: "https://search.example.com/search", wantErr: errRedirectSchemeDowngrade,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reqURL := tt.rawReqURL
			if reqURL == nil {
				reqURL = mustParseURL(t, tt.reqURL)
			}

			req := &http.Request{Method: tt.reqMethod, URL: reqURL}

			var via []*http.Request

			if tt.viaURL != "" || tt.rawViaURL != nil {
				viaURL := tt.rawViaURL
				if viaURL == nil {
					viaURL = mustParseURL(t, tt.viaURL)
				}

				count := max(tt.viaCount, 1)
				via = make([]*http.Request, count)

				for i := range via {
					via[i] = &http.Request{Method: tt.viaMethod, URL: viaURL}
				}
			}

			err := enforceSearchRedirectPolicy(req, via)
			if tt.wantErr == nil && tt.wantErrSubstr == "" {
				if err != nil {
					t.Fatalf("enforceSearchRedirectPolicy() = %v, want nil", err)
				}

				return
			}

			if err == nil {
				t.Fatalf("enforceSearchRedirectPolicy() = nil, want error (%v / %q)", tt.wantErr, tt.wantErrSubstr)
			}

			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}

			if tt.wantErrSubstr != "" && !strings.Contains(err.Error(), tt.wantErrSubstr) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tt.wantErrSubstr)
			}
		})
	}
}

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()

	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("url.Parse(%q) = %v", raw, err)
	}

	return parsed
}

// --- closeResponseBody tests ---

func TestCloseResponseBody(t *testing.T) {
	t.Parallel()

	t.Run("nil response", func(t *testing.T) {
		t.Parallel()
		// Should not panic
		closeResponseBody(nil, slog.Default())
	})

	t.Run("nil body", func(t *testing.T) {
		t.Parallel()

		resp := &http.Response{Body: nil}
		// Should not panic
		closeResponseBody(resp, slog.Default())
	})

	t.Run("closes body", func(t *testing.T) {
		t.Parallel()

		closeCalled := false
		body := &closeTrackingReader{
			Reader: strings.NewReader("hello"),
			onClose: func() {
				closeCalled = true
			},
		}
		resp := &http.Response{Body: body}
		closeResponseBody(resp, slog.Default())

		if !closeCalled {
			t.Fatal("closeResponseBody() did not close the response body")
		}
	})
}

// closeTrackingReader wraps a reader and calls onClose when closed.
type closeTrackingReader struct {
	Reader  *strings.Reader
	onClose func()
}

func (r *closeTrackingReader) Read(p []byte) (int, error) {
	return r.Reader.Read(p)
}

func (r *closeTrackingReader) Close() error {
	r.onClose()

	return nil
}

// --- newHTTPClient tests ---

func TestNewHTTPClient(t *testing.T) {
	t.Parallel()

	timeout := 5 * time.Second
	client := newHTTPClient(timeout)

	if client.Timeout != timeout {
		t.Fatalf("Timeout = %v, want %v", client.Timeout, timeout)
	}

	if client.CheckRedirect == nil {
		t.Fatal("CheckRedirect = nil, want enforceSearchRedirectPolicy")
	}

	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatal("Transport is not *http.Transport")
	}

	if transport.MaxIdleConns != transportMaxIdleConns {
		t.Fatalf("MaxIdleConns = %d, want %d", transport.MaxIdleConns, transportMaxIdleConns)
	}

	if transport.MaxIdleConnsPerHost != transportMaxIdleConnsPerHost {
		t.Fatalf("MaxIdleConnsPerHost = %d, want %d", transport.MaxIdleConnsPerHost, transportMaxIdleConnsPerHost)
	}

	if transport.TLSHandshakeTimeout != transportTLSHandshakeTimeout {
		t.Fatalf("TLSHandshakeTimeout = %v, want %v", transport.TLSHandshakeTimeout, transportTLSHandshakeTimeout)
	}

	if transport.IdleConnTimeout != transportIdleConnTimeout {
		t.Fatalf("IdleConnTimeout = %v, want %v", transport.IdleConnTimeout, transportIdleConnTimeout)
	}
}

// errFakeTransport is a sentinel error used by TestNewHTTPClient_DefaultTransportFallback
// to satisfy the err113 linter (no dynamic errors in tests).
var errFakeTransport = errors.New("not a real transport")

// TestNewHTTPClient_DefaultTransportFallback verifies that newHTTPClient works
// even when http.DefaultTransport has been replaced with a non-*http.Transport
// implementation. The fallback path constructs a transport from scratch.
//
//nolint:paralleltest // mutates the process-global http.DefaultTransport; cannot run in parallel
func TestNewHTTPClient_DefaultTransportFallback(t *testing.T) {
	// This test modifies http.DefaultTransport — a package-level global —
	// so it cannot use t.Parallel().

	// Replace DefaultTransport with a non-*http.Transport implementation.
	orig := http.DefaultTransport

	http.DefaultTransport = testhelper.RoundTripperFunc(func(_ *http.Request) (*http.Response, error) {
		return nil, errFakeTransport
	})
	defer func() { http.DefaultTransport = orig }()

	client := newHTTPClient(5 * time.Second)

	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatal("Transport is not *http.Transport (fallback should construct one)")
	}

	if transport.MaxIdleConnsPerHost != transportMaxIdleConnsPerHost {
		t.Fatalf("MaxIdleConnsPerHost = %d, want %d", transport.MaxIdleConnsPerHost, transportMaxIdleConnsPerHost)
	}

	if transport.Proxy == nil {
		t.Fatal("Transport.Proxy is nil (fallback should set ProxyFromEnvironment)")
	}
}

func TestNewHTTPClient_ProxyFromEnvironment(t *testing.T) {
	t.Parallel()

	client := newHTTPClient(DefaultTimeout)

	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatal("Transport is not *http.Transport")
	}

	if transport.Proxy == nil {
		t.Fatal("Transport.Proxy is nil, want http.ProxyFromEnvironment")
	}

	// Verify the proxy function returns nil for localhost and loopback
	// addresses. These are guaranteed by ProxyFromEnvironment's useProxy
	// regardless of proxy env var state.
	tests := []struct {
		name string
		url  string
	}{
		{name: "localhost", url: "http://localhost:8080/search"},
		{name: "loopback IPv4", url: "http://127.0.0.1:8080/search"},
		{name: "loopback IPv6", url: "http://[::1]:8080/search"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := &http.Request{
				Method: http.MethodGet,
				URL:    mustParseURL(t, tt.url),
			}

			proxyURL, err := transport.Proxy(req)
			if err != nil {
				t.Fatalf("Proxy(%q) returned error: %v", tt.url, err)
			}

			if proxyURL != nil {
				t.Fatalf("Proxy(%q) = %v, want nil (loopback bypass)", tt.url, proxyURL)
			}
		})
	}
}

// proxySubprocessEnv is the sentinel env var that indicates the test is running
// inside a subprocess with proxy env vars pre-configured. Using a subprocess
// isolates the test from http.ProxyFromEnvironment's global sync.Once cache.
const proxySubprocessEnv = "_SEARXNG_MCP_TEST_PROXY"

// proxySubprocessCmd returns an exec.Cmd that re-runs the named test function
// in a subprocess. It uses t.Context() for cancellation (with a 30s timeout)
// and filters out proxy-related environment variables from the parent process
// so the child starts with a clean proxy environment.
func proxySubprocessCmd(t *testing.T, testName string, extraEnv ...string) *exec.Cmd {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)

	// Filter out proxy-related env vars from the parent to avoid
	// interference (e.g. NO_PROXY=* from the test runner's shell).
	env := make([]string, 0, len(os.Environ())+len(extraEnv))

	for _, e := range os.Environ() {
		key, _, _ := strings.Cut(e, "=")

		switch strings.ToLower(key) {
		case "http_proxy", "https_proxy", "no_proxy", "all_proxy":
			continue
		}

		env = append(env, e)
	}

	env = append(env, extraEnv...)

	//nolint:gosec // G204: test binary path is controlled by the test runner
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run", "^"+testName+"$")
	cmd.Env = env

	return cmd
}

// TestNewHTTPClient_ProxyEnvHonored verifies that setting HTTP_PROXY makes the
// transport return the configured proxy URL for non-loopback requests.
//
// The test re-executes itself in a subprocess with HTTP_PROXY set, because
// http.ProxyFromEnvironment caches its configuration on first call via a
// global sync.Once that cannot be reset from outside net/http.
func TestNewHTTPClient_ProxyEnvHonored(t *testing.T) {
	t.Parallel()

	if os.Getenv(proxySubprocessEnv) == "" {
		cmd := proxySubprocessCmd(t, "TestNewHTTPClient_ProxyEnvHonored",
			proxySubprocessEnv+"=1",
			"HTTP_PROXY=http://test-proxy:8080",
			"HTTPS_PROXY=http://test-proxy:8080",
		)

		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("subprocess test failed: %v\n%s", err, out)
		}

		return
	}

	// Child process: HTTP_PROXY is set and the sync.Once cache is fresh.
	client := newHTTPClient(DefaultTimeout)

	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatal("Transport is not *http.Transport")
	}

	req := &http.Request{
		Method: http.MethodGet,
		URL:    mustParseURL(t, "http://example.com/search"),
	}

	proxyURL, err := transport.Proxy(req)
	if err != nil {
		t.Fatalf("Proxy(req) returned error: %v", err)
	}

	if proxyURL == nil {
		t.Fatal("Proxy(req) = nil, want http://test-proxy:8080")
	}

	if proxyURL.String() != "http://test-proxy:8080" {
		t.Fatalf("Proxy(req) = %q, want http://test-proxy:8080", proxyURL.String())
	}

	// Also verify the HTTPS request uses the same proxy.
	req2 := &http.Request{
		Method: http.MethodGet,
		URL:    mustParseURL(t, "https://example.com/search"),
	}

	proxyURL2, err := transport.Proxy(req2)
	if err != nil {
		t.Fatalf("Proxy(req) for HTTPS returned error: %v", err)
	}

	if proxyURL2 == nil {
		t.Fatal("Proxy(req) for HTTPS = nil, want http://test-proxy:8080")
	}

	if proxyURL2.String() != "http://test-proxy:8080" {
		t.Fatalf("Proxy(req) for HTTPS = %q, want http://test-proxy:8080", proxyURL2.String())
	}
}

// TestNewHTTPClient_NoProxyBypass verifies that NO_PROXY bypasses the proxy
// for matching destinations.
//
// The test re-executes itself in a subprocess with HTTP_PROXY and NO_PROXY
// set, for the same sync.Once isolation reason as ProxyEnvHonored.
func TestNewHTTPClient_NoProxyBypass(t *testing.T) {
	t.Parallel()

	if os.Getenv(proxySubprocessEnv) == "" {
		cmd := proxySubprocessCmd(t, "TestNewHTTPClient_NoProxyBypass",
			proxySubprocessEnv+"=1",
			"HTTP_PROXY=http://test-proxy:8080",
			"HTTPS_PROXY=http://test-proxy:8080",
			"NO_PROXY=example.com",
		)

		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("subprocess test failed: %v\n%s", err, out)
		}

		return
	}

	// Child process: HTTP_PROXY and NO_PROXY are set.
	client := newHTTPClient(DefaultTimeout)

	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatal("Transport is not *http.Transport")
	}

	// Matching NO_PROXY — should bypass proxy.
	req := &http.Request{
		Method: http.MethodGet,
		URL:    mustParseURL(t, "http://example.com/search"),
	}

	proxyURL, err := transport.Proxy(req)
	if err != nil {
		t.Fatalf("Proxy(req) for NO_PROXY match returned error: %v", err)
	}

	if proxyURL != nil {
		t.Fatalf("Proxy(req) for NO_PROXY match = %v, want nil", proxyURL)
	}

	// Non-matching host — should use proxy.
	req2 := &http.Request{
		Method: http.MethodGet,
		URL:    mustParseURL(t, "http://other.com/search"),
	}

	proxyURL2, err := transport.Proxy(req2)
	if err != nil {
		t.Fatalf("Proxy(req) for non-matching host returned error: %v", err)
	}

	if proxyURL2 == nil {
		t.Fatal("Proxy(req) for non-matching host = nil, want http://test-proxy:8080")
	}

	if proxyURL2.String() != "http://test-proxy:8080" {
		t.Fatalf("Proxy(req) for non-matching host = %q, want http://test-proxy:8080", proxyURL2.String())
	}
}

// TestNewHTTPClient_ProxyServerRouting verifies that when a Proxy function is
// configured on the transport, requests are actually routed through the proxy
// server rather than going direct.
func TestNewHTTPClient_ProxyServerRouting(t *testing.T) {
	t.Parallel()

	proxyCalled := make(chan struct{}, 1)

	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		proxyCalled <- struct{}{}

		w.WriteHeader(http.StatusOK)
	}))
	defer proxy.Close()

	proxyURL, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatalf("url.Parse(%q) = %v", proxy.URL, err)
	}

	client := newHTTPClient(5 * time.Second)

	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatal("Transport is not *http.Transport")
	}

	// Replace the proxy function with one that always points to our test proxy.
	// The target is a non-loopback address so the transport routes through
	// the proxy rather than going direct.
	transport.Proxy = http.ProxyURL(proxyURL)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://198.51.100.1/search", http.NoBody)
	if err != nil {
		t.Fatalf("NewRequestWithContext failed: %v", err)
	}

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Request failed: %v", err)
	}

	//nolint:errcheck,gosec // drain + close for keep-alive; error is intentionally discarded
	resp.Body.Close()

	select {
	case <-proxyCalled:
		// Proxy was used — success.
	default:
		t.Fatal("Request was not routed through the proxy server")
	}
}

// --- buildSearchHTTPClient ownership tests ---

func TestBuildSearchHTTPClient_TransportOwnership(t *testing.T) {
	t.Parallel()

	t.Run("default client owns transport", func(t *testing.T) {
		t.Parallel()

		cfg := (&Config{SearXNGURL: "https://search.example.com"}).Normalize()

		client, ownsTransport := buildSearchHTTPClient(cfg)
		if !ownsTransport {
			t.Fatal("ownsTransport = false, want true when Config.HTTPClient is nil")
		}

		if client.Timeout != DefaultTimeout {
			t.Fatalf("Timeout = %v, want %v", client.Timeout, DefaultTimeout)
		}

		transport, ok := client.Transport.(*http.Transport)
		if !ok {
			t.Fatal("Transport is not *http.Transport")
		}

		if transport.TLSHandshakeTimeout != transportTLSHandshakeTimeout {
			t.Fatalf("TLSHandshakeTimeout = %v, want %v", transport.TLSHandshakeTimeout, transportTLSHandshakeTimeout)
		}
	})

	t.Run("custom client does not own transport and preserves CheckRedirect", func(t *testing.T) {
		t.Parallel()

		customRedirectCalled := false
		customTransport := &http.Transport{}
		customClient := &http.Client{
			Timeout:   15 * time.Second,
			Transport: customTransport,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				customRedirectCalled = true

				return nil
			},
		}

		searcher, err := NewSearXNGSearcher(&Config{
			SearXNGURL: "https://search.example.com",
			HTTPClient: customClient,
		}, false)
		if err != nil {
			t.Fatalf("NewSearXNGSearcher() error = %v", err)
		}

		if searcher.ownsTransport {
			t.Fatal("ownsTransport = true, want false for caller-provided HTTPClient")
		}

		if searcher.client.Transport != customTransport {
			t.Fatal("searcher.client.Transport does not match caller-provided transport")
		}

		// Same-host redirect passes enforceSearchRedirectPolicy and delegates to original CheckRedirect.
		sameHostReq := &http.Request{URL: mustParseURL(t, "https://search.example.com/result")}
		via := []*http.Request{{URL: mustParseURL(t, "https://search.example.com/search")}}

		err = searcher.client.CheckRedirect(sameHostReq, via)
		if err != nil {
			t.Fatalf("CheckRedirect(same host) error = %v, want nil", err)
		}

		if !customRedirectCalled {
			t.Fatal("caller-provided CheckRedirect was not invoked after policy check passed")
		}

		err = searcher.Close()
		if err != nil {
			t.Fatalf("Close() error = %v, want nil", err)
		}
	})
}
