package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// buildTestBinary compiles the binary for exit code testing.
// Returns the path to the binary and a cleanup function.
func buildTestBinary(t *testing.T) (string, func()) {
	t.Helper()
	binPath := filepath.Join(t.TempDir(), "searxng-mcp-go")

	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", binPath, ".") //nolint:gosec // test runs built binary

	cmd.Dir = "."

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("failed to build binary: %v\n%s", err, out)
	}

	return binPath, func() { _ = os.Remove(binPath) } //nolint:errcheck // best-effort temp cleanup
}

// TestValidationExitCode verifies that all validation errors in CLI mode
// produce exit code 1. This is an end-to-end test using exec.Command.
func TestValidationExitCode(t *testing.T) {
	t.Parallel()

	binPath, cleanup := buildTestBinary(t)
	defer cleanup()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, //nolint:gosec // test runs built binary
		binPath, "--json", "--searxng-url",
		"http://localhost:9999", "--pageno", "0", "test",
	)
	cmd.Dir = "."

	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatal("expected non-zero exit code for validation error, but process exited with 0")
	}

	exitErr, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		t.Fatalf("expected ExitError, got %T: %v", err, err)
	}

	if exitErr.ExitCode() != 1 {
		t.Errorf("exit code = %d, want 1\noutput: %s", exitErr.ExitCode(), out)
	}

	if !strings.Contains(string(out), "validation error") {
		t.Errorf("output should contain 'validation error', got: %s", out)
	}
}

// TestMCPExitCode_StdinValidation verifies that the MCP server exits with
// the documented exit code 2 when stdin does not start with a valid MCP first
// message. CLI mode keeps exit code 1.
func TestMCPExitCode_StdinValidation(t *testing.T) {
	t.Parallel()

	binPath, cleanup := buildTestBinary(t)
	defer cleanup()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	var stdin bytes.Buffer
	stdin.WriteString("not a valid MCP initialize message\n")

	var stderr bytes.Buffer

	cmd := exec.CommandContext(ctx, binPath) //nolint:gosec // test runs built binary
	cmd.Stdin = &stdin
	cmd.Stderr = &stderr
	cmd.Env = os.Environ()

	err := cmd.Run()

	stderrStr := stderr.String()
	t.Logf("stderr:\n%s", stderrStr)
	t.Logf("exit error: %v", err)

	exitErr, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		t.Fatalf("expected ExitError, got %T: %v", err, err)
	}

	if got := exitErr.ExitCode(); got != 2 {
		t.Errorf("exit code = %d, want 2 (MCP server error per documented contract)\nstderr:\n%s", got, stderrStr)
	}

	if !strings.Contains(stderrStr, "stdin does not contain a valid MCP first message") {
		t.Errorf("stderr should contain stdin validation error, got: %s", stderrStr)
	}
}

type mcpSubprocess struct {
	cmd      *exec.Cmd
	stdinW   *os.File
	stdoutR  *os.File
	stderr   *bytes.Buffer
	waitDone <-chan error
}

func startMCPSubprocess(
	ctx context.Context, t *testing.T, binPath, searxngURL string,
) *mcpSubprocess {
	t.Helper()

	stdinR, stdinW, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() for stdin failed: %v", err)
	}

	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		_ = stdinR.Close() //nolint:errcheck // best-effort cleanup on setup failure
		_ = stdinW.Close() //nolint:errcheck // best-effort cleanup on setup failure

		t.Fatalf("os.Pipe() for stdout failed: %v", err)
	}

	var stderr bytes.Buffer

	cmd := exec.CommandContext(ctx, binPath)
	cmd.Stdin = stdinR
	cmd.Stdout = stdoutW
	cmd.Stderr = &stderr
	cmd.Env = []string{
		"SEARXNG_URL=" + searxngURL,
		"SEARXNG_TIMEOUT=" + mcpTestHTTPTimeout.String(),
		"SEARXNG_MAX_RETRIES=0",
	}

	err = cmd.Start()
	// Close child-owned pipe ends in the parent regardless of Start outcome so
	// parent reads observe EOF as soon as the child exits.
	_ = stdinR.Close()  //nolint:errcheck // parent closing child-owned end
	_ = stdoutW.Close() //nolint:errcheck // parent closing child-owned end

	if err != nil {
		_ = stdinW.Close()  //nolint:errcheck // best-effort cleanup on start failure
		_ = stdoutR.Close() //nolint:errcheck // best-effort cleanup on start failure

		t.Fatalf("start MCP binary: %v", err)
	}

	waitDone := make(chan error, 1)

	go func() {
		waitDone <- cmd.Wait()
	}()

	return &mcpSubprocess{
		cmd:      cmd,
		stdinW:   stdinW,
		stdoutR:  stdoutR,
		stderr:   &stderr,
		waitDone: waitDone,
	}
}

// TestMCPExitCode_SIGINTCancelsInFlightSearch verifies that sending SIGINT to
// the MCP server subprocess while a search request is in flight and stdin
// remains open immediately cancels the upstream HTTP request and exits cleanly
// with code 0 well before SEARXNG_TIMEOUT.
func TestMCPExitCode_SIGINTCancelsInFlightSearch(t *testing.T) {
	t.Parallel()

	binPath, cleanup := buildTestBinary(t)
	defer cleanup()

	mockServer, reqStarted, reqCanceled := newBlockingSearchServer(t)

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()

	proc := startMCPSubprocess(ctx, t, binPath, mockServer.URL)

	var (
		processWaited bool
		callDone      <-chan error
	)

	t.Cleanup(func() {
		if !processWaited && proc.cmd.Process != nil {
			_ = proc.cmd.Process.Kill() //nolint:errcheck // best-effort cleanup
		}

		_ = proc.stdinW.Close()  //nolint:errcheck // best-effort cleanup
		_ = proc.stdoutR.Close() //nolint:errcheck // best-effort cleanup

		if callDone != nil {
			t.Logf("cleanup call result: %v", <-callDone)
		}

		if !processWaited {
			t.Logf("cleanup subprocess wait: %v", <-proc.waitDone)
		}
	})

	clientSession, callDone := startBlockingSearchCall(
		ctx, t, proc.stdoutR, proc.stdinW, "sigint inflight test",
	)

	waitForSignalChan(t, reqStarted, "search HTTP request to enter in-flight state")

	// Send SIGINT while stdinW remains open.
	signalStart := time.Now()

	err := proc.cmd.Process.Signal(syscall.SIGINT)
	if err != nil {
		t.Fatalf("send SIGINT: %v", err)
	}

	waitForSignalChan(t, reqCanceled, "upstream HTTP request cancellation after SIGINT")

	waitErr := waitForErrChan(t, proc.waitDone, "MCP process exit after SIGINT with stdin open")
	processWaited = true

	if waitErr != nil {
		t.Fatalf("process exited with error after SIGINT: %v, want exit code 0\nstderr:\n%s",
			waitErr, proc.stderr.String())
	}

	if elapsed := time.Since(signalStart); elapsed >= mcpTestHTTPTimeout/2 {
		t.Fatalf("SIGINT shutdown took %v, expected prompt exit well below HTTP timeout %v",
			elapsed, mcpTestHTTPTimeout)
	}

	_ = clientSession.Close() //nolint:errcheck // session already closed after child exit

	callErr := waitForErrChan(t, callDone, "client CallTool goroutine to exit")
	callDone = nil

	t.Logf("client CallTool exited after SIGINT: %v", callErr)
}
