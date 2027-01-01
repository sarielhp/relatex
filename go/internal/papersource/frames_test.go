package papersource

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

func TestOpeningFrameReadsARulePair(t *testing.T) {
	rule := func(width, height int64) *paperdoc.Span {
		return &paperdoc.Span{Type: "rule", WidthSP: &width, HeightSP: &height}
	}
	blank := " "
	node := &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &blank}, rule(9000000, 26214), rule(26214, 5000000)}}
	open, ok := openingFrame(node)
	if !ok || open.across != 9000000 || open.upright != 5000000 {
		t.Fatalf("opening frame = %+v, %v", open, ok)
	}
	node.Content = node.Content[:2]
	if _, ok := openingFrame(node); ok {
		t.Fatal("one rule opens no frame")
	}
}

// frameParagraph is a paragraph of the given pieces: a number is a rule pair of that width (negative: a closing pair),
// "|" a line break, anything else text.
func frameParagraph(id string, flow []any, pieces ...any) *paperdoc.Node {
	node := &paperdoc.Node{ID: id, Type: "paragraph", Provenance: paperdoc.Provenance{InspectionKey: "b" + id, SourceHint: "unavailable"},
		Extra: map[string]any{"provenance": map[string]any{"flow": flow}}}
	rule := func(width, height int) *paperdoc.Span {
		across, upright := int64(width), int64(height)
		return &paperdoc.Span{Type: "rule", WidthSP: &across, HeightSP: &upright}
	}
	for _, piece := range pieces {
		switch value := piece.(type) {
		case int:
			across, upright := rule(max(value, -value)*1000, 26), rule(26, 5000)
			if value < 0 {
				across, upright = upright, across
			}
			node.Content = append(node.Content, across, upright)
		case string:
			node.Content = append(node.Content, &paperdoc.Span{Type: "text", Text: &value, LineBreak: value == "|"})
		}
	}
	return node
}

func frameTestDocument(nodes ...*paperdoc.Node) *paperdoc.Document {
	document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{"root": {ID: "root", Type: "document"}}}
	for _, node := range nodes {
		document.Nodes[node.ID] = node
		document.Nodes["root"].Children = append(document.Nodes["root"].Children, node.ID)
		document.BlockOrder = append(document.BlockOrder, node.ID)
	}
	return document
}

// Two frames of one size side by side in one paragraph are two framed nodes, each with its own lines, text and flow
// items; the rules go.
func TestFramesSideBySideAreFramedEach(t *testing.T) {
	node := frameParagraph("p", []any{[]any{int64(9), int64(1), int64(40)}}, 90, "one", "|", "two", -90, " ", 90, "three", "|", "four", -90)
	document := frameTestDocument(node)
	slot := func(slot int64) reading.SlotKey { return reading.SlotKey{Owner: 9, Slot: slot} }
	s := &Source{tabbingLines: map[reading.SlotKey]bool{slot(3): true, slot(9): true, slot(22): true, slot(29): true},
		slotBlocks: map[reading.SlotKey]string{slot(9): "bp", slot(22): "bp"}}
	s.frameTabbing(document)
	got := []string{}
	for _, id := range document.Nodes["root"].Children {
		framed := document.Nodes[id]
		text := framed.Type + ":"
		for _, child := range framed.Children {
			for _, span := range document.Nodes[child].Content {
				text += *span.Text
			}
			text += fmt.Sprint(flowOf(document.Nodes[child]))
		}
		got = append(got, text)
	}
	if want := []string{"framed:one|two[[9 1 21]]", "framed:three|four[[9 22 40]]"}; !slices.Equal(got, want) {
		t.Errorf("framed = %q, want %q", got, want)
	}
	if s.slotBlocks[slot(9)] != "bp" || s.slotBlocks[slot(22)] != "bp/2" || len(document.BlockOrder) != 2 {
		t.Errorf("slots = %v, blocks = %v", s.slotBlocks, document.BlockOrder)
	}
}

// A doubled frame, a frame with text beside it and a frame that is not closed stay as they were read.
func TestFramesLeftAlone(t *testing.T) {
	flow := []any{[]any{int64(9), int64(1), int64(40)}}
	for name, node := range map[string]*paperdoc.Node{
		"doubled":     frameParagraph("p", flow, 95, 90, "one", "|", "two", -90, -95),
		"text beside": frameParagraph("p", flow, 90, "one", "|", "two", -90, "after"),
		"not closed":  frameParagraph("p", flow, 90, "one", "|", "two", 90, "three", "|", "four", -90),
	} {
		document, size := frameTestDocument(node), len(node.Content)
		s := &Source{tabbingLines: map[reading.SlotKey]bool{{Owner: 9, Slot: 3}: true, {Owner: 9, Slot: 9}: true}}
		s.frameTabbing(document)
		if document.Nodes["root"].Children[0] != "p" || len(node.Content) != size {
			t.Errorf("%s: %v, %d spans of %d", name, document.Nodes["root"].Children, len(node.Content), size)
		}
	}
}
