package reading

import (
	"strings"
	"testing"
)

func labelWords(words ...string) []*FlowItem {
	var items []*FlowItem
	for _, word := range words {
		items = append(items, &FlowItem{Type: "text", Text: word, Font: 1, Space: " "})
	}
	return items
}

func TestPackedStatementAndItemLabels(t *testing.T) {
	for _, pair := range []struct{ outer, inner string }{{"paragraph", "list_item"}, {"list_item", "theorem"}} {
		outer, inner := []string{"Remark", "1"}, []string{"•"}
		if pair.outer == "list_item" {
			outer, inner = inner, outer
		}
		words := append(append([]string{}, outer...), inner...)
		first := &FlowCandidate{Entity: int64(1), Role: pair.outer, Group: "hbox", ItemLabel: true, Items: labelWords(outer...)}
		second := &FlowCandidate{Entity: int64(3), Role: pair.inner, Group: "hbox", ItemLabel: true, Items: labelWords(inner...)}
		para := &FlowCandidate{Entity: second.Entity, Owner: int64(10), Role: second.Role, Group: "paragraph", Items: labelWords(append(words, "body")...)}
		e := testEvidence(nil, nil)
		e.scopes, _ = newScopes(nil, nil)
		listParent, innerParent := any(first.Entity), any(int64(2))
		if pair.outer == "paragraph" {
			listParent = int64(0)
		}
		if pair.inner == "theorem" {
			innerParent = first.Entity
		}
		e.input.Contexts = []ContextRecord{{Entity: first.Entity, Parent: int64(0)}, {Entity: int64(2), Parent: listParent}, {Entity: second.Entity, Parent: innerParent}}
		e.input.FlowCandidates = []*FlowCandidate{first, second, para}
		bindLeadingLabels(e.input)
		for i, item := range para.Items {
			e.activeSlot = int64(i + 1)
			block := e.proseBlock(para, int64(1))
			block.Content = append(block.Content, &Span{Type: "text", Text: item.Text, HasText: true})
		}
		if len(e.blocks) != 2 || e.blocks[0].Entity != first.Entity || e.blocks[1].Entity != second.Entity || printedText(e.blocks[0]) != strings.Join(outer, "") || printedText(e.blocks[1]) != strings.Join(inner, "")+"body" {
			t.Fatalf("%v: blocks %+v", pair, e.blocks)
		}
		para.Items[0].Font++
		para.leadingLabel = nil
		bindLeadingLabels(e.input)
		if para.leadingLabel != nil {
			t.Fatal("a different font matched the label")
		}
	}
}

func TestTheoremCanShipOnlyItsParentItemMarker(t *testing.T) {
	box := &FlowCandidate{Entity: int64(3), Role: "list_item", Group: "hbox", ItemLabel: true, Items: labelWords("•")}
	for _, test := range []struct {
		parent int64
		words  []string
		owned  bool
	}{{3, []string{"•"}, true}, {2, []string{"•"}, false}, {3, []string{"•", "later"}, false}} {
		para := &FlowCandidate{Entity: int64(4), Role: "theorem", Group: "paragraph", Items: labelWords(test.words...)}
		next := *para
		in := &StreamInput{FlowCandidates: []*FlowCandidate{box, para, &next}, Contexts: []ContextRecord{{Entity: int64(4), Parent: test.parent}}}
		bindLeadingLabels(in)
		if (para.leadingLabel == box) != test.owned || next.leadingLabel != nil {
			t.Fatalf("parent %d, %v: marker ownership", test.parent, test.words)
		}
	}
}
