package bookindex

import (
	"regexp"
	"slices"
)

type indexError string

func (e indexError) Error() string { return string(e) }

var anchorID = regexp.MustCompile(`\Aidx-[1-9][0-9]*\z`)

// DocNode is the minimal typed document node view needed by ValidateGraph.
type DocNode struct {
	Type    string
	Content []SpanInput
}

// PlacedLink is one placed index page-number link targeting its first anchor.
type PlacedLink struct {
	Span   int64
	Start  int64
	Text   string
	Anchor string
}

// ValidateGraph checks a typed index graph against typed document nodes.
func ValidateGraph(nodes map[string]DocNode, graph *Graph) error {
	if graph == nil {
		return nil
	}
	if graph.SchemaVersion != Version {
		return indexError("Index graph is malformed")
	}
	ids := map[string]bool{}
	for _, a := range graph.Anchors {
		if !anchorID.MatchString(a.ID) || ids[a.ID] || !isTypedTextSpan(nodes, a.Block, a.Span) {
			return indexError("Malformed index anchor")
		}
		ids[a.ID] = true
	}
	for _, idx := range graph.Indexes {
		for _, entry := range idx.Entries {
			for _, locator := range entry.Locators {
				if err := validateTypedLocator(nodes, locator, ids); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func isTypedBlock(nodes map[string]DocNode, id string) bool {
	node, found := nodes[id]
	return found && slices.Contains([]string{"heading", "paragraph", "display_math"}, node.Type)
}

func isTypedTextSpan(nodes map[string]DocNode, block string, span int64) bool {
	if !isTypedBlock(nodes, block) {
		return false
	}
	content := nodes[block].Content
	return span >= 0 && span < int64(len(content)) && content[span].Type == "text"
}

func validateTypedLocator(nodes map[string]DocNode, locator PlacedLocator, ids map[string]bool) error {
	if locator.Kind != "page" {
		return nil
	}
	for _, name := range locator.Anchors {
		if !ids[name] {
			return indexError("Index link to an unknown anchor")
		}
	}
	if !locator.Placed {
		return nil
	}
	if !isTypedBlock(nodes, locator.Block) {
		return indexError("Index page number outside a block")
	}
	content := nodes[locator.Block].Content
	span, start := int(locator.Span), int(locator.Start)
	if span < 0 || span >= len(content) || content[span].Type != "text" {
		return indexError("Index page number outside a text span")
	}
	text, page := []rune(content[span].Text), []rune(locator.Text)
	if start < 0 || start+len(page) > len(text) || string(text[start:start+len(page)]) != string(page) {
		return indexError("Index page number differs from its text")
	}
	return nil
}
