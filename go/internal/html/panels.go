package html

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The boxes TeX printed around blocks (paperdoc.Panel): the page draws one box around the blocks of each, on the same ground and with the same
// frame. The box is no node of the document, so its element has no name of its own (browser_inventory.js reads the blocks through it and
// measures the box). The rules TeX's record has of the frame or the ground stay among the spans and do not show.

// panelCSS sets a box and its title. The hidden rules are as wide as the printed box and must not widen the page's. A frame that TeX's own rules made
// is that of the box.
const panelCSS = `.panel { position: relative; margin: 1.25rem 0; padding: .6rem 1rem; box-sizing: border-box; }
.panel > :first-child, .panel > [role="doc-pagebreak"]:first-child + * { margin-top: 0; }
.panel > :last-child, .panel > :last-child > .list_item:last-child, .panel > :last-child > .list_item:last-child > :last-child { margin-bottom: 0; }
.panel > [data-panel-title][data-fill-box] { margin: -.6rem -1rem .6rem; padding: .3rem 1rem; }
.panel [data-frame-hidden] { position: absolute !important; top: 0; left: 0; max-width: 100%; }
.panel > p:has(> [data-frame-hidden]:only-child) { margin: 0; height: 0; }
.panel > p:has(> [data-frame-hidden]:only-child):first-child + * { margin-top: 0; }
.panel > .framed { margin: 0; padding: 0; border: 0; }
`

// panelRun is the box that is open while a node's children are written.
type panelRun struct {
	open *paperdoc.Panel
	// outer is the ground around the box.
	outer string
}

// step closes the box before a child that is not in it and opens the child's own. It sets the ground the child is written on.
func (p *Paper) stepPanel(run *panelRun, children []string, index int, listed bool) string {
	markup := ""
	var own *paperdoc.Panel
	if index < len(children) && !listed {
		own = p.node(children[index]).Panel
	}
	if run.open != nil && (own == nil || own.Number != run.open.Number) {
		markup, p.cellFill, run.open = "</div>", run.outer, nil
	}
	if own == nil {
		return markup
	}
	if run.open == nil {
		run.outer, run.open = p.cellFill, own
		markup += p.panelOpening(children[index:], own.Number)
	}
	p.cellFill = run.outer
	if own.Fill != "" {
		p.cellFill = own.Fill
	}
	return markup
}

// panelOpening is the opening tag of a box, on the ground of its text: a title may have another.
func (p *Paper) panelOpening(children []string, number int64) string {
	fill, line := "", ""
	for _, child := range children {
		own := p.node(child).Panel
		if own == nil || own.Number != number {
			break
		}
		fill = own.Fill
		if own.Line != "" {
			line = ` style="border:` + strconv.FormatFloat(own.LinePt, 'f', -1, 64) + `pt solid ` + own.Line
			if own.Sides {
				line += `;border-block:0`
			}
			line += `"`
		}
		if !own.Title {
			break
		}
	}
	return `<div class="panel"` + fillBox(fill) + line + `>`
}

func fillBox(fill string) string {
	if fill == "" {
		return ""
	}
	return fmt.Sprintf(` data-fill-box="%s"`, strings.TrimPrefix(fill, "#"))
}

// panelTitle marks the title of a box, on its own ground.
func (p *Paper) panelTitle(rendered, identifier string) string {
	if own := p.node(identifier).Panel; own != nil && own.Title {
		return addOpeningAttr(rendered, "<p ", "data-panel-title"+fillBox(own.Fill))
	}
	return rendered
}

// hidePanelRules leaves out what TeX's record has of the box itself: its ground, and the rules of its frame at the start and the end of a
// paragraph.
func (p *Paper) hidePanelRules(identifier string) {
	node := p.node(identifier)
	if node.Panel == nil || node.Type != "paragraph" {
		return
	}
	hide := func(index int) bool {
		span := node.Content[index]
		ground := node.Panel.Fill != "" && contrast.FillOfSpan(span) == node.Panel.Fill
		frame := node.Panel.Line != "" && (isHorizontal(span) || isVertical(span))
		if ground || frame {
			p.cutRules(identifier, index)
		}
		return ground || frame || blankSpan(span)
	}
	first := 0
	for first < len(node.Content) && hide(first) {
		first++
	}
	for last := len(node.Content) - 1; last > first && hide(last); last-- {
		continue
	}
}
