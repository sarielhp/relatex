package typstsource

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/roles"
)

// ---- paragraphs ----

func (e *exporter) paragraph(node *paperdoc.Node) string {
	if e.styledBib != nil && e.styledBib.blocks[node.ID] {
		return e.styledItem(node.ID)
	}
	if len(e.bibliography[node.ID]) > 0 {
		return e.bibliographyItem(node)
	}
	if e.emailLines[node.ID] {
		return ""
	}
	content := node.Content
	if slices.Contains(e.frontBlocks, node.ID) {
		content = e.stackedEmailSpans(node, spacedFrontSpans(content))
	}
	// An algorithm body set as running text (defect 6) is rebuilt as its lines.
	var text string
	if e.algorithmParagraph(node) {
		text = e.algorithmText(node)
	} else {
		text = e.frameAroundText(content, e.abstractText(node, protectStart(trimTrailingBreak(strip(e.inline(content, node.ID, e.headSkips[node.ID]))))))
	}
	if text == "" {
		// A paragraph holding only a frame rule (a ruled [H] algorithm's top rule):
		// the rule stands as its own line, as recorded.
		if rules := e.soleFrameRules(node); rules != "" {
			text = rules
		} else {
			return ""
		}
	}
	if anchors := e.anchors(node); anchors != "" {
		text = anchors + " " + text
	}
	if node.Align != nil {
		return "#align(" + *node.Align + ")[" + text + "]"
	}
	// Title-page lines are centered; a long paragraph before the first section is body text.
	if slices.Contains(e.frontBlocks, node.ID) && !slices.Contains(e.abstractBlocks, node.ID) && len(fields(plain(node))) <= 40 {
		return "#align(center)[" + text + "]"
	}
	return text
}

// trimTrailingBreak drops a line break that ends a paragraph: before a closing bracket it
// would read as the escaped bracket and leave the content block unclosed.
func trimTrailingBreak(text string) string {
	for strings.HasSuffix(text, ` \`) {
		text = strip(strings.TrimSuffix(text, ` \`))
	}
	return text
}

func (e *exporter) abstractText(node *paperdoc.Node, text string) string {
	if !slices.Contains(e.abstractBlocks, node.ID) {
		return text
	}
	if !e.abstractOpen && !e.abstractRunIn {
		text = dropAbstractWord(text)
	}
	return text
}

// dropAbstractWord is sub(/\A(?:\\?\s)*(?:Abstract|ABSTRACT)[.:—–]?\s*/, ”).
func dropAbstractWord(text string) string {
	runes := []rune(text)
	at := 0
loop:
	for {
		switch {
		case at < len(runes) && isSpace(runes[at]):
			at++
		case at+1 < len(runes) && runes[at] == '\\' && isSpace(runes[at+1]):
			at += 2
		default:
			break loop
		}
	}
	rest := string(runes[at:])
	word := ""
	for _, candidate := range []string{"Abstract", "ABSTRACT"} {
		if strings.HasPrefix(rest, candidate) {
			word = candidate
			break
		}
	}
	if word == "" {
		return text
	}
	after := []rune(rest[len(word):])
	index := 0
	if index < len(after) && strings.ContainsRune(".:—–", after[index]) {
		index++
	}
	for index < len(after) && isSpace(after[index]) {
		index++
	}
	return string(after[index:])
}

// bibliographyItem: an entry printed with its label ([12] ...), or an author-year entry,
// which has none.
func (e *exporter) bibliographyItem(node *paperdoc.Node) string {
	entries := e.bibliography[node.ID]
	entry, merged := entries[0], entries[1:]
	printed := entry.number
	pattern := regexp.MustCompile(`\A[ \t\n\v\f\r]*\[?` + regexp.QuoteMeta(printed) + `\]?[ \t\n\v\f\r]*`)
	text := marked(node)
	location := pattern.FindStringIndex(text)
	skip := 0
	// An author-year item's number is "" (it printed none): the empty pattern finds no label.
	numbered := location != nil && printed != ""
	if numbered {
		skip = runeOffset(text, location[1])
	}
	body := protectStart(strip(e.inline(node.Content, node.ID, skip)))
	var anchors strings.Builder
	for _, other := range merged {
		if !e.cited(other) {
			continue
		}
		e.placed["cite:"+other.key] = anchor
		e.labelsMerged[other.key] = true
		anchors.WriteString(" #metadata(none) <" + e.labels["cite:"+other.key] + ">")
	}
	// A \label in the entry (\label{LastBibItem}) is a link target there.
	if own := e.anchors(node); own != "" {
		anchors.WriteString(" " + own)
	}
	label := "none"
	if numbered {
		label = typstString(printed)
	}
	item := "#bibitem(" + label + ")[" + body + anchors.String() + "]"
	if !e.cited(entry) {
		return item
	}
	name := "cite:" + entry.key
	e.placed[name] = anchor
	if numbered {
		e.placed[name] = element
	}
	return item + " <" + e.labels[name] + ">"
}

// typstSource is how the registry (schemas/roles.json) says this export treats a container: "children" renders
// only its children, roles.Special has its own case in renderNodeOnly, roles.Omit leaves it out.
func typstSource(kind string) string {
	role, _ := roles.Lookup(kind)
	return role.TypstSource
}
