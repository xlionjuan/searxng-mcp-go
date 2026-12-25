// Package main implements a SearXNG MCP server and CLI tool
// that provides web search capabilities via the SearXNG meta-search engine.
package main

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"searxng-mcp-go/internal/searxng"
)

var (
	version = "v1.8.3"
	commit  = "none"
	date    = "unknown"
)

var (
	errArgumentParseFailed   = errors.New("failed to parse arguments")
	errSearXNGURLRequiredCLI = errors.New(
		"SearXNG_URL is required: set SEARXNG_URL environment variable or --searxng-url flag",
	)
	errSearXNGURLRequiredMCP = errors.New(
		"SearXNG_URL is required: set SEARXNG_URL environment variable",
	)
	errUnexpectedFlagType = errors.New("registered search flag has unexpected type")
)

// Process exit codes. CLI failures exit with exitCodeCLIError; MCP mode
// failures (stdin validation, server startup/run) exit with exitCodeMCPError
// to match the documented contract in cli.go's "EXIT CODES" section.
const (
	exitCodeCLIError = 1
	exitCodeMCPError = 2
)

// CLI flag names that are referenced in multiple places (registration,
// fs.Visit optional-field detection, and the data-driven config table) so
// each flag name is single-sourced instead of a duplicated literal.
const (
	flagNamePageno           = "pageno"
	flagNameLimit            = "limit"
	flagNameTimeout          = "timeout"
	flagNameMaxRetries       = "max-retries"
	flagNameAllowGETFallback = "allow-get-fallback"
)

// ============================================================================

// errParamDefaultNotInt is the sentinel error wrapped into the panic value
// raised when a ParamDef declares GoType "int" with a Default string that
// does not parse as an integer. Defaults are compile-time constants today,
// so a non-int default indicates a programming error; failing fast at
// flag-registration time is preferable to silently using 0 (which would be
// a surprise at runtime). Wrapping keeps the panic value errors.Is-checkable.
var errParamDefaultNotInt = errors.New("registerFlags: ParamDef has unparseable int default")

// CLIFlags holds parsed CLI flag values.
type CLIFlags struct {
	Query                    string
	JSON                     bool
	Help                     bool
	Version                  bool
	SearXNGURL               string
	Language                 string
	SafeSearch               int
	TimeRange                string
	Categories               string
	Engines                  string
	Pageno                   *int
	Limit                    *int
	Debug                    bool
	Timeout                  *time.Duration
	MaxRetries               *int
	AllowGETFallback         bool
	AllowGETFallbackExplicit bool
}

// parseArgs parses command-line arguments and returns the mode, flags, and positional arguments.
// Any supplied arguments route the process into CLI mode; otherwise the server runs in MCP mode.
// Flags are accepted anywhere before or after positional args, matching the current CLI behavior.
func parseArgs(args []string) (bool, *CLIFlags, []string, error) {
	var (
		flags      CLIFlags
		pageno     int
		limit      int
		timeout    time.Duration
		maxRetries int
	)

	// Build the FlagSet first so we can use Lookup to determine whether a
	// flag takes a value (via the IsBoolFlag interface) during the
	// interleaved scan, avoiding the need to hard-code a parallel map.
	fs := registerFlags(&flags, &pageno, &limit, &timeout, &maxRetries)
	flagArgs, positionalArgs := extractPositionalArgs(args, fs)

	err := fs.Parse(flagArgs)
	if err != nil {
		return false, nil, nil, fmt.Errorf("%w: %w", errArgumentParseFailed, err)
	}

	// Only flags that were explicitly set get a non-nil pointer; unset flags
	// remain nil so downstream code (getConfig) can distinguish "not provided"
	// from "provided-but-equal-to-default".
	fs.Visit(func(fl *flag.Flag) {
		switch fl.Name {
		case flagNamePageno:
			flags.Pageno = &pageno
		case flagNameLimit:
			flags.Limit = &limit
		case flagNameTimeout:
			flags.Timeout = &timeout
		case flagNameMaxRetries:
			flags.MaxRetries = &maxRetries
		case flagNameAllowGETFallback:
			flags.AllowGETFallbackExplicit = true
		}
	})

	if flags.Limit == nil {
		flags.Limit = new(searxng.DefaultResultLimit)
	}

	return len(args) > 0, &flags, positionalArgs, nil
}

func registerFlags(
	flags *CLIFlags, pageno, limit *int, timeout *time.Duration, maxRetries *int,
) *flag.FlagSet {
	fs := flag.NewFlagSet("searxng-mcp-go", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}

	fs.BoolVar(&flags.JSON, "json", false, "Output results as JSON (CLI mode)")
	fs.BoolVar(&flags.Help, "help", false, "Show this help message")
	fs.BoolVar(&flags.Help, "h", false, "Show this help message (shorthand)")
	fs.BoolVar(&flags.Version, "version", false, "Show version information")
	fs.StringVar(&flags.SearXNGURL, "searxng-url", "", "SearXNG URL (can also be set via SEARXNG_URL env var)")
	fs.BoolVar(&flags.Debug, "debug", false,
		"Enable verbose HTTP request/response logging (can also be set via DEBUG=1 env var)")
	fs.DurationVar(
		timeout,
		flagNameTimeout,
		searxng.DefaultTimeout,
		"HTTP client timeout (e.g., 8s); must be positive; overrides SEARXNG_TIMEOUT env var",
	)
	fs.IntVar(
		maxRetries,
		flagNameMaxRetries,
		searxng.DefaultMaxRetries,
		"Max retries after initial search attempt; overrides SEARXNG_MAX_RETRIES env var",
	)
	fs.BoolVar(
		&flags.AllowGETFallback,
		flagNameAllowGETFallback,
		false,
		"Enable POST→GET fallback for 405/501 responses (CLI mode); overrides SEARXNG_ALLOW_GET_FALLBACK env var",
	)

	stringTargets := map[string]*string{
		"query":      &flags.Query,
		"language":   &flags.Language,
		"time_range": &flags.TimeRange,
		"categories": &flags.Categories,
		"engines":    &flags.Engines,
	}
	intTargets := map[string]*int{
		"safesearch":   &flags.SafeSearch,
		flagNamePageno: pageno,
		flagNameLimit:  limit,
	}

	// Register search parameters from the shared table.
	// Note: "query" is also used as a positional argument in CLI mode.
	for _, param := range searxng.SearchParams {
		registerSearchParam(fs, param, stringTargets, intTargets)
	}

	return fs
}

func registerSearchParam(
	fs *flag.FlagSet, param searxng.ParamDef,
	stringTargets map[string]*string, intTargets map[string]*int,
) {
	defaultVal, err := param.FlagDefault()
	if err != nil {
		panic(fmt.Errorf("%w (name=%q goType=%q default=%q): %w",
			errParamDefaultNotInt, param.Name, param.GoType, param.Default, err))
	}

	switch val := defaultVal.(type) {
	case string:
		if target, ok := stringTargets[param.Name]; ok {
			fs.StringVar(target, param.Name, val, param.Description)

			return
		}

		fs.String(param.Name, val, param.Description)
	case int:
		if target, ok := intTargets[param.Name]; ok {
			fs.IntVar(target, param.Name, val, param.Description)

			return
		}

		fs.Int(param.Name, val, param.Description)
	default:
		panic(fmt.Errorf("%w: %s has unexpected default type %T",
			errUnexpectedFlagType, param.Name, val))
	}
}

func extractPositionalArgs(args []string, fs *flag.FlagSet) ([]string, []string) {
	// Interleaved scan: extract flag tokens (with their values) while
	// collecting positional args. Flags are accepted before or after
	// positional arguments and are passed to fs.Parse() afterwards.
	flagArgs := make([]string, 0, len(args))
	positionalArgs := make([]string, 0, len(args))

	for idx := 0; idx < len(args); idx++ {
		arg := args[idx]
		if arg == "--" {
			// Everything after -- is positional (standard convention).
			positionalArgs = append(positionalArgs, args[idx+1:]...)

			break
		}

		if !strings.HasPrefix(arg, "-") {
			positionalArgs = append(positionalArgs, arg)

			continue
		}

		flagArgs = append(flagArgs, arg)

		// Consult the FlagSet to decide whether this flag expects a value.
		// Bool flags (-h, --help, --json, --version, --debug) do not consume
		// the next token; all other flags do.
		name := strings.TrimLeft(arg, "-")
		if fl := fs.Lookup(name); fl != nil {
			boolFlag, ok := fl.Value.(interface{ IsBoolFlag() bool })
			if !ok || !boolFlag.IsBoolFlag() {
				if idx+1 < len(args) {
					idx++
					flagArgs = append(flagArgs, args[idx])
				}
			}
		}
	}

	return flagArgs, positionalArgs
}

// ============================================================================
// Main Entry Point
// ============================================================================

// printError writes an error with ANSI color unless the environment requests plain output.
func printError(err error, out io.Writer) {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		fmt.Fprintf(out, "ERROR: %v\n", err) //nolint:errcheck // best-effort write to stderr

		return
	}

	fmt.Fprintf(out, "\033[31mERROR: %v\033[0m\n", err) //nolint:errcheck // best-effort write to stderr
}

// printParseError writes an error message followed by CLI help text to w.
func printParseError(err error, w io.Writer) {
	printError(err, w)
	fmt.Fprintln(w) //nolint:errcheck // best-effort write to stderr
	printCLIHelp(w)
}

func main() {
	isCLIMode, flags, positionalArgs, err := parseArgs(os.Args[1:])
	if err != nil {
		printParseError(err, os.Stderr)
		os.Exit(exitCodeCLIError)
	}

	// Enable debug mode via --debug flag or DEBUG=1 env var
	debug := flags.Debug || os.Getenv("DEBUG") == "1"
	if debug {
		slog.SetLogLoggerLevel(slog.LevelDebug)
		slog.Debug("debug mode enabled", "version", version)
		slog.Warn("debug mode logs search queries and HTTP requests in plain text; avoid sensitive searches")
	}

	if isCLIMode {
		err = runCLIMode(debug, flags, positionalArgs)
		if err != nil {
			slog.Error("CLI error", "error", err)
			os.Exit(exitCodeCLIError)
		}

		return
	}

	mcpStdin, err := prepareMCPStdin(os.Stdin)
	if err != nil {
		printError(err, os.Stderr)
		os.Exit(exitCodeMCPError)
	}

	err = runMCPMode(debug, flags, mcpStdin)
	if err != nil {
		slog.Error("MCP server error", "error", err)
		os.Exit(exitCodeMCPError)
	}
}

// configSource represents one configurable setting with env-var fallback and
// CLI-flag override. Each source is a row in a single loop inside getConfig;
// adding a new configurable field means one new row, not branches in three
// places. The shared warn-and-ignore handler is warnInvalidConfigEntry.
type configSource[T any] struct {
	envVar   string
	flagName string
	getFlag  func(*CLIFlags) *T
	parseEnv func(string) (T, error)
	setValue func(*searxng.Config, T) error
}

func (cs configSource[T]) apply(cfg *searxng.Config, flags *CLIFlags) error {
	// Phase 1: CLI flag override (takes precedence over env var; when explicitly
	// set, skip reading, warning about, or validating the overridden env var).
	if ptr := cs.getFlag(flags); ptr != nil {
		err := cs.setValue(cfg, *ptr)
		if err != nil {
			return fmt.Errorf("invalid --%s value: %w", cs.flagName, err)
		}

		return nil
	}

	// Phase 2: environment variable fallback.
	if envStr, ok := os.LookupEnv(cs.envVar); ok {
		val, err := cs.parseEnv(envStr)
		if err != nil {
			warnInvalidConfigEntry(cs.envVar, envStr, err)
		} else {
			err = cs.setValue(cfg, val)
			if err != nil {
				return fmt.Errorf("invalid %s value %q: %w", cs.envVar, envStr, err)
			}
		}
	}

	return nil
}

func warnInvalidConfigEntry[T any](source string, value T, err error) {
	slog.Warn("invalid configuration value from "+source+", ignoring",
		"value", value, "error", err)
}

var errMustBe01 = errors.New("must be 0 or 1")

// boolFromString parses a boolean from "1"/"0" environment variable string.
func boolFromString(s string) (bool, error) {
	switch s {
	case "1":
		return true, nil
	case "0":
		return false, nil
	default:
		return false, errMustBe01
	}
}

// configSources is the single loop table for getConfig. Each row wires one
// configurable setting: flag override (skipping env) → env var fallback.
var configSources = []func(*searxng.Config, *CLIFlags) error{
	configSource[time.Duration]{
		envVar:   "SEARXNG_TIMEOUT",
		flagName: flagNameTimeout,
		getFlag:  func(f *CLIFlags) *time.Duration { return f.Timeout },
		parseEnv: time.ParseDuration,
		setValue: (*searxng.Config).SetTimeout,
	}.apply,
	configSource[int]{
		envVar:   "SEARXNG_MAX_RETRIES",
		flagName: flagNameMaxRetries,
		getFlag:  func(f *CLIFlags) *int { return f.MaxRetries },
		parseEnv: strconv.Atoi,
		setValue: (*searxng.Config).SetMaxRetries,
	}.apply,
	configSource[bool]{
		envVar:   "SEARXNG_ALLOW_GET_FALLBACK",
		flagName: flagNameAllowGETFallback,
		getFlag:  allowGetFallbackFlagPtr,
		parseEnv: boolFromString,
		setValue: func(cfg *searxng.Config, v bool) error {
			cfg.AllowGETFallback = v

			return nil
		},
	}.apply,
}

func allowGetFallbackFlagPtr(flags *CLIFlags) *bool {
	if flags.AllowGETFallbackExplicit {
		return &flags.AllowGETFallback
	}

	return nil
}

// getConfig builds a Config from defaults, env vars, and CLI flags.
// Precedence: default → env var → CLI flag override.
func getConfig(flags *CLIFlags, isCLIMode bool) (*searxng.Config, error) {
	cfg := searxng.DefaultConfig()

	// URL is handled separately because it is required and has no
	// per-env-var setter (it is a plain string assignment).
	searxngURL := cmp.Or(flags.SearXNGURL, os.Getenv("SEARXNG_URL"))
	if searxngURL == "" {
		if isCLIMode {
			return nil, errSearXNGURLRequiredCLI
		}

		return nil, errSearXNGURLRequiredMCP
	}

	cfg.SearXNGURL = searxngURL

	// Apply the data-driven config sources (flag override → env fallback).
	var errs error

	for _, apply := range configSources {
		errs = errors.Join(errs, apply(cfg, flags))
	}

	if errs != nil {
		return nil, errs
	}

	// Lightweight final validation. By this point each setter has already
	// rejected invalid individual values, so Validate primarily serves as a
	// cross-field consistency check (none today) and a safety net.
	err := cfg.Validate()
	if err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	return cfg, nil
}
