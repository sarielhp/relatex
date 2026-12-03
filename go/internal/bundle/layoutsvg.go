package bundle

import (
	"encoding/base64"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A page SVG defines, in its own <defs>, the outline of every glyph it uses, so a book repeats
// each outline on every page (Lebl's Basic Analysis: 42,201 definitions of 677 distinct
// outlines, 39 MB of its 88 MB of page SVG). The bundle stores each page SVG as text, not
// Base64, with every glyph outline definition line replaced by a reference to one shared list
// of those lines; reading restores the page's exact bytes (its svg_sha256 still holds).

const (
	sharedPathsKey = "svg_shared_paths"
	svgTextKey     = "svg_text"
	// sharedMark begins a reference line: NUL cannot occur in an XML document.
	sharedMark = "\x00"
)

// isOutlineDefinition is a glyph outline definition line, as MuPDF writes it.
func isOutlineDefinition(line string) bool {
	return strings.HasPrefix(line, `<path id="font_`) && strings.HasSuffix(line, `"/>`)
}

// sharePageSVGs stores each page SVG as text with shared outline definitions; a page whose
// SVG would not come back byte for byte keeps its Base64 form.
func sharePageSVGs(pages []any) ([]any, []string) {
	paths := sharedOutlines{index: map[string]int{}}
	stored := make([]any, len(pages))
	for i, value := range pages {
		stored[i] = value
		page, ok := value.(object)
		if ok && page != nil {
			stored[i] = paths.store(pageFromRecord(page))
		}
	}
	return stored, paths.lines
}

type sharedOutlines struct {
	lines []string
	index map[string]int
}

func (s *sharedOutlines) store(page pageRecord) object {
	encoded, ok := page.svg.typed()
	if !ok {
		return page.base
	}
	svg, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || !utf8.Valid(svg) || strings.Contains(string(svg), sharedMark) {
		return page.base
	}
	lines := strings.Split(string(svg), "\n")
	for number, line := range lines {
		if isOutlineDefinition(line) {
			lines[number] = s.reference(line)
		}
	}
	text := strings.Join(lines, "\n")
	if base64.StdEncoding.EncodeToString([]byte(expandSharedLines(text, s.lines))) != encoded {
		return page.base
	}
	page.svg.clear()
	page.svgText.set(text)
	return page.record()
}

func (s *sharedOutlines) reference(line string) string {
	at, seen := s.index[line]
	if !seen {
		at = len(s.lines)
		s.index[line] = at
		s.lines = append(s.lines, line)
	}
	return sharedMark + strconv.Itoa(at)
}

func restorePageSVGs(pages []any, shared any) []any {
	restored := make([]any, len(pages))
	for i, value := range pages {
		restored[i] = value
		if m, ok := value.(object); ok && m != nil {
			restored[i] = restorePageSVG(pageFromRecord(m), shared)
		}
	}
	return restored
}

func restorePageSVG(page pageRecord, shared any) object {
	text, ok := page.svgText.typed()
	if !ok {
		return page.base
	}
	page.svgText.clear()
	page.svg.set(base64.StdEncoding.EncodeToString([]byte(expandSharedLines(text, shared))))
	return page.record()
}

func expandSharedLines(text string, shared any) string {
	lines := strings.Split(text, "\n")
	for number, line := range lines {
		reference, isReference := strings.CutPrefix(line, sharedMark)
		if !isReference {
			continue
		}
		at, err := strconv.Atoi(reference)
		definition, valid := sharedDefinition(shared, at)
		if err != nil || !valid {
			fail("Invalid shared SVG outline reference")
		}
		lines[number] = definition
	}
	return strings.Join(lines, "\n")
}

func sharedDefinition(shared any, index int) (string, bool) {
	switch paths := shared.(type) {
	case []string:
		if index >= 0 && index < len(paths) {
			return paths[index], true
		}
	case []any:
		if index >= 0 && index < len(paths) {
			text, ok := paths[index].(string)
			return text, ok
		}
	}
	return "", false
}
