package searxng

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"testing"

	"searxng-mcp-go/internal/testhelper"
)

// loadSearchResponse loads a SearchResponse from a JSON fixture in testdata/.
func loadSearchResponse(tb testing.TB, fixture string, wantResultCount int) *SearchResponse {
	tb.Helper()

	var resp SearchResponse

	path := "../../testdata/" + fixture
	testhelper.RequireSearchResponseFixture(tb, path, wantResultCount, true)
	testhelper.LoadJSONFixture(tb, path, &resp)

	return &resp
}

// ============================================================================
// JSON Unmarshal Benchmarks
// ============================================================================

func BenchmarkJSONUnmarshal(b *testing.B) {
	testhelper.RequireSearchResponseFixture(b, "../../testdata/sample_response.json", 10, false)

	data := testhelper.ReadFixture(b, "../../testdata/sample_response.json")

	b.ReportAllocs()

	for b.Loop() {
		var resp SearchResponse

		err := json.Unmarshal(data, &resp)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkJSONUnmarshalLarge(b *testing.B) {
	testhelper.RequireSearchResponseFixture(b, "../../testdata/large_response_100.json", 100, true)

	data := testhelper.ReadFixture(b, "../../testdata/large_response_100.json")

	b.ReportAllocs()

	for b.Loop() {
		var resp SearchResponse

		err := json.Unmarshal(data, &resp)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// ============================================================================
// MarshalJSON Benchmarks
// ============================================================================

func BenchmarkMarshalJSON(b *testing.B) {
	resp := loadSearchResponse(b, "large_response_10.json", 10)

	b.ReportAllocs()

	for b.Loop() {
		_, err := resp.MarshalJSON()
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMarshalJSONLarge(b *testing.B) {
	resp := loadSearchResponse(b, "large_response_100.json", 100)

	b.ReportAllocs()

	for b.Loop() {
		_, err := resp.MarshalJSON()
		if err != nil {
			b.Fatal(err)
		}
	}
}

// Standard json.Marshal for comparison.
func BenchmarkStdMarshalJSON(b *testing.B) {
	resp := loadSearchResponse(b, "large_response_10.json", 10)

	type stdSearchResponse SearchResponse

	stdResp := stdSearchResponse(*resp)

	b.ReportAllocs()

	for b.Loop() {
		_, err := json.Marshal(stdResp)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkUnescapeIfNeeded(b *testing.B) {
	inputs := []string{
		"Simple string without entities",
		"String with &amp; &lt; &gt; entities",
		"&quot;Quoted&quot; &apos;text&apos; here",
		"a]normal string",
	}

	b.ReportAllocs()

	for _, input := range inputs {
		b.Run(fmt.Sprintf("len_%d", len(input)), func(b *testing.B) {
			for b.Loop() {
				_ = UnescapeIfNeeded(input)
			}
		})
	}
}

// ============================================================================
// Validation Benchmarks
// ============================================================================

func BenchmarkValidateSearchArgs(b *testing.B) {
	pageno := 1
	args := &SearchArgs{
		Query:      "golang programming",
		Language:   "en",
		SafeSearch: 0,
		TimeRange:  "month",
		Categories: "general,it",
		Engines:    "google,bing",
		Pageno:     &pageno,
	}

	b.ReportAllocs()

	for b.Loop() {
		_, err := ValidateSearchArgs(args)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkValidateSearchArgsMinimal(b *testing.B) {
	args := &SearchArgs{Query: "test"}

	b.ReportAllocs()

	for b.Loop() {
		_, err := ValidateSearchArgs(args)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// ============================================================================
// isHTMLResponse Benchmarks
// ============================================================================

func BenchmarkIsHTMLResponseSmallJSONBody(b *testing.B) {
	body := []byte(`{"query": "test"}`)

	b.ReportAllocs()

	for b.Loop() {
		_ = isHTMLResponse("application/json", body)
	}
}

func BenchmarkIsHTMLResponseLargeBody(b *testing.B) {
	body := make([]byte, MaxResponseBodySize)
	for i := range body {
		body[i] = 'x'
	}

	b.ReportAllocs()
	b.SetBytes(MaxResponseBodySize)

	for b.Loop() {
		_ = isHTMLResponse("application/json", body)
	}
}

func BenchmarkIsHTMLResponseLargeHTML(b *testing.B) {
	body := make([]byte, MaxResponseBodySize)
	copy(body, "<!DOCTYPE html>")

	for i := 15; i < len(body); i++ {
		body[i] = 'x'
	}

	b.ReportAllocs()
	b.SetBytes(MaxResponseBodySize)

	for b.Loop() {
		_ = isHTMLResponse("text/plain", body)
	}
}

// ============================================================================
// Normalize Response Benchmarks (CAND-33fe0b85-RUNTIME-003)
// ============================================================================
//
// The MaxAnswers / MaxInfoboxes caps in normalizeResponse are the
// single point of bounded-work protection for answer/infobox
// deduplication. These benchmarks exercise the worst-case path so a
// future regression in the cap or dedup loop is visible in the perf
// dashboard.

func makeOversizedSearchResponse(nAnswers, nInfoboxes int) *SearchResponse {
	answers := make([]Answer, nAnswers)
	for i := range answers {
		answers[i] = Answer{Answer: "answer text", Engine: "e"}
	}

	infoboxes := make([]Infobox, nInfoboxes)
	for i := range infoboxes {
		infoboxes[i] = Infobox{Infobox: "t", Content: "content"}
	}

	return &SearchResponse{Answers: answers, Infoboxes: infoboxes}
}

func BenchmarkNormalizeResponseAnswersInfoboxesBounded(b *testing.B) {
	cases := []struct {
		name       string
		nAnswers   int
		nInfoboxes int
	}{
		{"at_cap_100x100", MaxAnswers, MaxInfoboxes},
		{"oversized_10x_cap_10x_cap", 10 * MaxAnswers, 10 * MaxInfoboxes},
		{"oversized_50x_cap_50x_cap", 50 * MaxAnswers, 50 * MaxInfoboxes},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			resp := makeOversizedSearchResponse(tc.nAnswers, tc.nInfoboxes)

			s := &SearXNGSearcher{debug: false}
			args := &SearchArgs{}

			b.ReportAllocs()

			for b.Loop() {
				fresh := *resp
				s.normalizeResponse(&fresh, args)
			}
		})
	}
}

// ============================================================================
// Request Building Benchmarks
// ============================================================================

func BenchmarkBuildSearchRequest(b *testing.B) {
	parsed, err := url.Parse("https://search.example.com/search")
	if err != nil {
		b.Fatal(err)
	}

	s := &SearXNGSearcher{
		searchEndpoint:    parsed,
		searchEndpointStr: parsed.String(),
	}
	ctx := b.Context()
	pageno := 2

	cases := []struct {
		name string
		args *SearchArgs
	}{
		{
			name: "minimal",
			args: &SearchArgs{
				Query: "golang testing",
			},
		},
		{
			name: "full_args",
			args: &SearchArgs{
				Query:      "golang testing & benchmarking",
				Language:   "en",
				SafeSearch: 1,
				TimeRange:  "month",
				Categories: "general,news",
				Engines:    "google,bing",
				Pageno:     &pageno,
			},
		},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				_, _, reqErr := s.buildSearchRequest(ctx, tc.args)
				if reqErr != nil {
					b.Fatal(reqErr)
				}
			}
		})
	}
}

// ============================================================================
// Response Reading & Parsing Benchmarks
// ============================================================================

func BenchmarkReadLimitedBody(b *testing.B) {
	testhelper.RequireSearchResponseFixture(b, "../../testdata/large_response_10.json", 10, true)

	payload := testhelper.ReadFixture(b, "../../testdata/large_response_10.json")

	cases := []struct {
		name          string
		contentLength int64
	}{
		{name: "known_content_length", contentLength: int64(len(payload))},
		{name: "unknown_content_length", contentLength: -1},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			var reader bytes.Reader

			resp := &http.Response{
				StatusCode:    http.StatusOK,
				ContentLength: tc.contentLength,
				Header:        http.Header{"Content-Type": []string{"application/json; charset=utf-8"}},
			}

			b.ReportAllocs()
			b.SetBytes(int64(len(payload)))

			for b.Loop() {
				reader.Reset(payload)
				resp.Body = io.NopCloser(&reader)

				_, err := readLimitedBody(resp)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkParseSearchResponse(b *testing.B) {
	cases := []struct {
		name      string
		fixture   string
		wantCount int
		allowMore bool
	}{
		{name: "sample_10", fixture: "../../testdata/sample_response.json", wantCount: 10, allowMore: false},
		{name: "large_100", fixture: "../../testdata/large_response_100.json", wantCount: 100, allowMore: true},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			testhelper.RequireSearchResponseFixture(b, tc.fixture, tc.wantCount, tc.allowMore)

			payload := testhelper.ReadFixture(b, tc.fixture)
			s := &SearXNGSearcher{debug: false}
			ctx := b.Context()
			args := &SearchArgs{}

			var reader bytes.Reader

			resp := &http.Response{
				StatusCode:    http.StatusOK,
				ContentLength: int64(len(payload)),
				Header:        http.Header{"Content-Type": []string{"application/json; charset=utf-8"}},
			}

			b.ReportAllocs()
			b.SetBytes(int64(len(payload)))

			for b.Loop() {
				reader.Reset(payload)
				resp.Body = io.NopCloser(&reader)

				_, err := s.parseSearchResponse(ctx, resp, args)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
