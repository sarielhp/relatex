package papersource

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func ownFlow(owner int64) []any { return []any{[]any{owner, int64(1), int64(40)}} }

// addList puts a list of one-paragraph items behind the blocks of the document.
func addList(document *paperdoc.Document, id string, items ...*paperdoc.Node) {
	list := &paperdoc.Node{ID: id, Type: "ordered_list"}
	for _, item := range items {
		holder := &paperdoc.Node{ID: "i" + item.ID, Type: "list_item", Children: []string{item.ID}}
		document.Nodes[item.ID], document.Nodes[holder.ID] = item, holder
		list.Children = append(list.Children, holder.ID)
	}
	document.Nodes[id] = list
	document.Nodes["root"].Children = append(document.Nodes["root"].Children, id)
}

// framedChildren are the blocks of the only frame among the children of a node; no rule is left in the document.
func framedChildren(t *testing.T, document *paperdoc.Document, parent string) []string {
	t.Helper()
	var framed []string
	for _, id := range document.Nodes[parent].Children {
		if node := document.Nodes[id]; node.Type == "framed" {
			if framed != nil {
				t.Fatal("two frames")
			}
			framed = node.Children
		}
	}
	for id, node := range document.Nodes {
		if framed != nil && slices.ContainsFunc(node.Content, func(span *paperdoc.Span) bool { return span.Type == "rule" }) {
			t.Fatalf("a rule is left in %s", id)
		}
	}
	return framed
}

// LaTeX's \fbox: two rules before the first paragraph, two behind the last item.
func TestAFrameOpensBeforeAListAndClosesInItsLastItem(t *testing.T) {
	document := frameTestDocument(frameParagraph("before", ownFlow(1), "before"), frameParagraph("head", ownFlow(2), 90, "Route"))
	addList(document, "list", frameParagraph("one", ownFlow(3), "one"), frameParagraph("two", ownFlow(4), "two", -90))
	(&Source{}).frameLists(document)
	if got := framedChildren(t, document, "root"); !slices.Equal(got, []string{"head", "list"}) {
		t.Fatalf("framed %v", got)
	}
}

// xcolor's \fbox: all four rules behind the last item, or alone behind the box; the frame holds the blocks of its minipage.
func TestAFrameDrawnAfterItsTextHoldsItsMinipage(t *testing.T) {
	document := frameTestDocument(frameParagraph("before", ownFlow(1), "before"), frameParagraph("head", ownFlow(2), "Route"))
	addList(document, "list", frameParagraph("one", ownFlow(3), "one"), frameParagraph("two", ownFlow(4), "two", 90, -90))
	(&Source{minipages: map[int64]int64{2: 7, 3: 7, 4: 7}}).frameLists(document)
	if got := framedChildren(t, document, "root"); !slices.Equal(got, []string{"head", "list"}) {
		t.Fatalf("framed %v", got)
	}

	document = frameTestDocument(frameParagraph("before", ownFlow(1), "before"))
	addList(document, "list", frameParagraph("one", ownFlow(3), "one"))
	rules := frameParagraph("rules", ownFlow(5), 90, -90)
	document.Nodes["rules"], document.BlockOrder = rules, append(document.BlockOrder, "rules")
	document.Nodes["root"].Children = append(document.Nodes["root"].Children, "rules")
	(&Source{}).frameLists(document)
	if got := framedChildren(t, document, "root"); !slices.Equal(got, []string{"list"}) {
		t.Fatalf("framed %v", got)
	}
	if document.Nodes["rules"] != nil || slices.Contains(document.BlockOrder, "rules") {
		t.Fatal("the paragraph of rules alone stayed")
	}
}

// Paragraphs of a minipage are framed together, but not in a float, whose frames the writers set side by side; and a class's box over the
// title, two paragraphs between the rules, stays the page's.
func TestFramesOfParagraphsAlone(t *testing.T) {
	boxed := func(parent string) *paperdoc.Document {
		document := frameTestDocument(frameParagraph("one", ownFlow(2), "one"), frameParagraph("two", ownFlow(3), "two", 90, -90))
		document.Nodes["root"].Type = parent
		(&Source{minipages: map[int64]int64{2: 7, 3: 7}}).frameLists(document)
		return document
	}
	if got := framedChildren(t, boxed("document"), "root"); !slices.Equal(got, []string{"one", "two"}) {
		t.Fatalf("framed %v", got)
	}
	if got := framedChildren(t, boxed("figure_float"), "root"); got != nil {
		t.Fatalf("framed %v in a float", got)
	}
	title := frameTestDocument(frameParagraph("one", ownFlow(2), 90, "Journal"), frameParagraph("two", ownFlow(3), "Volume", -90))
	(&Source{}).frameLists(title)
	if got := framedChildren(t, title, "root"); got != nil {
		t.Fatalf("framed %v of a title", got)
	}
}

// \fbox{0} at the beginning of a paragraph and \fbox{0} at the end of a list are two boxes, no frame around both.
func TestTwoBoxesOfOneSizeAreNoFrame(t *testing.T) {
	document := frameTestDocument(frameParagraph("head", ownFlow(2), 30, "0", -30, "is the start"))
	addList(document, "list", frameParagraph("one", ownFlow(3), "one"), frameParagraph("two", ownFlow(4), "ends in", 30, "0", -30))
	(&Source{}).frameLists(document)
	if got := framedChildren(t, document, "root"); got != nil {
		t.Fatalf("framed %v", got)
	}
}
