//go:build stress

package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"searxng-mcp-go/internal/searxng"
	"searxng-mcp-go/internal/testhelper"
)

// --- Concurrent Search Stress Tests ---

// TestConcurrentSearches runs multiple searches simultaneously with different parameters.
func TestConcurrentSearches(t *testing.T) {
	t.Parallel()

	var requestCount atomic.Int64

	searchResp := searxng.SearchResponse{
		Results: []searxng.SearchResult{
			{Title: "Result", URL: "https://example.com/1", Content: "Content", Engine: "google"},
		},
		NumberOfResults: 1,
		Query:           "test",
	}
	body := mustMarshalJSON(t, searchResp)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requestCount.Add(1)
		writeJSON(w, body)
	}))
	defer server.Close()

	cfg := &searxng.Config{
		SearXNGURL: server.URL,
		Timeout:    30 * time.Second,
	}

	searcher, err := searxng.NewSearXNGSearcher(cfg, false)
	if err != nil {
		t.Fatalf("NewSearXNGSearcher() error = %v", err)
	}
	defer func() { _ = searcher.Close() }() //nolint:errcheck // test cleanup

	const (
		numGoroutines       = 20
		queriesPerGoroutine = 5
	)

	var wg sync.WaitGroup

	for range numGoroutines {
		wg.Go(func() {
			for range queriesPerGoroutine {
				query := "query"
				args := &searxng.SearchArgs{Query: query}

				_, err := searcher.Search(t.Context(), args)
				if err != nil {
					t.Errorf("Search error for %s: %v", query, err)
				}
			}
		})
	}

	wg.Wait()

	if got := requestCount.Load(); got != numGoroutines*queriesPerGoroutine {
		t.Errorf("Expected %d requests, got %d", numGoroutines*queriesPerGoroutine, got)
	}
}

// TestConcurrentContextCancellation tests concurrent context cancellation.
func TestConcurrentContextCancellation(t *testing.T) {
	t.Parallel()

	var (
		requestCount  atomic.Int64
		canceledCount atomic.Int64
	)

	client := &http.Client{
		Transport: testhelper.RoundTripperFunc(func(r *http.Request) (*http.Response, error) {
			requestCount.Add(1)
			<-r.Context().Done()
			canceledCount.Add(1)

			return nil, r.Context().Err()
		}),
	}

	cfg := &searxng.Config{
		SearXNGURL: "https://example.com",
		Timeout:    30 * time.Second,
		HTTPClient: client,
	}

	const numGoroutines = 10

	var (
		successCount         atomic.Int64
		errorCount           atomic.Int64
		contextCanceledCount atomic.Int64
		unexpectedErrors     []error
		mu                   sync.Mutex
	)

	var wg sync.WaitGroup

	for range numGoroutines {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
			defer cancel()

			_, err := testPerformSearch(ctx, t, cfg, &searxng.SearchArgs{Query: "test"})
			if err != nil {
				errorCount.Add(1)

				if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
					contextCanceledCount.Add(1)

					return
				}

				mu.Lock()

				unexpectedErrors = append(unexpectedErrors, err)
				mu.Unlock()

				return
			}

			successCount.Add(1)
		})
	}

	wg.Wait()

	count := requestCount.Load()
	if count == 0 {
		t.Fatal("expected at least one request to start before cancellation")
	}

	if canceledCount.Load() == 0 {
		t.Fatal("expected at least one request context to be canceled")
	}

	if got := successCount.Load(); got != 0 {
		t.Fatalf("successCount = %d, want 0", got)
	}

	if got := errorCount.Load(); got != numGoroutines {
		t.Fatalf("errorCount = %d, want %d", got, numGoroutines)
	}

	if got := contextCanceledCount.Load(); got != numGoroutines {
		t.Fatalf("contextCanceledCount = %d, want %d", got, numGoroutines)
	}

	if len(unexpectedErrors) > 0 {
		t.Fatalf("unexpected non-context errors: %v", unexpectedErrors)
	}
}

// TestChannelDeadlockDetection tests that channels don't deadlock.
func TestChannelDeadlockDetection(t *testing.T) {
	t.Parallel()

	searchResp := searxng.SearchResponse{
		Results:         []searxng.SearchResult{{Title: "x", URL: "https://x"}},
		NumberOfResults: 1,
		Query:           "test",
	}
	server := newJSONTestServer(t, searchResp)

	defer server.Close()

	cfg := &searxng.Config{
		SearXNGURL: server.URL,
		Timeout:    30 * time.Second,
	}

	const numGoroutines = 50

	var wg sync.WaitGroup

	// Launch many concurrent searches
	for range numGoroutines {
		wg.Go(func() {
			//nolint:errcheck // intentional discard
			_, _ = testPerformSearch(t.Context(), t, cfg,
				&searxng.SearchArgs{Query: "test"})
		})
	}

	// Wait with timeout to detect deadlock
	done := make(chan struct{})

	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		// Normal completion
	case <-time.After(5 * time.Second):
		t.Fatal("Deadlock detected: goroutines did not complete in time")
	}
}

// TestRaceConditionOnSharedState tests for race conditions on shared HTTP client.
func TestRaceConditionOnSharedState(t *testing.T) {
	t.Parallel()

	var requestCount atomic.Int64

	searchResp := searxng.SearchResponse{
		Results: []searxng.SearchResult{
			{Title: "Result", URL: "https://example.com/1", Content: "Content", Engine: "google"},
		},
		NumberOfResults: 1,
		Query:           "test",
	}
	body := mustMarshalJSON(t, searchResp)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requestCount.Add(1)
		writeJSON(w, body)
	}))
	defer server.Close()

	// Create a shared HTTP client
	sharedClient := &http.Client{Timeout: 30 * time.Second}

	// Create multiple searchers sharing the same HTTP client
	var searchers [5]*searxng.SearXNGSearcher

	for i := range 5 {
		searcher, err := searxng.NewSearXNGSearcher(
			&searxng.Config{SearXNGURL: server.URL, Timeout: 30 * time.Second, HTTPClient: sharedClient},
			false,
		)
		if err != nil {
			t.Fatalf("Failed to create searcher: %v", err)
		}

		searchers[i] = searcher
	}

	const numGoroutines = 50

	var errorCount atomic.Int64

	var wg sync.WaitGroup

	for i := range numGoroutines {
		wg.Go(func() {
			searcher := searchers[i%len(searchers)]

			_, err := searcher.Search(t.Context(), &searxng.SearchArgs{Query: "race_test"})
			if err != nil {
				errorCount.Add(1)
				t.Errorf("Search error: %v", err)
			}
		})
	}

	wg.Wait()

	if got := errorCount.Load(); got != 0 {
		t.Fatalf("errorCount = %d, want 0", got)
	}

	if got := requestCount.Load(); got != numGoroutines {
		t.Fatalf("requestCount = %d, want %d", got, numGoroutines)
	}
}

// --- Graceful Shutdown and Signal Handling Tests ---

// mustRecvOrFail waits for a value on ch with a timeout, or fails the test.
func mustRecvOrFail(t *testing.T, ch <-chan struct{}, timeout time.Duration, msg string) {
	t.Helper()

	select {
	case <-ch:
	case <-time.After(timeout):
		t.Fatalf("timed out waiting for %s", msg)
	}
}

// newBlockingTransport creates a RoundTripper that blocks all HTTP requests until the
// transport is active, then blocks until the request context is canceled. When the target
// number of concurrent requests are all waiting, it closes allRequestsEntered.
func newBlockingTransport(
	requestCount *atomic.Int64,
	numGoroutines int64,
	allRequestsEntered chan struct{},
) http.RoundTripper {
	var closeOnce sync.Once

	return testhelper.RoundTripperFunc(func(r *http.Request) (*http.Response, error) {
		if requestCount.Add(1) == numGoroutines {
			closeOnce.Do(func() {
				close(allRequestsEntered)
			})
		}

		<-r.Context().Done()

		return nil, r.Context().Err()
	})
}

// TestGracefulShutdownWithContextCancel tests that search operations respect context cancellation.
// It uses a custom RoundTripper that blocks until context cancellation, simulating a slow SearXNG
// instance that gets interrupted by a graceful shutdown. When the shared context is canceled,
// all in-flight search calls must return context.Canceled.
func TestGracefulShutdownWithContextCancel(t *testing.T) {
	t.Parallel()

	const numGoroutines = 20

	var (
		requestCount  atomic.Int64
		sentCount     atomic.Int64
		successCount  atomic.Int64
		canceledCount atomic.Int64
	)

	allRequestsEntered := make(chan struct{})

	ctx, cancel := context.WithCancel(t.Context())

	client := &http.Client{
		Transport: newBlockingTransport(&requestCount, numGoroutines, allRequestsEntered),
	}

	cfg := &searxng.Config{
		SearXNGURL: "https://example.com",
		Timeout:    30 * time.Second,
		HTTPClient: client,
	}

	var wg sync.WaitGroup

	for range numGoroutines {
		wg.Go(func() {
			sentCount.Add(1)

			_, err := testPerformSearch(ctx, t, cfg, &searxng.SearchArgs{Query: "test"})
			if err != nil {
				if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
					canceledCount.Add(1)

					return
				}

				t.Errorf("unexpected search error: %v", err)

				return
			}

			successCount.Add(1)
		})
	}

	mustRecvOrFail(t, allRequestsEntered, 2*time.Second, "all requests to enter transport")

	cancel()

	done := make(chan struct{})

	go func() {
		wg.Wait()
		close(done)
	}()

	mustRecvOrFail(t, done, 5*time.Second, "goroutines to finish")

	reqCount := requestCount.Load()
	sent := sentCount.Load()
	success := successCount.Load()
	canceled := canceledCount.Load()
	compCount := success + canceled

	if sent != numGoroutines {
		t.Fatalf("sentCount = %d, want %d", sent, numGoroutines)
	}

	if reqCount != numGoroutines {
		t.Fatalf("requestCount = %d, want %d", reqCount, numGoroutines)
	}

	if success != 0 {
		t.Fatalf("successCount = %d, want 0", success)
	}

	if canceled != numGoroutines {
		t.Fatalf("canceledCount = %d, want %d", canceled, numGoroutines)
	}

	if compCount != numGoroutines {
		t.Fatalf("completed requests = %d, want %d", compCount, numGoroutines)
	}
}

// TestContextDeadlineExceededDuringSearch tests behavior when context deadline expires during search.
func TestContextDeadlineExceededDuringSearch(t *testing.T) {
	t.Parallel()

	// Use a custom RoundTripper that blocks until context cancellation,
	// avoiding httptest.Server.Close() blocking on active connections.
	client := &http.Client{
		Transport: testhelper.RoundTripperFunc(func(r *http.Request) (*http.Response, error) {
			<-r.Context().Done()

			return nil, r.Context().Err()
		}),
	}

	cfg := &searxng.Config{
		SearXNGURL: "https://example.com",
		Timeout:    30 * time.Second,
		HTTPClient: client,
	}

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	_, err := testPerformSearch(ctx, t, cfg, &searxng.SearchArgs{Query: "test"})
	if err == nil {
		t.Error("Expected error due to context deadline, got nil")
	}

	errStr := err.Error()
	if !strings.Contains(errStr, "context deadline exceeded") &&
		!strings.Contains(errStr, "timeout") &&
		!strings.Contains(errStr, "request canceled") {
		t.Errorf("Expected context-related error, got: %v", err)
	}
}

// --- Connection Pool Exhaustion Tests ---

// TestConcurrentValidationAndSearch tests concurrent validation and search operations.
func TestConcurrentValidationAndSearch(t *testing.T) {
	t.Parallel()

	searchResp := searxng.SearchResponse{
		Results:         []searxng.SearchResult{{Title: "x", URL: "https://x"}},
		NumberOfResults: 1,
		Query:           "test",
	}
	server := newJSONTestServer(t, searchResp)

	defer server.Close()

	//nolint:errcheck // test setup
	searcher, _ := searxng.NewSearXNGSearcher(
		&searxng.Config{SearXNGURL: server.URL, Timeout: 30 * time.Second}, false,
	)

	const numGoroutines = 50

	var (
		validationErrors atomic.Int64
		searchErrors     atomic.Int64
	)

	var wg sync.WaitGroup

	// Concurrent validation calls
	for range numGoroutines {
		wg.Go(func() {
			args := &searxng.SearchArgs{
				Query:      "test",
				Language:   "en",
				SafeSearch: 0,
			}

			_, err := searxng.ValidateSearchArgs(args)
			if err != nil {
				validationErrors.Add(1)
				t.Errorf("unexpected validation error: %v", err)
			}
		})
	}

	// Concurrent search calls
	for range numGoroutines {
		wg.Go(func() {
			_, err := searcher.Search(t.Context(), &searxng.SearchArgs{Query: "test"})
			if err != nil {
				searchErrors.Add(1)
				t.Errorf("search error: %v", err)
			}
		})
	}

	wg.Wait()

	if got := validationErrors.Load(); got != 0 {
		t.Fatalf("validationErrors = %d, want 0", got)
	}

	if got := searchErrors.Load(); got != 0 {
		t.Fatalf("searchErrors = %d, want 0", got)
	}
}

func TestSearchCloseDuringInFlightSearch(t *testing.T) {
	t.Parallel()

	started := make(chan struct{})
	release := make(chan struct{})
	searchResp := searxng.SearchResponse{
		Results:         []searxng.SearchResult{{Title: "x", URL: "https://x"}},
		NumberOfResults: 1,
		Query:           "test",
		Suggestions:     []string{},
	}
	body := mustMarshalJSON(t, searchResp)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		select {
		case <-started:
		default:
			close(started)
		}

		<-release

		writeJSON(w, body)
	}))
	defer server.Close()
	defer close(release)

	searcher, err := searxng.NewSearXNGSearcher(&searxng.Config{SearXNGURL: server.URL, Timeout: 30 * time.Second}, false)
	if err != nil {
		t.Fatalf("failed to create searcher: %v", err)
	}

	done := make(chan error, 1)

	go func() {
		_, searchErr := searcher.Search(t.Context(), &searxng.SearchArgs{Query: "test"})
		done <- searchErr
	}()

	select {
	case <-started:
	case <-time.After(1 * time.Second):
		t.Fatal("timed out waiting for search request to reach server handler")
	}

	err = searcher.Close()
	if err != nil {
		t.Fatalf("Close() returned error: %v", err)
	}

	select {
	case err = <-done:
		if err == nil {
			t.Fatal("Search() expected error after Close(), got nil")
		}

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Search() error = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Timed out waiting for Search() to return after Close()")
	}
}
