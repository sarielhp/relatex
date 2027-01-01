package paperdoc

import (
	"regexp"
	"slices"

	"github.com/sarielhp/relatex/internal/canonjson"
)

// Panel is the box a block is printed in, alone or with the blocks beside it: on a ground of its own, in a frame, or both (a shaded
// paragraph, a tcolorbox). The blocks of one box follow each other in one parent and have one Number.
type Panel struct {
	Number int64
	// Fill is the ground behind the block (#rrggbb), "" for the paper's.
	Fill string
	// Line is the colour of the frame, "" for none, and LinePt its thickness in pt.
	Line   string
	LinePt float64
	// Sides: the frame has its left and its right line alone.
	Sides bool
	// Title: the block is the title of the box, printed at its top.
	Title bool
}

// mostPanelLine is the thickest frame of a box, in pt.
const mostPanelLine = 7

var panelColor = regexp.MustCompile(`\A#[0-9a-f]{6}\z`)

// Map serializes Panel as its JSON object.
func (p *Panel) Map() map[string]any {
	m := map[string]any{"number": p.Number}
	if p.Fill != "" {
		m["fill"] = p.Fill
	}
	if p.Line != "" {
		m["line"], m["line_pt"] = p.Line, p.LinePt
	}
	if p.Sides {
		m["sides"] = true
	}
	if p.Title {
		m["title"] = true
	}
	return m
}

func (node *Node) readPanel(f *fields) {
	raw, ok := f.rest["panel"].(map[string]any)
	if !ok {
		return
	}
	panel := &Panel{}
	for key, value := range raw {
		ok := false
		switch key {
		case "number":
			panel.Number, ok = value.(int64)
		case "fill":
			panel.Fill, ok = value.(string)
		case "line":
			panel.Line, ok = value.(string)
		case "line_pt":
			panel.LinePt, ok = canonjson.AsNumber(value)
		case "sides":
			panel.Sides, ok = value.(bool)
		case "title":
			panel.Title, ok = value.(bool)
		}
		if !ok {
			return // left among the extra fields, which validatePanels refuses
		}
	}
	node.Panel = panel
	delete(f.rest, "panel")
}

// validatePanels checks the boxes of a parent's children: their fields, and that the blocks of one box follow each other and have one frame,
// a title before the others.
func validatePanels(doc *Document, id string) {
	node := doc.Nodes[id]
	if node == nil {
		return
	}
	if hasExtraKey(node.Extra, "panel") {
		fail("Invalid panel")
	}
	var last *Panel
	ended := []int64{}
	for _, child := range node.Children {
		own := (*Panel)(nil)
		if block := doc.Nodes[child]; block != nil {
			own = block.Panel
		}
		if last != nil && (own == nil || own.Number != last.Number) {
			ended = append(ended, last.Number)
		}
		if own != nil {
			validatePanel(own, last, ended)
		}
		last = own
	}
}

func validatePanel(own, last *Panel, ended []int64) {
	if own.Number < 1 || own.Fill == "" && own.Line == "" && !own.Title || own.Fill != "" && !panelColor.MatchString(own.Fill) {
		fail("Invalid panel")
	}
	if own.Sides && own.Line == "" || (own.Line == "") != (own.LinePt == 0) || own.Line != "" && (!panelColor.MatchString(own.Line) || !finiteInRange(own.LinePt, mostPanelLine)) {
		fail("Invalid line of a panel")
	}
	if slices.Contains(ended, own.Number) {
		fail("The blocks of a panel stand apart")
	}
	if last != nil && last.Number == own.Number && (last.Line != own.Line || last.LinePt != own.LinePt || last.Sides != own.Sides || own.Title && !last.Title) {
		fail("The blocks of a panel differ")
	}
}
