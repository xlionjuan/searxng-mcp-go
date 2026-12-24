package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"searxng-mcp-go/internal/searxng"
)

// mockServerResponse is a minimal valid SearXNG JSON response body used by
// mock-server network boundary tests.
const mockServerResponse = `{
	"query": "mock query",
	"number_of_results": 1,
	"results": [
		{
			"title": "Mock Result",
			"url": "https://example.com/mock",
			"content": "This is a mock result from the local test server.",
			"engine": "mock"
		}
	],
	"answers": [],
	"infoboxes": [],
	"suggestions": [],
	"unresponsive_engines": []
}`

// TestMockServerNetworkBoundaries exercises network edge cases against a
// local httptest mock SearXNG server. No live external instance is required.
//
//nolint:gocognit,gocyclo,cyclop // table-driven test covering deterministic mock-server network boundary scenarios
func TestMockServerNetworkBoundaries(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		args          func(url string) []string
		handler       func(t *testing.T) http.Handler
		wantCode      int
		wantOutput    string
		wantReqCount  int
		checkReqCount bool
	}{
		{
			name: "POST to GET fallback",
			args: func(url string) []string {
				return []string{
					"--allow-get-fallback",
					"--searxng-url", url,
					"--timeout", "5s",
					"--max-retries", "0",
					"test",
				}
			},
			handler: func(t *testing.T) http.Handler {
				t.Helper()

				var count atomic.Int32

				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					n := count.Add(1)

					switch {
					case n == 1 && r.Method == http.MethodPost:
						w.WriteHeader(http.StatusMethodNotAllowed)

						return
					case n == 2 && r.Method == http.MethodGet:
						w.Header().Set("Content-Type", "application/json")

						_, err := w.Write([]byte(mockServerResponse))
						if err != nil {
							t.Logf("mock server write error: %v", err)
						}

						return
					default:
						t.Logf("unexpected request #%d method %s", n, r.Method)
						w.WriteHeader(http.StatusTeapot)
					}
				})
			},
			wantCode:      0,
			wantOutput:    "Mock Result",
			wantReqCount:  2,
			checkReqCount: true,
		},
		{
			name: "HTTP timeout with slow server",
			args: func(url string) []string {
				return []string{
					"--searxng-url", url,
					"--timeout", "500ms",
					"--max-retries", "0",
					"test",
				}
			},
			handler: func(t *testing.T) http.Handler {
				t.Helper()

				return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					// Sleep longer than the configured 500ms timeout. The value
					// is kept short so the test remains fast while still
					// reliably triggering a client-side timeout.
					time.Sleep(1200 * time.Millisecond)
					w.Header().Set("Content-Type", "application/json")

					_, err := w.Write([]byte(mockServerResponse))
					if err != nil {
						t.Logf("mock server write error: %v", err)
					}
				})
			},
			wantCode:   1,
			wantOutput: "search error",
		},
		{
			name: "retry succeeds after transient 500 errors",
			args: func(url string) []string {
				return []string{
					"--searxng-url", url,
					"--timeout", "5s",
					"--max-retries", "2",
					"test",
				}
			},
			handler: func(t *testing.T) http.Handler {
				t.Helper()

				var count atomic.Int32

				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					n := count.Add(1)

					if r.Method != http.MethodPost {
						t.Logf("unexpected request method %s", r.Method)
						w.WriteHeader(http.StatusTeapot)

						return
					}

					if n <= 2 {
						w.WriteHeader(http.StatusInternalServerError)

						return
					}

					w.Header().Set("Content-Type", "application/json")

					_, err := w.Write([]byte(mockServerResponse))
					if err != nil {
						t.Logf("mock server write error: %v", err)
					}
				})
			},
			wantCode:      0,
			wantOutput:    "Mock Result",
			wantReqCount:  3,
			checkReqCount: true,
		},
		{
			name: "malformed JSON response returns parse error",
			args: func(url string) []string {
				return []string{
					"--searxng-url", url,
					"--timeout", "5s",
					"--max-retries", "0",
					"test",
				}
			},
			handler: func(t *testing.T) http.Handler {
				t.Helper()

				return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", "application/json")

					_, err := w.Write([]byte("{invalid json"))
					if err != nil {
						t.Logf("mock server write error: %v", err)
					}
				})
			},
			wantCode:   1,
			wantOutput: "search error",
		},
		{
			name: "5xx server error with no retries",
			args: func(url string) []string {
				return []string{
					"--searxng-url", url,
					"--timeout", "5s",
					"--max-retries", "0",
					"test",
				}
			},
			handler: func(t *testing.T) http.Handler {
				t.Helper()

				return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusServiceUnavailable)

					_, err := w.Write([]byte(`{"error":"upstream unavailable"}`))
					if err != nil {
						t.Logf("mock server write error: %v", err)
					}
				})
			},
			wantCode:   1,
			wantOutput: "search error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var reqCount atomic.Int32

			baseHandler := tt.handler(t)

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				reqCount.Add(1)
				baseHandler.ServeHTTP(w, r)
			}))
			defer server.Close()

			binPath, cleanup := buildTestBinary(t)
			defer cleanup()

			env := envWithout(
				"SEARXNG_URL",
				"SEARXNG_TIMEOUT",
				"SEARXNG_MAX_RETRIES",
				"SEARXNG_ALLOW_GET_FALLBACK",
			)

			out, code := runCLI(t, binPath, env, tt.args(server.URL)...)

			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d\noutput: %s", code, tt.wantCode, out)
			}

			if !strings.Contains(out, tt.wantOutput) {
				t.Errorf("output should contain %q, got: %s", tt.wantOutput, out)
			}

			if tt.checkReqCount && int(reqCount.Load()) != tt.wantReqCount {
				t.Errorf("request count = %d, want %d", reqCount.Load(), tt.wantReqCount)
			}
		})
	}
}

type mockStderrBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *mockStderrBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

func (b *mockStderrBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

type capturedSearchForm struct {
	method     string
	categories string
	timeRange  string
}

func newPublishedDateMockServer(
	t *testing.T,
) (*httptest.Server, *atomic.Pointer[capturedSearchForm]) {
	t.Helper()

	const newsResponse = `{
		"query": "technology",
		"number_of_results": 2,
		"results": [
			{
				"title": "First News Item",
				"url": "https://example.com/news/1",
				"content": "First mock news result.",
				"engine": "mock news",
				"publishedDate": "2026-06-15T12:00:00"
			},
			{
				"title": "Second News Item",
				"url": "https://example.com/news/2",
				"content": "Second mock news result.",
				"engine": "mock news",
				"publishedDate": "2026-06-14T08:30:00Z"
			}
		],
		"answers": [],
		"infoboxes": [],
		"suggestions": [],
		"unresponsive_engines": []
	}`

	var captured atomic.Pointer[capturedSearchForm]

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err := r.ParseForm()
		if err != nil {
			t.Logf("mock server ParseForm error: %v", err)
			w.WriteHeader(http.StatusBadRequest)

			return
		}

		captured.Store(&capturedSearchForm{
			method:     r.Method,
			categories: r.PostForm.Get("categories"),
			timeRange:  r.PostForm.Get("time_range"),
		})

		w.Header().Set("Content-Type", "application/json")

		_, writeErr := w.Write([]byte(newsResponse))
		if writeErr != nil {
			t.Logf("mock server write error: %v", writeErr)
		}
	}))
	t.Cleanup(server.Close)

	return server, &captured
}

func connectMockMCPSession(
	ctx context.Context, t *testing.T, binPath, searxngURL string,
) (*mcp.ClientSession, *mockStderrBuffer) {
	t.Helper()

	var stderr mockStderrBuffer

	env := envWithout(
		"SEARXNG_URL",
		"SEARXNG_TIMEOUT",
		"SEARXNG_MAX_RETRIES",
		"SEARXNG_ALLOW_GET_FALLBACK",
	)

	env = append(env, "SEARXNG_URL="+searxngURL, "SEARXNG_MAX_RETRIES=0")

	cmd := exec.CommandContext(ctx, binPath)
	cmd.Env = env
	cmd.Stderr = &stderr

	var session *mcp.ClientSession

	t.Cleanup(func() {
		if session != nil {
			closeErr := session.Close()
			if closeErr != nil && !strings.Contains(closeErr.Error(), "signal: terminated") {
				t.Logf("close MCP session: %v\nstderr:\n%s", closeErr, stderr.String())
			}
		}

		if cmd.Process != nil && cmd.ProcessState == nil {
			_ = cmd.Process.Kill()    //nolint:errcheck // best-effort cleanup
			_, _ = cmd.Process.Wait() //nolint:errcheck // best-effort cleanup
		}
	})

	client := mcp.NewClient(&mcp.Implementation{
		Name:    "searxng-mcp-go-mock-test",
		Version: version,
	}, nil)

	var err error

	session, err = client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("connect MCP stdio session failed: %v\nstderr:\n%s", err, stderr.String())
	}

	return session, &stderr
}

func assertPublishedDateResponse(
	t *testing.T,
	result *mcp.CallToolResult,
	stderr *mockStderrBuffer,
	wantDates []string,
) {
	t.Helper()

	if result.IsError {
		t.Fatalf("tools/call search returned error: %#v\nstderr:\n%s", result.Content, stderr.String())
	}

	if len(result.Content) != 1 {
		t.Fatalf("content length = %d, want 1\nstderr:\n%s", len(result.Content), stderr.String())
	}

	textContent, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("content[0] type = %T, want *mcp.TextContent", result.Content[0])
	}

	var resp searxng.SearchResponse

	err := json.Unmarshal([]byte(textContent.Text), &resp)
	if err != nil {
		t.Fatalf("unmarshal SearchResponse failed: %v\ntext:\n%s\nstderr:\n%s", err, textContent.Text, stderr.String())
	}

	if len(resp.Results) != len(wantDates) {
		t.Fatalf("results length = %d, want %d\nresponse: %#v", len(resp.Results), len(wantDates), resp)
	}

	for i, wantDate := range wantDates {
		got := resp.Results[i].PublishedDate
		if got == nil || *got != wantDate {
			t.Errorf("result[%d].PublishedDate = %v, want %q", i, got, wantDate)
		}
	}
}

// TestMCPStdioMockServer_PublishedDatePropagation deterministically verifies
// end-to-end publishedDate preservation across the real MCP stdio subprocess
// boundary using an in-process httptest mock SearXNG server.
func TestMCPStdioMockServer_PublishedDatePropagation(t *testing.T) {
	t.Parallel()

	binPath, cleanup := buildTestBinary(t)
	t.Cleanup(cleanup)

	mockServer, captured := newPublishedDateMockServer(t)

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()

	session, stderr := connectMockMCPSession(ctx, t, binPath, mockServer.URL)

	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "search",
		Arguments: map[string]any{
			"query":      "technology",
			"categories": "news",
			"time_range": "month",
			"limit":      5,
		},
	})
	if err != nil {
		t.Fatalf("tools/call search failed: %v\nstderr:\n%s", err, stderr.String())
	}

	form := captured.Load()
	if form == nil || form.method != http.MethodPost || form.categories != "news" || form.timeRange != "month" {
		t.Fatalf("captured upstream request = %+v, want POST categories=news time_range=month", form)
	}

	assertPublishedDateResponse(t, result, stderr, []string{
		"2026-06-15T12:00:00",
		"2026-06-14T08:30:00Z",
	})
}
