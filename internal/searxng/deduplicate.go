package searxng

import "searxng-mcp-go/internal/searxng/answer"

const duckDuckGoEngine = "duckduckgo"

// deduplicateAnswers filters out DuckDuckGo answers whose text is a prefix
// (substring) of any infobox content. This is a thin wrapper that extracts
// infobox content strings and delegates to the answer subpackage.
//
// Only answers with Engine "duckduckgo" are checked. When dedup runs (at
// least one non-empty infobox exists), answers with empty text are dropped
// before the engine gate; otherwise the original answers are returned
// unchanged. Non-empty non-DuckDuckGo answers, including those with unknown
// Engine, pass through.
func deduplicateAnswers(answers []Answer, infoboxes []Infobox) []Answer {
	if len(answers) == 0 || len(infoboxes) == 0 {
		return answers
	}

	// Fast path: when every answer is non-empty and none comes from DuckDuckGo,
	// deduplication is a no-op, so avoid allocating the infobox contents slice.
	if allNonEmptyNonDDG(answers) {
		return answers
	}

	contents := make([]string, 0, len(infoboxes))
	for i := range infoboxes {
		if infoboxes[i].Content != "" {
			contents = append(contents, infoboxes[i].Content)
		}
	}

	return answer.DeduplicateAnswers(answers, contents)
}

func allNonEmptyNonDDG(answers []Answer) bool {
	for i := range answers {
		if answers[i].Answer == "" || answers[i].Engine == duckDuckGoEngine {
			return false
		}
	}

	return true
}
