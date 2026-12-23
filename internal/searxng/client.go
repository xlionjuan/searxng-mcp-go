package searxng

import (
	"io"
	"log/slog"
	"net"
	"net/http"
	"time"
)

const (
	transportDialTimeout           = 10 * time.Second
	transportKeepAlive             = 30 * time.Second
	transportTLSHandshakeTimeout   = 10 * time.Second
	transportResponseHeaderTimeout = 30 * time.Second
	transportIdleConnTimeout       = 90 * time.Second
	transportMaxIdleConns          = 100
	transportMaxIdleConnsPerHost   = 10
)

func newHTTPClient(timeout time.Duration) *http.Client {
	// Clone DefaultTransport to inherit ForceAttemptHTTP2, ProxyFromEnvironment,
	// and other standard settings, then override project-specific fields.
	var transport *http.Transport
	if defaultTransport, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = defaultTransport.Clone()
	} else {
		// Fallback: construct from scratch if DefaultTransport was replaced
		// with a non-*http.Transport implementation.
		transport = &http.Transport{
			Proxy: http.ProxyFromEnvironment,
		}
	}

	transport.DialContext = (&net.Dialer{
		Timeout:   transportDialTimeout,
		KeepAlive: transportKeepAlive,
	}).DialContext
	transport.TLSHandshakeTimeout = transportTLSHandshakeTimeout
	transport.ResponseHeaderTimeout = transportResponseHeaderTimeout
	transport.IdleConnTimeout = transportIdleConnTimeout
	transport.MaxIdleConns = transportMaxIdleConns
	transport.MaxIdleConnsPerHost = transportMaxIdleConnsPerHost

	return &http.Client{
		Timeout:       timeout,
		Transport:     transport,
		CheckRedirect: enforceSearchRedirectPolicy,
	}
}

func closeResponseBody(resp *http.Response, logger *slog.Logger) {
	if resp == nil || resp.Body == nil {
		return
	}

	// Drain any unread data before closing to allow HTTP keep-alive
	// connection reuse. When readBodyWithLimit truncates at
	// MaxResponseBodySize, the unconsumed tail prevents the Go HTTP
	// transport from recycling the connection. A LimitReader bounds
	// the drain to defend against a slow or malicious server.
	//nolint:errcheck // drain is intentionally discarded for keep-alive
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, int64(MaxResponseBodySize)))

	err := resp.Body.Close()
	if err != nil {
		logger.Debug("failed to close response body", "error", err)
	}
}
