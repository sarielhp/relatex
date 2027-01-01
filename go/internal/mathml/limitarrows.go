package mathml

import (
	"regexp"
	"strings"
)

// \varinjlim and \varprojlim (amsmath) print lim with an arrow under it, which TeX draws from a minus and an arrow head in boxes. On the page
// they are the word and one arrow under it, as wide as the word, so that a listener hears no minus (papers6/1326, papers6/1048).

const limitLetters = `<mi mathvariant="normal">l</mi><mi mathvariant="normal">i</mi><mi mathvariant="normal">m</mi>`

var (
	boxOrSpace = regexp.MustCompile(`</?(?:mpadded|mrow|mstyle)(?: [^<>]*)?>|<mspace [^<>]*/>`)
	boxDepth   = regexp.MustCompile(`^<mpadded( depth="[0-9.]+pt")`)
	limitArrow = regexp.MustCompile(`^` + limitLetters + `(?:<mo(?: [^<>]*)?>−</mo><mo(?: [^<>]*)?>(→)</mo>|<mo(?: [^<>]*)?>(←)</mo><mo(?: [^<>]*)?>−</mo>)$`)
)

// JoinLimitArrows writes such a box as the word over its arrow. In a line of text TeX sets the index beside the box, not under it, as low as the
// depth of the box says.
func JoinLimitArrows(source string) string {
	if !strings.Contains(source, limitLetters) || !strings.Contains(source, "−</mo>") {
		return source
	}
	display := strings.Contains(source, `display="block"`) || strings.Contains(source, `displaystyle="true"`)
	for start := 0; ; {
		next := strings.Index(source[start:], "<mpadded ")
		if next < 0 {
			return source
		}
		start += next
		end := elementEnd(source, start, "mpadded")
		parts := limitArrow.FindStringSubmatch(boxOrSpace.ReplaceAllString(source[start:end], ""))
		if parts == nil {
			start += len("<mpadded ")
			continue
		}
		joined := `<munder><mrow>` + limitLetters + `</mrow><mo lspace="0" rspace="0" stretchy="true">` + parts[1] + parts[2] + `</mo></munder>`
		before, after := source[:start], source[end:]
		if outer, under := strings.CutSuffix(before, "<munder>"); under && !display {
			last := elementEnd("<munder>"+after, 0, "munder") - len("<munder>")
			if depth := boxDepth.FindStringSubmatch(source[start:end]); depth != nil {
				joined = "<mpadded" + depth[1] + ">" + joined + "</mpadded>"
			}
			before, after = outer+"<msub>", strings.TrimSuffix(after[:last], "</munder>")+"</msub>"+after[last:]
		}
		source, start = before+joined+after, len(before)+len(joined)
	}
}

// elementEnd is where the element that opens at start ends; the end of the source for one that is never closed.
func elementEnd(source string, start int, name string) int {
	depth := 0
	for at := start; at < len(source); at++ {
		switch rest := source[at:]; {
		case strings.HasPrefix(rest, "</"+name+">"):
			if depth--; depth == 0 {
				return at + len(name) + len("</>")
			}
		case strings.HasPrefix(rest, "<"+name+" "), strings.HasPrefix(rest, "<"+name+">"):
			depth++
		}
	}
	return len(source)
}
