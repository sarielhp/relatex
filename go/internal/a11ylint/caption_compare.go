package a11ylint

import (
	"slices"
	"strings"
)

// captionTokensMatch: the exported caption's words equal the source caption's; only when the
// printed caption itself was truncated (ends with an ellipsis) may it match as a prefix of body.
// Appending or deleting sentences in the source never verifies a stale attestation.
func captionTokensMatch(printed, body []string, truncated bool) bool {
	if len(printed) == 0 || len(body) == 0 {
		return false
	}
	if slices.Equal(printed, body) {
		return true
	}
	if !truncated || len(printed) < 3 || len(printed) > len(body) {
		return false
	}
	if slices.Equal(printed, body[:len(printed)]) {
		return true
	}
	return slices.Equal(printed[:len(printed)-1], body[:len(printed)-1]) &&
		strings.HasPrefix(body[len(printed)-1], printed[len(printed)-1])
}

// captionCompareTokens are the words of a caption text for comparison: LaTeX commands and their
// untypeset arguments (\label, \ref, \cite, a colour spec), math and braces go, the text of any
// other command's argument stays, and when stripFloatPrefix is true (printed captions), a leading
// float kind ("Figure 3:") goes. Pure numbers go (a \ref resolves to one in print).
func captionCompareTokens(text string, stripFloatPrefix bool) []string {
	tokens := []string{}
	for index := 0; index < len(text); {
		switch {
		case text[index] == '%':
			if stop := strings.IndexByte(text[index:], '\n'); stop < 0 {
				index = len(text)
			} else {
				index += stop + 1
			}
		case text[index] == '$':
			index = skipMath(text, index)
		case text[index] == '\\':
			index = skipCaptionCommand(text, index)
		case text[index] == '{' || text[index] == '}' || text[index] == '~':
			index++
		case captionWordByte(text[index]):
			end := index
			for end < len(text) && captionWordByte(text[end]) {
				end++
			}
			if token := strings.ToLower(text[index:end]); !isAllDigits(token) {
				tokens = append(tokens, token)
			}
			index = end
		default:
			index++
		}
	}
	if stripFloatPrefix && len(tokens) > 0 && floatKinds[tokens[0]] {
		tokens = tokens[1:]
	}
	return tokens
}

func captionWordByte(b byte) bool {
	return captionLetter(b) || b >= '0' && b <= '9'
}

func skipCaptionCommand(text string, index int) int {
	name, after := captionCommandAt(text, index)
	switch {
	case name == "(":
		return skipTo(text, after, `\)`)
	case name == "[":
		return skipTo(text, after, `\]`)
	case captionDropCommand(name):
		return skipCommandArgs(text, after)
	case name == "textcolor" || name == "href":
		return skipOptThenBraces(text, after, 1)
	case name == "hyperref":
		return skipHyperrefArgs(text, after)
	case name == "fcolorbox":
		return skipOptThenBraces(text, after, 2)
	default:
		return after
	}
}

// skipOptThenBraces skips an optional [...] argument if present, then up to count {...} arguments.
func skipOptThenBraces(text string, offset, count int) int {
	if _, after, ok := argument(text, offset, '[', ']'); ok && after > offset {
		offset = after
	}
	for range count {
		_, after, ok := argument(text, offset, '{', '}')
		if !ok || after <= offset {
			break
		}
		offset = after
	}
	return offset
}

// skipHyperrefArgs skips [label] in \hyperref[label]{text}, or {url}{cat}{name} in legacy 4-arg form.
func skipHyperrefArgs(text string, offset int) int {
	if _, after, ok := argument(text, offset, '[', ']'); ok && after > offset {
		return after
	}
	return skipOptThenBraces(text, offset, 3)
}

var floatKinds = map[string]bool{"figure": true, "fig": true, "table": true, "tab": true, "listing": true, "algorithm": true}

// captionDropCommand: commands whose arguments print no caption text (a label, a reference, a
// citation, a colour or spacing spec).
var captionDropCommands = map[string]bool{
	"label": true, "ref": true, "eqref": true, "autoref": true, "pageref": true, "vref": true,
	"cref": true, "Cref": true, "cite": true, "citep": true, "citet": true, "citeauthor": true,
	"citeyear": true, "parencite": true, "footcite": true, "url": true, "includegraphics": true,
	"input": true, "include": true, "hspace": true, "vspace": true, "rule": true, "color": true,
	"definecolor": true, "index": true, "glossary": true, "footnote": true, "marginpar": true,
	"thanks": true, "protect": true,
}

func captionDropCommand(name string) bool { return captionDropCommands[strings.TrimSuffix(name, "*")] }

// skipCommandArgs is the offset after a command's optional and braced arguments.
func skipCommandArgs(text string, offset int) int {
	for {
		_, after, ok := argument(text, offset, '[', ']')
		if !ok {
			_, after, ok = argument(text, offset, '{', '}')
		}
		if !ok || after <= offset {
			return offset
		}
		offset = after
	}
}

// skipMath is the offset after the $-math at index (a $$…$$ pair counts as one).
func skipMath(text string, index int) int {
	if strings.HasPrefix(text[index:], "$$") {
		return skipTo(text, index+2, "$$")
	}
	if stop := strings.Index(text[index+1:], "$"); stop >= 0 {
		return index + 1 + stop + 1
	}
	return index + 1
}

func skipTo(text string, offset int, marker string) int {
	if stop := strings.Index(text[offset:], marker); stop >= 0 {
		return offset + stop + len(marker)
	}
	return len(text)
}

func isAllDigits(token string) bool {
	return token != "" && strings.Trim(token, "0123456789") == ""
}
