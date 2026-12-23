package main

import (
	"log/slog"
	"strconv"
	"strings"
	"unicode/utf8"

	"searxng-mcp-go/internal/searxng"
)

const (
	resultsPrefix         = "=== Web Search Results ===\nWarning: " + searxng.ExternalContentWarning + "\n\n"
	noResultsFound        = "No results found."
	emptyResultsFormatted = resultsPrefix + noResultsFound
	hexLower              = "0123456789abcdef"
)

// isUnsafeASCIIControl reports whether an ASCII byte must be escaped by
// sanitizeTerminalControl. Tabs and newlines are preserved.
func isUnsafeASCIIControl(ch byte) bool {
	return (ch < 0x20 && ch != '\t' && ch != '\n') || ch == 0x7F
}

// writeHexEscape appends the lowercase \xNN escape sequence for val to buf
// without fmt formatting overhead.
func writeHexEscape(buf *strings.Builder, val byte) {
	const (
		nibbleShift = 4
		nibbleMask  = 0x0F
	)

	buf.WriteString(`\x`)
	buf.WriteByte(hexLower[val>>nibbleShift])
	buf.WriteByte(hexLower[val&nibbleMask])
}

// sanitizeTerminalControl replaces C0 control bytes, DEL, and C1 control
// codepoints (other than the common whitespace \t and \n) with visible
// "\xNN" escape sequences. This neutralizes ANSI / OSC / DCS terminal
// control sequences from upstream search content that could otherwise
// alter terminal display state or trigger side effects such as OSC 52
// clipboard writes. All other codepoints, including CJK and emoji, are
// preserved unchanged.
//
// The sanitizer is scoped to CLI text formatting; JSON output is emitted
// through encoding/json, which already escapes control bytes, and MCP
// responses reuse that JSON path. Keeping the sanitizer at the format
// layer preserves the structured data model and avoids changing
// JSON-mode behavior.
func sanitizeTerminalControl(str string) string {
	firstUnsafe := firstUnsafeControlIndex(str)
	if firstUnsafe < 0 {
		return str
	}

	const rewriteReserve = 4

	var buf strings.Builder

	buf.Grow(len(str) + rewriteReserve)
	buf.WriteString(str[:firstUnsafe])

	cleanStart := firstUnsafe

	for idx := firstUnsafe; idx < len(str); {
		ch := str[idx]
		if ch < utf8.RuneSelf {
			if isUnsafeASCIIControl(ch) {
				buf.WriteString(str[cleanStart:idx])
				writeHexEscape(&buf, ch)

				cleanStart = idx + 1
			}

			idx++

			continue
		}

		rn, size := utf8.DecodeRuneInString(str[idx:])

		switch {
		case rn == utf8.RuneError && size == 1:
			buf.WriteString(str[cleanStart:idx])
			writeHexEscape(&buf, ch)

			cleanStart = idx + 1
			idx++
		case rn >= 0x80 && rn <= 0x9F:
			buf.WriteString(str[cleanStart:idx])
			writeHexEscape(&buf, byte(rn))

			idx += size
			cleanStart = idx
		default:
			idx += size
		}
	}

	if cleanStart < len(str) {
		buf.WriteString(str[cleanStart:])
	}

	return buf.String()
}

// firstUnsafeControlIndex returns the byte offset of the first byte or
// codepoint in str that sanitizeTerminalControl would rewrite, or -1 if str
// is already safe. This fast-path scan lets the common (clean) case return the
// original string without allocating, and lets dirty inputs copy their clean
// prefix in one chunk.
func firstUnsafeControlIndex(str string) int {
	for idx := 0; idx < len(str); {
		ch := str[idx]
		if ch < utf8.RuneSelf {
			if isUnsafeASCIIControl(ch) {
				return idx
			}

			idx++

			continue
		}

		rn, size := utf8.DecodeRuneInString(str[idx:])
		if (rn == utf8.RuneError && size == 1) || (rn >= 0x80 && rn <= 0x9F) {
			return idx
		}

		idx += size
	}

	return -1
}

// ============================================================================
// Formatting
// ============================================================================

// writeAnswers writes formatted direct answers to b.
func writeAnswers(buf *strings.Builder, answers []searxng.Answer) {
	if len(answers) == 0 {
		return
	}

	buf.WriteString("=== Answers ===\n\n")

	for i, ans := range answers {
		buf.WriteByte('[')
		buf.WriteString(strconv.Itoa(i + 1))
		buf.WriteString("] ")
		buf.WriteString(sanitizeTerminalControl(ans.Answer))
		buf.WriteByte('\n')

		if ans.Engine != "" {
			buf.WriteString("    Engine: ")
			buf.WriteString(sanitizeTerminalControl(ans.Engine))
			buf.WriteByte('\n')
		}
	}

	buf.WriteByte('\n')
}

// writeInfoboxes writes formatted infoboxes to b.
func writeInfoboxes(buf *strings.Builder, infoboxes []searxng.Infobox) {
	if len(infoboxes) == 0 {
		return
	}

	buf.WriteString("=== Infoboxes ===\n\n")

	for idx, ib := range infoboxes {
		buf.WriteByte('[')
		buf.WriteString(strconv.Itoa(idx + 1))
		buf.WriteString("] ")
		buf.WriteString(sanitizeTerminalControl(searxng.UnescapeIfNeeded(ib.Infobox)))
		buf.WriteByte('\n')

		if ib.Content != "" {
			content := searxng.UnescapeIfNeeded(ib.Content)
			content = searxng.TruncateRunes(content, searxng.MaxContentRunes)
			content = sanitizeTerminalControl(content)

			buf.WriteString("    ")
			buf.WriteString(content)
			buf.WriteByte('\n')
		}

		if len(ib.Attributes) > 0 {
			buf.WriteString("    Attributes:\n")

			for _, attr := range ib.Attributes {
				buf.WriteString("      - ")
				buf.WriteString(sanitizeTerminalControl(attr.Label))
				buf.WriteString(": ")
				buf.WriteString(sanitizeTerminalControl(attr.Value))
				buf.WriteByte('\n')
			}
		}

		if len(ib.URLs) > 0 {
			buf.WriteString("    URLs:\n")

			for _, u := range ib.URLs {
				buf.WriteString("      - ")
				buf.WriteString(sanitizeTerminalControl(u.Title))
				buf.WriteString(": ")
				buf.WriteString(sanitizeTerminalControl(u.URL))
				buf.WriteByte('\n')
			}
		}

		if idx < len(infoboxes)-1 {
			buf.WriteByte('\n')
		}
	}

	buf.WriteByte('\n')
}

// writeSuggestions writes formatted search suggestions to buf.
func writeSuggestions(buf *strings.Builder, suggestions []string) {
	if len(suggestions) == 0 {
		return
	}

	buf.WriteString("=== Search Suggestions ===\n\n")

	for _, sug := range suggestions {
		buf.WriteString("  - ")
		buf.WriteString(sanitizeTerminalControl(sug))
		buf.WriteByte('\n')
	}
}

// writeSingleResult writes a single search result entry to buf.
func writeSingleResult(buf *strings.Builder, idx int, res searxng.SearchResult) {
	title := searxng.UnescapeIfNeeded(res.Title)

	buf.WriteString(strconv.Itoa(idx))
	buf.WriteString(". ")
	buf.WriteString(sanitizeTerminalControl(title))
	buf.WriteByte('\n')
	buf.WriteString("   URL: ")
	buf.WriteString(sanitizeTerminalControl(res.URL))
	buf.WriteByte('\n')

	if res.Content != "" {
		content := searxng.UnescapeIfNeeded(res.Content)
		content = searxng.TruncateRunes(content, searxng.MaxContentRunes)
		content = sanitizeTerminalControl(content)

		buf.WriteString("   Summary: ")
		buf.WriteString(content)
		buf.WriteByte('\n')
	}

	if res.PublishedDate != nil && *res.PublishedDate != "" {
		buf.WriteString("   Published date: ")
		buf.WriteString(sanitizeTerminalControl(*res.PublishedDate))
		buf.WriteByte('\n')
	}

	buf.WriteString("   Engine: ")
	buf.WriteString(sanitizeTerminalControl(res.Engine))
	buf.WriteString("\n\n")
}

// writeResultsSection writes the formatted results header and individual
// result entries to buf. It is a no-op when results is empty.
func writeResultsSection(buf *strings.Builder, results []searxng.SearchResult, query string, numberOfResults int) {
	if len(results) == 0 {
		return
	}

	buf.WriteString("=== Results ===\n\n")

	nResults := len(results)
	total := numberOfResults

	if total <= 0 || total < nResults {
		total = nResults
	}

	buf.WriteString("Found ")

	if total != nResults {
		buf.WriteString(strconv.Itoa(total))
		buf.WriteString(" total (showing ")
		buf.WriteString(strconv.Itoa(nResults))
		buf.WriteString(") results for '")
	} else {
		buf.WriteString(strconv.Itoa(total))
		buf.WriteString(" results for '")
	}

	buf.WriteString(sanitizeTerminalControl(searxng.UnescapeIfNeeded(query)))
	buf.WriteString("':\n\n")

	for idx, res := range results {
		writeSingleResult(buf, idx+1, res)
	}
}

func logUnresponsiveEngines(logger *slog.Logger, resp *searxng.SearchResponse) {
	if resp == nil || !resp.Debug || len(resp.UnresponsiveEngines) == 0 {
		return
	}

	const unresponsiveEngineEntryFields = 2

	for _, entry := range resp.UnresponsiveEngines {
		if len(entry) < unresponsiveEngineEntryFields {
			logger.Debug("unresponsive engine", "entry", entry)

			continue
		}

		logger.Debug("unresponsive engine", "engine", entry[0], "error", entry[1])
	}
}

// estimateFormattedSize computes a preallocation size for formatResults based
// on the actual lengths of answers, infoboxes, results, and suggestions.
func estimateFormattedSize(resp *searxng.SearchResponse) int {
	const (
		baseOverhead             = 128
		answerItemOverhead       = 24
		infoboxItemOverhead      = 32
		infoboxSubItemOverhead   = 12
		resultItemOverhead       = 64
		suggestionItemOverhead   = 8
		maxEstimatedContentBytes = searxng.MaxContentRunes * utf8.UTFMax
	)

	total := len(resultsPrefix) + baseOverhead + len(resp.Query)

	for _, ans := range resp.Answers {
		total += answerItemOverhead + len(ans.Answer) + len(ans.Engine)
	}

	for _, ib := range resp.Infoboxes {
		total += infoboxItemOverhead + len(ib.Infobox) + min(len(ib.Content), maxEstimatedContentBytes)

		for _, attr := range ib.Attributes {
			total += infoboxSubItemOverhead + len(attr.Label) + len(attr.Value)
		}

		for _, link := range ib.URLs {
			total += infoboxSubItemOverhead + len(link.Title) + len(link.URL)
		}
	}

	for _, res := range resp.Results {
		total += resultItemOverhead + len(res.Title) + len(res.URL) +
			min(len(res.Content), maxEstimatedContentBytes) + len(res.Engine)

		if res.PublishedDate != nil {
			total += len(*res.PublishedDate)
		}
	}

	for _, sug := range resp.Suggestions {
		total += suggestionItemOverhead + len(sug)
	}

	return total
}

// formatResults formats search results as a readable string.
func formatResults(resp *searxng.SearchResponse) string {
	if resp == nil {
		return emptyResultsFormatted
	}

	if len(resp.Results) == 0 && len(resp.Infoboxes) == 0 && len(resp.Answers) == 0 && len(resp.Suggestions) == 0 {
		return emptyResultsFormatted
	}

	var buf strings.Builder

	buf.Grow(estimateFormattedSize(resp))
	buf.WriteString(resultsPrefix)

	writeAnswers(&buf, resp.Answers)
	writeInfoboxes(&buf, resp.Infoboxes)
	writeResultsSection(&buf, resp.Results, resp.Query, resp.NumberOfResults)
	writeSuggestions(&buf, resp.Suggestions)

	return buf.String()
}
