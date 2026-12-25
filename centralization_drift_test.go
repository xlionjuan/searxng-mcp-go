package main

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"searxng-mcp-go/internal/searxng"
)

// TestCLIHelpDerivesFromConstants verifies that CLI help text renders shared
// defaults and bounds from searxng constants rather than hardcoded literals.
func TestCLIHelpDerivesFromConstants(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	printCLIHelp(&buf)
	output := buf.String()

	tests := []struct {
		name string
		want string
	}{
		{name: "timeout default", want: "[default: " + searxng.DefaultTimeout.String() + "]"},
		{name: "max retries default", want: "[default: " + strconv.Itoa(searxng.DefaultMaxRetries) + "]"},
		{name: "limit default", want: "[default: " + strconv.Itoa(searxng.DefaultResultLimit) + "]"},
		{
			name: "limit range",
			want: "(" + strconv.Itoa(searxng.MinResultLimit) + "-" + strconv.Itoa(searxng.MaxResultLimit) + ")",
		},
		{name: "language max runes", want: "[max " + strconv.Itoa(searxng.MaxLanguageLength) + " runes]"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if !strings.Contains(output, tt.want) {
				t.Errorf("CLI help missing %q", tt.want)
			}
		})
	}
}

// TestMCPSearchSchemaDerivesFromConstants verifies that the generated MCP JSON
// Schema mirrors the shared searxng bounds, defaults, descriptions, and enums.
func TestMCPSearchSchemaDerivesFromConstants(t *testing.T) {
	t.Parallel()

	props := requireSearchSchemaProps(t)

	limitRange := "(" + strconv.Itoa(searxng.MinResultLimit) + "-" + strconv.Itoa(searxng.MaxResultLimit) + ")"
	langMaxDesc := "Maximum " + strconv.Itoa(searxng.MaxLanguageLength) + " runes for the full value"

	tests := []struct {
		name     string
		prop     string
		wantNums map[string]float64
		wantDesc string
		wantEnum []string
	}{
		{
			name: "limit",
			prop: "limit",
			wantNums: map[string]float64{
				"minimum": float64(searxng.MinResultLimit),
				"maximum": float64(searxng.MaxResultLimit),
				"default": float64(searxng.DefaultResultLimit),
			},
			wantDesc: limitRange,
		},
		{
			name: "safesearch",
			prop: "safesearch",
			wantNums: map[string]float64{
				"minimum": float64(searxng.MinSafeSearch),
				"maximum": float64(searxng.MaxSafeSearch),
				"default": float64(searxng.MinSafeSearch),
			},
		},
		{
			name: "pageno",
			prop: "pageno",
			wantNums: map[string]float64{
				"minimum": float64(searxng.MinPageno),
				"default": float64(searxng.MinPageno),
			},
		},
		{
			name:     "language",
			prop:     "language",
			wantNums: map[string]float64{"maxLength": float64(searxng.MaxLanguageLength)},
			wantDesc: langMaxDesc,
		},
		{
			name:     "time_range",
			prop:     "time_range",
			wantEnum: append([]string{""}, searxng.ValidTimeRanges()...),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			raw, ok := props[tt.prop].(map[string]any)
			if !ok {
				t.Fatalf("schema missing %s property", tt.prop)
			}

			for field, want := range tt.wantNums {
				verifyJSONNumber(t, raw, field, want)
			}

			if tt.wantDesc != "" {
				desc, ok := raw["description"].(string)
				if !ok || !strings.Contains(desc, tt.wantDesc) {
					t.Errorf("%s description %q missing %q", tt.prop, desc, tt.wantDesc)
				}
			}

			if tt.wantEnum != nil {
				verifyStringEnum(t, raw, tt.prop, tt.wantEnum)
			}
		})
	}
}

// TestParseArgsDefaultLimitMatchesConstant guards the CLI defaulting policy
// so omitted --limit stays aligned with searxng.DefaultResultLimit.
func TestParseArgsDefaultLimitMatchesConstant(t *testing.T) {
	t.Parallel()

	_, flags, _, err := parseArgs([]string{"test query"})
	if err != nil {
		t.Fatalf("parseArgs() error = %v", err)
	}

	if flags.Limit == nil || *flags.Limit != searxng.DefaultResultLimit {
		t.Fatalf("parseArgs Limit = %v, want %d (DefaultResultLimit)", flags.Limit, searxng.DefaultResultLimit)
	}
}

func requireSearchSchemaProps(t *testing.T) map[string]any {
	t.Helper()

	data, err := buildSearchSchema()
	if err != nil {
		t.Fatalf("buildSearchSchema() error = %v", err)
	}

	var schema map[string]any

	err = json.Unmarshal(data, &schema)
	if err != nil {
		t.Fatalf("failed to parse schema: %v", err)
	}

	props, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("schema properties has unexpected type %T", schema["properties"])
	}

	return props
}

func verifyJSONNumber(t *testing.T, raw map[string]any, field string, want float64) {
	t.Helper()

	num, ok := raw[field].(float64)
	if !ok || num != want {
		t.Errorf("schema %q = %v (%T), want %v", field, raw[field], raw[field], want)
	}
}

func verifyStringEnum(t *testing.T, raw map[string]any, prop string, want []string) {
	t.Helper()

	rawEnum, ok := raw["enum"].([]any)
	if !ok {
		t.Fatalf("%s enum has unexpected type %T", prop, raw["enum"])
	}

	got := make([]string, len(rawEnum))
	for i, v := range rawEnum {
		s, ok := v.(string)
		if !ok {
			t.Fatalf("%s enum[%d] has unexpected type %T", prop, i, v)
		}

		got[i] = s
	}

	if !slices.Equal(got, want) {
		t.Errorf("%s enum = %v, want %v", prop, got, want)
	}
}
