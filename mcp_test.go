package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"searxng-mcp-go/internal/searxng"
)

const (
	mcpTestHTTPTimeout    = 30 * time.Second
	mcpTestShutdownBudget = 5 * time.Second
)

// holdOpenWriteCloser wraps an io.Writer with a no-op Close so a client
// transport cannot close the test's stdin pipe before shutdown assertions
// complete.
type holdOpenWriteCloser struct {
	io.Writer
}

func (holdOpenWriteCloser) Close() error { return nil }

func newBlockingSearchServer(t *testing.T) (*httptest.Server, <-chan struct{}, <-chan struct{}) {
	t.Helper()

	reqStarted := make(chan struct{})
	reqCanceled := make(chan struct{})
	serverRelease := make(chan struct{})

	var (
		startOnce  sync.Once
		cancelOnce sync.Once
	)

	mockServer := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		// Drain the POST request body so net/http's HTTP/1.1 server starts its
		// background connection reader and cancels r.Context() on client abort.
		_, _ = io.Copy(io.Discard, r.Body) //nolint:errcheck // best-effort drain in test handler

		startOnce.Do(func() { close(reqStarted) })

		select {
		case <-r.Context().Done():
			cancelOnce.Do(func() { close(reqCanceled) })
		case <-serverRelease:
		}
	}))

	t.Cleanup(func() {
		close(serverRelease)
		mockServer.Close()
	})

	return mockServer, reqStarted, reqCanceled
}

func waitForSignalChan(t *testing.T, ch <-chan struct{}, desc string) {
	t.Helper()

	select {
	case <-ch:
	case <-time.After(mcpTestShutdownBudget):
		t.Fatalf("timed out waiting for %s within %v", desc, mcpTestShutdownBudget)
	}
}

func waitForErrChan(t *testing.T, ch <-chan error, desc string) error {
	t.Helper()

	select {
	case err := <-ch:
		return err
	case <-time.After(mcpTestShutdownBudget):
		t.Fatalf("timed out waiting for %s within %v", desc, mcpTestShutdownBudget)

		return nil
	}
}

func closePipe(t *testing.T, closer io.Closer, name string) {
	t.Helper()

	err := closer.Close()
	if err != nil {
		t.Errorf("%s.Close() error = %v", name, err)
	}
}

func startBlockingSearchCall(
	ctx context.Context,
	t *testing.T,
	reader io.ReadCloser,
	writer io.Writer,
	query string,
) (*mcp.ClientSession, <-chan error) {
	t.Helper()

	client := mcp.NewClient(&mcp.Implementation{
		Name:    "test-client",
		Version: "1.0",
	}, nil)

	clientSession, err := client.Connect(ctx, &mcp.IOTransport{
		Reader:        reader,
		Writer:        holdOpenWriteCloser{Writer: writer},
		MaxLineLength: 0,
	}, nil)
	if err != nil {
		t.Fatalf("client.Connect() error = %v", err)
	}

	callDone := make(chan error, 1)

	go func() {
		_, callErr := clientSession.CallTool(ctx, &mcp.CallToolParams{
			Name:      "search",
			Arguments: map[string]any{"query": query},
		})
		callDone <- callErr
	}()

	return clientSession, callDone
}

func TestSearchToolAnnotations(t *testing.T) {
	t.Parallel()

	tool := newSearchTool(json.RawMessage(`{}`))

	if tool.Annotations == nil {
		t.Fatal("search tool should have ToolAnnotations set")
	}

	if !tool.Annotations.ReadOnlyHint {
		t.Error("search tool ReadOnlyHint should be true")
	}

	if tool.Annotations.OpenWorldHint == nil {
		t.Fatal("search tool OpenWorldHint should be set (non-nil)")
	}

	if !*tool.Annotations.OpenWorldHint {
		t.Error("search tool OpenWorldHint should be true")
	}
}

func TestSearchToolName(t *testing.T) {
	t.Parallel()

	tool := newSearchTool(json.RawMessage(`{}`))

	if tool.Name != "search" {
		t.Errorf("expected tool name 'search', got %q", tool.Name)
	}
}

func TestRunMCPServerWithContext_CancelAbortsInFlightSearch(t *testing.T) {
	t.Parallel()

	mockServer, reqStarted, reqCanceled := newBlockingSearchServer(t)

	searcher, err := searxng.NewSearXNGSearcher(&searxng.Config{
		SearXNGURL: mockServer.URL,
		Timeout:    mcpTestHTTPTimeout,
		MaxRetries: 0,
	}, false)
	if err != nil {
		t.Fatalf("NewSearXNGSearcher() error = %v", err)
	}

	t.Cleanup(func() {
		closePipe(t, searcher, "searcher")
	})

	stdinR, stdinW := io.Pipe()
	stdoutR, stdoutW := io.Pipe()

	var closeStdinOnce sync.Once

	closeStdin := func() {
		closeStdinOnce.Do(func() {
			closePipe(t, stdinW, "stdinW")
		})
	}

	t.Cleanup(func() {
		closeStdin()
		closePipe(t, stdinR, "stdinR")
		closePipe(t, stdoutW, "stdoutW")
		closePipe(t, stdoutR, "stdoutR")
	})

	serverCtx, cancelServer := context.WithCancel(t.Context())
	serverDone := make(chan error, 1)

	go func() {
		serverDone <- runMCPServerWithContext(serverCtx, searcher, &mcp.IOTransport{
			Reader:        io.NopCloser(stdinR),
			Writer:        stdoutW,
			MaxLineLength: 0,
		})
	}()

	var (
		serverWaited bool
		callDone     <-chan error
	)

	t.Cleanup(func() {
		cancelServer()
		closeStdin()

		if callDone != nil {
			t.Logf("cleanup call result: %v", <-callDone)
		}

		if !serverWaited {
			t.Logf("cleanup server result: %v", <-serverDone)
		}
	})

	clientSession, callDone := startBlockingSearchCall(
		t.Context(), t, stdoutR, stdinW, "blocking shutdown test",
	)

	waitForSignalChan(t, reqStarted, "search HTTP request to enter in-flight state")

	// Cancel the server context while stdinW remains open; the server must
	// immediately close the searcher, cancel the upstream HTTP request, and
	// return nil well before mcpTestHTTPTimeout.
	cancelStart := time.Now()

	cancelServer()

	waitForSignalChan(t, reqCanceled, "upstream HTTP request cancellation")

	serverErr := waitForErrChan(t, serverDone, "runMCPServerWithContext to return with stdin open")
	serverWaited = true

	if serverErr != nil {
		t.Fatalf("runMCPServerWithContext() error = %v, want nil", serverErr)
	}

	if elapsed := time.Since(cancelStart); elapsed >= mcpTestHTTPTimeout/2 {
		t.Fatalf("shutdown took %v, expected prompt cancellation well below HTTP timeout %v",
			elapsed, mcpTestHTTPTimeout)
	}

	// Unblock the SDK's IOTransport reader goroutine only after asserting
	// clean shutdown with stdin open.
	closeStdin()

	_ = clientSession.Close() //nolint:errcheck // session may already be closed after server shutdown

	callErr := waitForErrChan(t, callDone, "client CallTool goroutine to exit")
	callDone = nil

	t.Logf("client CallTool exited after server cancellation: %v", callErr)
}
