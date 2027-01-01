package paperdoc

import "testing"

func panelDocument(panels ...*Panel) *Document {
	doc := &Document{Nodes: map[string]*Node{"d": {ID: "d", Type: "document"}}}
	for at, panel := range panels {
		id := string(rune('a' + at))
		doc.Nodes[id] = &Node{ID: id, Type: "paragraph", Panel: panel}
		doc.Nodes["d"].Children = append(doc.Nodes["d"].Children, id)
	}
	return doc
}

func TestValidatePanels(t *testing.T) {
	gray := func(number int64) *Panel { return &Panel{Number: number, Fill: "#cccccc"} }
	framed := func(number int64, title bool) *Panel {
		return &Panel{Number: number, Fill: "#cccccc", Line: "#0000ff", LinePt: 1, Title: title}
	}
	for name, test := range map[string]struct {
		panels []*Panel
		valid  bool
	}{
		"two boxes":                  {[]*Panel{gray(1), gray(1), nil, gray(2)}, true},
		"a title and its text":       {[]*Panel{framed(1, true), framed(1, false)}, true},
		"a box of nothing":           {[]*Panel{{Number: 1}}, false},
		"a box without a number":     {[]*Panel{gray(0)}, false},
		"no colour":                  {[]*Panel{{Number: 1, Fill: "red"}}, false},
		"a frame of no thickness":    {[]*Panel{{Number: 1, Line: "#0000ff"}}, false},
		"a frame of great thickness": {[]*Panel{{Number: 1, Line: "#0000ff", LinePt: 8}}, false},
		"the parts of a box apart":   {[]*Panel{gray(1), nil, gray(1)}, false},
		"a frame of part of a box":   {[]*Panel{gray(1), framed(1, false)}, false},
		"a title behind the text":    {[]*Panel{framed(1, false), framed(1, true)}, false},
	} {
		if got := panelsAreValid(panelDocument(test.panels...)); got != test.valid {
			t.Errorf("%s: valid %v", name, got)
		}
	}
}

func panelsAreValid(doc *Document) (valid bool) {
	defer func() { valid = recover() == nil }()
	validatePanels(doc, "d")
	return true
}

// What is no box stays in the record, where the validation refuses it; a box is read as it is written.
func TestReadPanel(t *testing.T) {
	want := &Panel{Number: 3, Fill: "#cccccc", Line: "#0000ff", LinePt: 0.5, Title: true}
	read := func(raw map[string]any) (*Node, map[string]any) {
		node, rest := &Node{}, map[string]any{"panel": raw}
		node.readPanel(&fields{rest: rest})
		return node, rest
	}
	if node, rest := read(want.Map()); node.Panel == nil || *node.Panel != *want || len(rest) != 0 {
		t.Errorf("read %+v, left %v", node.Panel, rest)
	}
	for _, raw := range []map[string]any{{"number": "1"}, {"number": int64(1), "shadow": true}} {
		if node, rest := read(raw); node.Panel != nil || len(rest) != 1 {
			t.Errorf("%v was read as %+v", raw, node.Panel)
		}
	}
}
