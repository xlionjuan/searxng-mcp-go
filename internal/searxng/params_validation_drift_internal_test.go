package searxng

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func findParam(t *testing.T, name string) ParamDef {
	t.Helper()

	for _, p := range SearchParams {
		if p.Name == name {
			return p
		}
	}

	t.Fatalf("SearchParams does not contain %q", name)

	return ParamDef{}
}

// TestSearchParamsBoundsAgreeWithValidators verifies that ParamDef defaults,
// enums, and runtime validator bounds/messages stay aligned with shared constants.
func TestSearchParamsBoundsAgreeWithValidators(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		paramName   string
		wantDefault string
		valid       []int
		invalid     []int
		validate    func(int) error
		wantErrSub  string
	}{
		{
			name:        "safesearch",
			paramName:   "safesearch",
			wantDefault: strconv.Itoa(MinSafeSearch),
			valid:       []int{MinSafeSearch, MaxSafeSearch},
			invalid:     []int{MinSafeSearch - 1, MaxSafeSearch + 1},
			validate:    validateSafesearch,
			wantErrSub: strconv.Itoa(MinSafeSearch) + " off, " +
				strconv.Itoa(MinSafeSearch+1) + " moderate, or " +
				strconv.Itoa(MaxSafeSearch) + " strict",
		},
		{
			name:        "pageno",
			paramName:   "pageno",
			wantDefault: strconv.Itoa(MinPageno),
			valid:       []int{MinPageno},
			invalid:     []int{MinPageno - 1},
			validate:    func(v int) error { return validatePagination(&v, nil) },
		},
		{
			name:        "limit",
			paramName:   "limit",
			wantDefault: strconv.Itoa(DefaultResultLimit),
			valid:       []int{MinResultLimit, MaxResultLimit},
			invalid:     []int{MinResultLimit - 1, MaxResultLimit + 1},
			validate:    func(v int) error { return validatePagination(nil, &v) },
			wantErrSub:  "between " + strconv.Itoa(MinResultLimit) + " and " + strconv.Itoa(MaxResultLimit),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := findParam(t, tt.paramName)
			if p.Default != tt.wantDefault {
				t.Errorf("%s Default = %q, want %q", tt.paramName, p.Default, tt.wantDefault)
			}

			for _, v := range tt.valid {
				err := tt.validate(v)
				if err != nil {
					t.Errorf("%s(%d) = %v, want nil", tt.name, v, err)
				}
			}

			for _, v := range tt.invalid {
				err := tt.validate(v)
				if err == nil {
					t.Errorf("%s(%d) = nil, want error", tt.name, v)
				} else if tt.wantErrSub != "" && !strings.Contains(err.Error(), tt.wantErrSub) {
					t.Errorf("%s(%d) error %q missing %q", tt.name, v, err.Error(), tt.wantErrSub)
				}
			}
		})
	}
}

// TestSearchParamsTimeRangeContract guards the time_range enum, validator
// agreement, error message, and ValidTimeRanges defensive copy behavior.
func TestSearchParamsTimeRangeContract(t *testing.T) {
	t.Parallel()

	p := findParam(t, "time_range")

	want := append([]string{""}, ValidTimeRanges()...)
	if !slices.Equal(p.Enum, want) {
		t.Fatalf("time_range Enum = %v, want %v", p.Enum, want)
	}

	for _, v := range want {
		err := validateTimeRange(v)
		if err != nil {
			t.Errorf("validateTimeRange(%q) = %v, want nil", v, err)
		}
	}

	err := validateTimeRange("definitely-not-a-range")

	wantSubstr := strings.Join(ValidTimeRanges(), ", ")
	if err == nil || !strings.Contains(err.Error(), wantSubstr) {
		t.Errorf("validateTimeRange(invalid) = %v, want error containing %q", err, wantSubstr)
	}

	ranges := ValidTimeRanges()
	original := ranges[0]
	ranges[0] = "mutated"

	if got := ValidTimeRanges()[0]; got != original {
		t.Fatalf("ValidTimeRanges() returned shared state: got %q, want %q", got, original)
	}
}

// TestSearchArgsFieldsMatchSearchParams ensures every SearchParams entry has a
// matching json-tagged field in SearchArgs, and vice versa.
func TestSearchArgsFieldsMatchSearchParams(t *testing.T) {
	t.Parallel()

	argsFieldTags := make(map[string]bool)

	for field := range reflect.TypeFor[SearchArgs]().Fields() {
		tag, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if tag != "" {
			argsFieldTags[tag] = true
		}
	}

	paramNames := make(map[string]bool, len(SearchParams))
	for _, p := range SearchParams {
		paramNames[p.Name] = true
		if !argsFieldTags[p.Name] {
			t.Errorf("SearchParams has %q but SearchArgs has no json tag %q", p.Name, p.Name)
		}
	}

	for tag := range argsFieldTags {
		if !paramNames[tag] {
			t.Errorf("SearchArgs has json tag %q but SearchParams has no entry for it", tag)
		}
	}
}

// TestSearchArgsDefaultLimit guards NewSearchArgs and ApplyDefaults limit defaulting.
func TestSearchArgsDefaultLimit(t *testing.T) {
	t.Parallel()

	args := NewSearchArgs("test")
	if args.Limit == nil || *args.Limit != DefaultResultLimit {
		t.Fatalf("NewSearchArgs().Limit = %v, want %d", args.Limit, DefaultResultLimit)
	}

	if args.Pageno != nil {
		t.Fatal("NewSearchArgs().Pageno = non-nil, want nil")
	}

	empty := &SearchArgs{Query: "test"}
	empty.ApplyDefaults()

	if empty.Limit == nil || *empty.Limit != DefaultResultLimit {
		t.Fatalf("ApplyDefaults() Limit = %v, want %d", empty.Limit, DefaultResultLimit)
	}

	limit := 7
	preset := &SearchArgs{Query: "test", Limit: &limit}
	preset.ApplyDefaults()

	if preset.Limit != &limit {
		t.Fatalf("ApplyDefaults() replaced explicit Limit pointer %v with %v", &limit, preset.Limit)
	}
}

// TestParamDefJSONSchema locks the translation contract for ParamDef.JSONSchema,
// including shared defaults and length/byte-limit metadata.
func TestParamDefJSONSchema(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		wantType    any
		wantKeys    []string
		wantDefault any
	}{
		{name: "query", wantType: "string", wantKeys: []string{"type", "description", "maxLength"}},
		{
			name: "language", wantType: "string",
			wantKeys: []string{"type", "description", "maxLength", "default"}, wantDefault: "",
		},
		{
			name: "safesearch", wantType: "integer",
			wantKeys:    []string{"type", "description", "default", "minimum", "maximum"},
			wantDefault: MinSafeSearch,
		},
		{name: "time_range", wantType: "string", wantKeys: []string{"type", "description", "enum"}},
		{name: "categories", wantType: "string", wantKeys: []string{"type", "description", "examples"}},
		{
			name: "pageno", wantType: []string{"null", "integer"},
			wantKeys: []string{"type", "description", "default", "minimum"}, wantDefault: MinPageno,
		},
		{
			name: "limit", wantType: "integer",
			wantKeys:    []string{"type", "description", "default", "minimum", "maximum"},
			wantDefault: DefaultResultLimit,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := findParam(t, tt.name).JSONSchema()
			if !reflect.DeepEqual(got["type"], tt.wantType) {
				t.Errorf("type = %v (%T), want %v (%T)", got["type"], got["type"], tt.wantType, tt.wantType)
			}

			for _, key := range tt.wantKeys {
				if _, ok := got[key]; !ok {
					t.Errorf("missing key %q", key)
				}
			}

			if tt.wantDefault != nil && !reflect.DeepEqual(got["default"], tt.wantDefault) {
				t.Errorf("default = %v (%T), want %v (%T)", got["default"], got["default"], tt.wantDefault, tt.wantDefault)
			}
		})
	}
}

func TestParamDefLengthDocumentation(t *testing.T) {
	t.Parallel()

	wantCSVBytes := fmt.Sprintf("%d bytes", MaxCSVInputBytes)
	wantCSVDesc := fmt.Sprintf("%d UTF-8 bytes", MaxCSVInputBytes)

	for _, name := range []string{"categories", "engines"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			p := findParam(t, name)
			schema := p.JSONSchema()

			desc, ok := schema["description"].(string)
			if !ok {
				t.Fatalf("%s JSON Schema description has unexpected type %T", name, schema["description"])
			}

			if !strings.Contains(p.Description, wantCSVDesc) || !strings.Contains(desc, wantCSVDesc) {
				t.Errorf("%s description missing %q", name, wantCSVDesc)
			}

			if !strings.Contains(p.CLIHelp, wantCSVBytes) {
				t.Errorf("%s CLIHelp = %q, want %q", name, p.CLIHelp, wantCSVBytes)
			}

			if _, ok := schema["maxLength"]; ok {
				t.Errorf("%s JSON Schema unexpectedly contains maxLength for a byte limit", name)
			}
		})
	}
}

func TestParamDefLanguageLengthDocumentation(t *testing.T) {
	t.Parallel()

	p := findParam(t, "language")
	if p.MaxLength == nil || *p.MaxLength != MaxLanguageLength {
		t.Fatalf("language MaxLength = %v, want %d", p.MaxLength, MaxLanguageLength)
	}

	if got, ok := p.JSONSchema()["maxLength"].(int); !ok || got != MaxLanguageLength {
		t.Fatalf("language schema maxLength = %v, want %d", p.JSONSchema()["maxLength"], MaxLanguageLength)
	}

	wantDesc := fmt.Sprintf("Maximum %d runes for the full value", MaxLanguageLength)

	wantHelp := fmt.Sprintf("[max %d runes]", MaxLanguageLength)
	if !strings.Contains(p.Description, wantDesc) || !strings.Contains(p.CLIHelp, wantHelp) {
		t.Errorf("language docs missing %q or %q", wantDesc, wantHelp)
	}
}

// TestParamDefFlagDefault locks the translation contract for ParamDef.FlagDefault.
func TestParamDefFlagDefault(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		param   ParamDef
		wantVal any
		wantErr bool
	}{
		{name: "string query", param: findParam(t, "query"), wantVal: ""},
		{name: "string language", param: findParam(t, "language"), wantVal: ""},
		{name: "int safesearch", param: findParam(t, "safesearch"), wantVal: MinSafeSearch},
		{name: "int pageno", param: findParam(t, "pageno"), wantVal: MinPageno},
		{name: "int limit", param: findParam(t, "limit"), wantVal: DefaultResultLimit},
		{name: "unknown go type", param: ParamDef{Name: "bad", GoType: "float64", Default: "1.5"}, wantErr: true},
		{name: "int unparseable default", param: ParamDef{Name: "badint", GoType: "int", Default: "nope"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := tt.param.FlagDefault()
			if tt.wantErr {
				if err == nil {
					t.Fatal("FlagDefault() = nil, want error")
				}

				return
			}

			if err != nil || got != tt.wantVal {
				t.Errorf("FlagDefault() = %v (%T), %v; want %v (%T), nil", got, got, err, tt.wantVal, tt.wantVal)
			}
		})
	}
}

// TestParamDefCLIHelpLine locks the output format for ParamDef.CLIHelpLine.
func TestParamDefCLIHelpLine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		wantPrefix string
	}{
		{name: "query", wantPrefix: "  --query string"},
		{name: "safesearch", wantPrefix: "  --safesearch 0-2"},
		{name: "pageno", wantPrefix: "  --pageno N"},
		{name: "limit", wantPrefix: "  --limit N"},
		{name: "categories", wantPrefix: "  --categories CAT"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := findParam(t, tt.name)
			got := p.CLIHelpLine()

			if !strings.HasPrefix(got, tt.wantPrefix) {
				t.Errorf("CLIHelpLine() = %q, want prefix %q", got, tt.wantPrefix)
			}

			if !strings.HasSuffix(got, p.CLIHelp) {
				t.Errorf("CLIHelpLine() = %q, want suffix %q", got, p.CLIHelp)
			}

			minLen := len("  --" + p.Name + " " + p.CLIType + " ")
			if len(got) < minLen {
				t.Errorf("CLIHelpLine() length = %d, want at least %d", len(got), minLen)
			}
		})
	}
}
