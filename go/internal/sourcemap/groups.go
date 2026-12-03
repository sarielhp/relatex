// Package sourcemap is the Go port of the source map's shared parts: SourceWordGroups (the
// inferred view that links a source-confirmed word across line and page breaks), SourceMap's
// lookup index, and SourceMapValidation (decision 066), which checks a source map 2 on its own
// terms.
package sourcemap

import (
	"regexp"
	"slices"
	"strings"
)

// GroupVersion is SourceWordGroups::VERSION.
const GroupVersion = "source-word-group-1"

// maxFragments is SourceWordGroups::MAX_FRAGMENTS.
const maxFragments = 32

// hyphen is SourceWordGroups::HYPHEN: /[-­]\z/.
var hyphen = regexp.MustCompile(`[-\x{00ad}]\z`)

// JoinedTextStrings joins fragment texts, dropping trailing line-end hyphens from all but the last.
func JoinedTextStrings(texts []string) string {
	var builder strings.Builder
	for index, text := range texts {
		if index < len(texts)-1 {
			text = hyphen.ReplaceAllString(text, "")
		}
		builder.WriteString(text)
	}
	return builder.String()
}

// HasLiteralEvidence reports whether any precision in precisions is "inferred_span".
func HasLiteralEvidence(precisions []string) bool {
	return slices.Contains(precisions, "inferred_span")
}
