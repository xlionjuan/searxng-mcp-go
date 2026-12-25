package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"searxng-mcp-go/internal/searxng"
	"searxng-mcp-go/internal/testhelper"
)

func TestSearch_DNSFailure(t *testing.T) {
	t.Parallel()

	client := &http.Client{
		Transport: testhelper.RoundTripperFunc(func(*http.Request) (*http.Response, error) {
			return nil, &net.DNSError{
				Err:        "no such host",
				Name:       "nonexistent.invalid-domain.test",
				IsNotFound: true,
			}
		}),
	}

	cfg := &searxng.Config{SearXNGURL: "http://example.com", Timeout: 5 * time.Second, HTTPClient: client}

	_, err := testPerformSearch(t.Context(), t, cfg, &searxng.SearchArgs{Query: "test"})
	if err == nil {
		t.Fatal("expected DNS failure error, got nil")
	}

	searxngErr, ok := errors.AsType[*searxng.SearXNGError](err)
	if !ok {
		t.Fatalf("expected *searxng.SearXNGError, got %T: %v", err, err)
	}

	if searxngErr.UnderlyingErr == nil {
		t.Error("SearXNGError.UnderlyingErr is nil for DNS failure")
	}

	if !strings.Contains(err.Error(), "failed to execute search request") {
		t.Errorf("error %q missing 'failed to execute search request'", err.Error())
	}
}

func TestSearch_ConnectionRefused(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	server.Close()

	cfg := &searxng.Config{SearXNGURL: server.URL, Timeout: 5 * time.Second}

	_, err := testPerformSearch(t.Context(), t, cfg, &searxng.SearchArgs{Query: "test"})
	if err == nil {
		t.Fatal("expected connection refused error, got nil")
	}

	searxngErr, ok := errors.AsType[*searxng.SearXNGError](err)
	if !ok {
		t.Fatalf("expected *searxng.SearXNGError, got %T: %v", err, err)
	}

	if searxngErr.UnderlyingErr == nil {
		t.Error("SearXNGError.UnderlyingErr is nil")
	}

	if !strings.Contains(err.Error(), "failed to execute search request") {
		t.Errorf("error %q missing 'failed to execute search request'", err.Error())
	}
}

func TestSearch_MalformedJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body []byte
	}{
		{name: "empty response"},
		{name: "truncated JSON", body: []byte(`{"results": [{"title": "test",`)},
		{name: "wrong JSON type", body: []byte(`{"results": "not an array", "number_of_results": "not a number"}`)},
		{name: "trailing garbage", body: []byte(`{"results":[],"number_of_results":0,"query":"test"}TRAILING GARBAGE`)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := newJSONRawTestServer(t, tt.body)
			defer server.Close()

			cfg := &searxng.Config{SearXNGURL: server.URL, Timeout: 30 * time.Second}

			_, err := testPerformSearch(t.Context(), t, cfg, &searxng.SearchArgs{Query: "test"})
			if err == nil || !strings.Contains(err.Error(), "failed to parse JSON response") {
				t.Fatalf("expected JSON parse error, got: %v", err)
			}
		})
	}
}

func TestSearch_EmptyJSONObject(t *testing.T) {
	t.Parallel()

	server := newJSONRawTestServer(t, []byte("{}"))
	defer server.Close()

	cfg := &searxng.Config{SearXNGURL: server.URL, Timeout: 30 * time.Second}

	_, err := testPerformSearch(t.Context(), t, cfg, &searxng.SearchArgs{Query: "test"})
	if err == nil || !strings.Contains(err.Error(), "empty results") {
		t.Fatalf("expected empty-results error, got: %v", err)
	}
}

func TestSearch_UnexpectedContentType(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("plain text response")) //nolint:errcheck // test fixture write best-effort
	}))
	defer server.Close()

	cfg := &searxng.Config{SearXNGURL: server.URL, Timeout: 30 * time.Second}

	_, err := testPerformSearch(t.Context(), t, cfg, &searxng.SearchArgs{Query: "test"})
	if err == nil {
		t.Fatal("expected error for unexpected content type, got nil")
	}

	searxngErr, ok := errors.AsType[*searxng.SearXNGError](err)
	if !ok {
		t.Fatalf("expected *searxng.SearXNGError, got %T: %v", err, err)
	}

	if searxngErr.StatusCode != http.StatusOK || searxngErr.RespContentType != "text/plain" {
		t.Fatalf("unexpected SearXNGError metadata: status=%d content-type=%q",
			searxngErr.StatusCode, searxngErr.RespContentType)
	}

	want := "searxng error (status 200) - content-type text/plain: unexpected content type: expected application/json"
	if err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
}

func TestSearch_HTMLResponseError(t *testing.T) {
	t.Parallel()

	const wantMsg = "searxng returned html instead of json - json output may not be enabled on the server"

	tests := []struct {
		name        string
		contentType string
		body        string
		checkEmpty  bool
	}{
		{name: "empty HTML body", contentType: "text/html", checkEmpty: true},
		{
			name:        "HTML content-type header",
			contentType: "text/html",
			body:        "<!DOCTYPE html><html><head><title>Search</title></head><body>JSON output not enabled</body></html>",
		},
		{
			name:        "body starts with DOCTYPE",
			contentType: "text/html; charset=utf-8",
			body:        "<!DOCTYPE html><html><body>Please enable JSON output</body></html>",
		},
		{
			name:        "body starts with html tag",
			contentType: "application/octet-stream",
			body:        "<html><body>JSON output not enabled on this instance</body></html>",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tt.contentType)
				w.WriteHeader(http.StatusOK)

				if tt.body != "" {
					_, _ = w.Write([]byte(tt.body)) //nolint:errcheck // test fixture write best-effort
				}
			}))
			defer server.Close()

			cfg := &searxng.Config{SearXNGURL: server.URL, Timeout: 30 * time.Second}

			_, err := testPerformSearch(t.Context(), t, cfg, &searxng.SearchArgs{Query: "test"})
			if err == nil {
				t.Fatal("expected HTMLResponseError, got nil")
			}

			htmlErr, ok := errors.AsType[*searxng.HTMLResponseError](err)
			if !ok {
				t.Fatalf("expected *HTMLResponseError, got %T: %v", err, err)
			}

			if tt.checkEmpty && htmlErr.Body != "" {
				t.Fatalf("Body = %q, want empty string", htmlErr.Body)
			}

			if err.Error() != wantMsg {
				t.Fatalf("error = %q, want static message %q", err.Error(), wantMsg)
			}
		})
	}
}

//nolint:gocognit // table-driven test covers oversized error and success body assertions
func TestSearch_UnsupportedBodySizes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		statusLine  string
		contentType string
		body        string
		wantStatus  int
		wantSubstr  string
		wantPrefix  string
	}{
		{
			name:        "oversized error body",
			statusLine:  "500 Internal Server Error",
			contentType: "text/plain",
			body:        strings.Repeat("e", searxng.MaxErrorBodySize+1),
			wantStatus:  http.StatusInternalServerError,
			wantPrefix:  "eee",
		},
		{
			name:        "oversized success body",
			statusLine:  "200 OK",
			contentType: "application/json",
			body: `{"query":"test","number_of_results":1,"results":[{"title":"Result",` +
				`"url":"https://example.com","content":"` +
				strings.Repeat("s", searxng.MaxResponseBodySize+1) +
				`","engine":"google"}],"suggestions":[]}`,
			wantSubstr: "response body exceeded maximum size limit",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			header := fmt.Sprintf(
				"HTTP/1.1 %s\r\nContent-Type: %s\r\nContent-Length: %d\r\n\r\n",
				tt.statusLine, tt.contentType, len(tt.body),
			)

			server := newRawHTTPServer(t, header, tt.body)
			defer server.Close()

			cfg := &searxng.Config{SearXNGURL: server.URL, Timeout: 30 * time.Second}

			_, err := testPerformSearch(t.Context(), t, cfg, &searxng.SearchArgs{Query: "test"})
			if err == nil {
				t.Fatal("expected error, got nil")
			}

			searxngErr, ok := errors.AsType[*searxng.SearXNGError](err)
			if !ok {
				t.Fatalf("expected *SearXNGError, got %T", err)
			}

			if tt.wantStatus != 0 && searxngErr.StatusCode != tt.wantStatus {
				t.Fatalf("StatusCode = %d, want %d", searxngErr.StatusCode, tt.wantStatus)
			}

			if tt.wantSubstr != "" && !strings.Contains(err.Error(), tt.wantSubstr) {
				t.Fatalf("error %q missing %q", err.Error(), tt.wantSubstr)
			}

			if len(searxngErr.ResponseBody) != searxng.MaxErrorDisplayBytes {
				t.Fatalf("ResponseBody length = %d, want %d", len(searxngErr.ResponseBody), searxng.MaxErrorDisplayBytes)
			}

			if tt.wantPrefix != "" && !strings.HasPrefix(searxngErr.ResponseBody, tt.wantPrefix) {
				t.Fatalf("ResponseBody missing prefix %q: %q", tt.wantPrefix, searxngErr.ResponseBody)
			}
		})
	}
}

func newRawHTTPServer(t *testing.T, chunks ...string) *httptest.Server {
	t.Helper()

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			t.Error("response writer does not support hijacking")

			return
		}

		conn, _, err := hj.Hijack()
		if err != nil {
			t.Errorf("Hijack() failed: %v", err)

			return
		}

		defer func() { _ = conn.Close() }() //nolint:errcheck // cleanup in defer

		for _, chunk := range chunks {
			_, _ = conn.Write([]byte(chunk)) //nolint:errcheck // test fixture write
		}
	}))
}

func TestSearch_ContextDeadlineExceeded(t *testing.T) {
	t.Parallel()

	client := &http.Client{
		Transport: testhelper.RoundTripperFunc(func(r *http.Request) (*http.Response, error) {
			<-r.Context().Done()

			return nil, r.Context().Err()
		}),
	}

	cfg := &searxng.Config{SearXNGURL: "https://example.com", Timeout: 30 * time.Second, HTTPClient: client}

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	_, err := testPerformSearch(ctx, t, cfg, &searxng.SearchArgs{Query: "test"})
	if err == nil {
		t.Fatal("expected context deadline exceeded error, got nil")
	}

	if _, ok := errors.AsType[*searxng.SearXNGError](err); !ok {
		t.Fatalf("expected *searxng.SearXNGError, got %T: %v", err, err)
	}

	if !errors.Is(err, context.DeadlineExceeded) && !strings.Contains(err.Error(), "failed to execute") {
		t.Errorf("expected timeout-related error, got: %v", err)
	}
}

func TestSearch_HTTPStatusErrors(t *testing.T) {
	t.Parallel()

	statuses := []int{400, 401, 403, 404, 405, 418, 429, 500, 501, 502, 503, 504}

	for _, statusCode := range statuses {
		t.Run(http.StatusText(statusCode), func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(statusCode)
				_, _ = w.Write([]byte(http.StatusText(statusCode))) //nolint:errcheck // test fixture write
			}))
			defer server.Close()

			cfg := &searxng.Config{SearXNGURL: server.URL, Timeout: 5 * time.Second}

			_, err := testPerformSearch(t.Context(), t, cfg, &searxng.SearchArgs{Query: "test"})
			if err == nil {
				t.Fatalf("expected error for status %d, got nil", statusCode)
			}

			want := fmt.Sprintf("searxng error (status %d)", statusCode)
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q does not contain %q", err.Error(), want)
			}

			searxngErr, ok := errors.AsType[*searxng.SearXNGError](err)
			if !ok || searxngErr.StatusCode != statusCode {
				t.Errorf("expected *SearXNGError with status %d, got %v (%T)", statusCode, err, err)
			}
		})
	}
}

func TestSearch_RedirectStatus(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "/search/redirected")
		w.WriteHeader(http.StatusTemporaryRedirect)
		_, _ = w.Write([]byte("redirect")) //nolint:errcheck // test fixture write
	}))
	defer server.Close()

	client := &http.Client{
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}
	cfg := &searxng.Config{SearXNGURL: server.URL, Timeout: 5 * time.Second, HTTPClient: client}

	_, err := testPerformSearch(t.Context(), t, cfg, &searxng.SearchArgs{Query: "test"})

	searxngErr, ok := errors.AsType[*searxng.SearXNGError](err)
	if !ok || searxngErr.StatusCode != http.StatusTemporaryRedirect {
		t.Fatalf("expected *SearXNGError with status 307, got %v (%T)", err, err)
	}
}

func TestSearch_CustomHTTPClientRedirectPolicy(t *testing.T) {
	t.Parallel()

	t.Run("without policy blocks cross-host and does not mutate client", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "http://example.com/search")
			w.WriteHeader(http.StatusFound)
		}))
		defer server.Close()

		client := &http.Client{Timeout: 5 * time.Second}
		cfg := &searxng.Config{SearXNGURL: server.URL, Timeout: 5 * time.Second, HTTPClient: client}

		_, err := testPerformSearch(t.Context(), t, cfg, &searxng.SearchArgs{Query: "test"})
		if err == nil || !strings.Contains(err.Error(), "redirect to different host blocked") {
			t.Fatalf("expected cross-host redirect block error, got: %v", err)
		}

		if client.CheckRedirect != nil {
			t.Fatal("NewSearXNGSearcher mutated caller's custom HTTP client")
		}
	})

	t.Run("same-host redirect allowed without mutating client", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/search/redirected" {
				writeJSON(w, []byte(`{"query":"test","number_of_results":1,`+
					`"results":[{"title":"x","url":"https://x"}],"suggestions":[]}`))

				return
			}

			w.Header().Set("Location", "/search/redirected")
			w.WriteHeader(http.StatusTemporaryRedirect)
		}))
		defer server.Close()

		client := &http.Client{Timeout: 5 * time.Second}
		cfg := &searxng.Config{SearXNGURL: server.URL, Timeout: 5 * time.Second, HTTPClient: client}

		result, err := testPerformSearch(t.Context(), t, cfg, &searxng.SearchArgs{Query: "test"})
		if err != nil || result.Query != "test" {
			t.Fatalf("unexpected result=%v err=%v", result, err)
		}

		if client.CheckRedirect != nil {
			t.Fatal("NewSearXNGSearcher mutated caller's custom HTTP client")
		}
	})

	t.Run("cross-host redirect blocked before custom policy runs", func(t *testing.T) {
		t.Parallel()

		customPolicyCalled := false
		client := &http.Client{
			Timeout: 5 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				customPolicyCalled = true

				return nil
			},
		}

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "http://example.com/search")
			w.WriteHeader(http.StatusFound)
		}))
		defer server.Close()

		cfg := &searxng.Config{SearXNGURL: server.URL, Timeout: 5 * time.Second, HTTPClient: client}

		_, err := testPerformSearch(t.Context(), t, cfg, &searxng.SearchArgs{Query: "test"})
		if err == nil || !strings.Contains(err.Error(), "redirect to different host blocked") {
			t.Fatalf("expected cross-host redirect block error, got: %v", err)
		}

		if customPolicyCalled {
			t.Fatal("custom redirect policy ran before cross-host redirect was blocked")
		}
	})
}

func TestSearch_ConnectionResetMidResponse(t *testing.T) {
	t.Parallel()

	body := "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: 128\r\n\r\n" +
		"{\"query\":\"test\",\"results\":[\""

	server := newRawHTTPServer(t, body)
	defer server.Close()

	cfg := &searxng.Config{SearXNGURL: server.URL, Timeout: 5 * time.Second}

	_, err := testPerformSearch(t.Context(), t, cfg, &searxng.SearchArgs{Query: "test"})

	searxngErr, ok := errors.AsType[*searxng.SearXNGError](err)
	if !ok || searxngErr.StatusCode != http.StatusOK || searxngErr.UnderlyingErr == nil {
		t.Fatalf("expected *SearXNGError with status 200 and underlying error, got %v (%T)", err, err)
	}
}

func TestSearch_AllErrorTypesAreWrapped(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		url  string
	}{
		{name: "invalid URL scheme", url: "ftp://example.com"},
		{name: "missing host", url: "http://"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := &searxng.Config{SearXNGURL: tt.url, Timeout: 30 * time.Second}

			_, err := testPerformSearch(t.Context(), t, cfg, &searxng.SearchArgs{Query: "test"})
			if err == nil {
				t.Fatal("expected error, got nil")
			}

			if _, ok := errors.AsType[*searxng.SearXNGError](err); ok {
				return
			}

			errStr := err.Error()
			if errStr == "" || (!strings.Contains(errStr, ":") && len(errStr) < 10) {
				t.Errorf("error %q appears to be a bare sentinel error, expected wrapped error", errStr)
			}
		})
	}
}

//nolint:gocognit // table-driven integration test: redirect method preservation (301-308)
func TestSearch_RedirectMethodPreservation(t *testing.T) {
	t.Parallel()

	const postToGETErr = "redirect would change POST to GET"

	tests := []struct {
		name          string
		statusCode    int
		wantRedirect  bool
		wantErrSubstr string
	}{
		{name: "301 blocks redirect", statusCode: http.StatusMovedPermanently, wantErrSubstr: postToGETErr},
		{name: "302 blocks redirect", statusCode: http.StatusFound, wantErrSubstr: postToGETErr},
		{name: "303 blocks redirect", statusCode: http.StatusSeeOther, wantErrSubstr: postToGETErr},
		{name: "307 preserves POST", statusCode: http.StatusTemporaryRedirect, wantRedirect: true},
		{name: "308 preserves POST", statusCode: http.StatusPermanentRedirect, wantRedirect: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var (
				redirectReached  bool
				redirectedMethod string
			)

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/search/redirected" {
					redirectReached = true
					redirectedMethod = r.Method

					writeJSON(w, []byte(`{"query":"test","number_of_results":1,`+
						`"results":[{"title":"x","url":"https://x"}],"suggestions":[]}`))

					return
				}

				w.Header().Set("Location", "/search/redirected")
				w.WriteHeader(tt.statusCode)
			}))
			defer server.Close()

			cfg := &searxng.Config{SearXNGURL: server.URL, Timeout: 5 * time.Second}

			_, err := testPerformSearch(t.Context(), t, cfg, &searxng.SearchArgs{Query: "test"})
			if tt.wantErrSubstr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErrSubstr) {
					t.Fatalf("error = %v, want containing %q", err, tt.wantErrSubstr)
				}
			} else if err != nil {
				t.Fatalf("Search() error = %v, want nil", err)
			}

			if redirectReached != tt.wantRedirect {
				t.Fatalf("redirect target reached = %v, want %v", redirectReached, tt.wantRedirect)
			}

			if tt.wantRedirect && redirectedMethod != http.MethodPost {
				t.Fatalf("redirected request method = %s, want POST", redirectedMethod)
			}
		})
	}
}
