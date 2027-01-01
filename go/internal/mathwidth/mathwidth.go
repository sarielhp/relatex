// Package mathwidth estimates how wide a browser draws MathML, for the pages that must know it when they are written: which
// displays scroll in an EPUB, which holds no script, and where the columns of an equation of several rows stand.
// Widths are in thousandths of the text size; the letters have about their widths in Latin Modern Math and STIX Two
// Math, the page's math fonts.
package mathwidth

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// Reach is how far to the right of its start a formula prints.
func Reach(formula *pagetree.Node) int { return mathReach(formula, mathStyle{}) }

// Cell is the width of what a cell of a table in a display holds, without the space beside it.
func Cell(cell *pagetree.Node) int {
	return max(sumWidths(cell, mathStyle{}), rowReach(cell, mathStyle{}))
}

// Declared is the width a cell takes in its column: a formula set in a box of no width (\lefteqn) prints beyond it.
func Declared(cell *pagetree.Node) int { return sumWidths(cell, mathStyle{}) }

// mathStyle is TeX's style at a place of a formula: its script level, whether it is display style, and whether
// something beside the place is tall, so that the fences there grow.
type mathStyle struct {
	level         int
	display, tall bool
}

func (s mathStyle) script() mathStyle { return mathStyle{level: s.level + 1} }

// scaled is a width of the text size in the style's size (MathML Core's 0.71 a level, two levels at most).
func (s mathStyle) scaled(width int) int {
	for range min(s.level, 2) {
		width = width * 71 / 100
	}
	return width
}

// letterWidths are the advances of Latin Modern Math's characters, to the nearest 50.
var letterWidths = widthTable(map[int]string{
	0:    "\u2061\u2062\u2063\u2064",
	250:  `𝗂𝗅`,
	300:  `!',.:;[]fijl|˙′⋅𝑙𝖨`,
	350:  ` "-I_𝑖𝑡𝗍𝜄𝜍`,
	400:  `()rst‖ℓ∘∤⌞⟨⟩𝑗𝗌𝜖`,
	450:  `?cez‡↾⌈⌉⌊⌋𝐬𝐭𝐼𝑏𝑐𝑒𝑞𝑟𝑠𝑧𝖾𝗑𝛿𝜀𝜁𝜃𝜉𝜏`,
	500:  "$*/0123456789J\\`ago{}•↓∅∗⋆𝑑𝑓𝑔𝑘𝑜𝑝𝑣𝑦𝔞𝔭𝔮𝗀𝗈𝗉𝗎𝛾𝜂𝜈𝜊𝜌𝜚𝝃",
	550:  `S^bdhknpquvxy~∃∖𝐽𝑎𝑢𝑥𝒛𝖥𝖫𝖲𝛽𝜋𝜎𝜐𝜕`,
	600:  `LZΓℰℵℶ∂⊢⊨⋉⋊𝐤𝐯𝐱𝑆𝑇𝑉𝑌𝑛𝒮𝔸𝔼𝔽𝕃𝕊𝕋𝕍𝖤𝖹𝛤𝜅𝜆𝜇𝜔𝜗𝜘𝜙𝝆`,
	650:  `F¬ℂℙℚℝℤ∀∈∉∧∨∩∪∫∮⊎⊔⊩𝐹𝑃𝒞𝖠𝖡𝖦𝖯𝖱𝖷𝛼𝜑𝜒𝜓`,
	700:  `BCEPTwΛΣΦΩℕ𝐙𝐶𝐿𝑈𝑍𝑤𝒏𝒢𝒥𝒪𝒬𝒱𝔛𝔻𝖣𝖧𝖳𝖴`,
	750:  `ADHNRUVXYΠℒ∼𝐴𝐵𝐸𝑂𝑅𝒫𝒰𝒵𝔪𝖮`,
	800:  `&+<=>@GKOQ±×ΘΨℛℬ−≅≇≍≠≡≤≥≳≺≻⊂⊆⊈⊕⊖⊗⊞⊥□⩽⩾⪯𝐓𝐺𝑁𝑄𝒯𝛴`,
	850:  `#%mΔ⋀⋂⋃⨆𝐂𝐷𝐻𝐾𝑋𝒜𝒟𝒳𝔖𝖬𝛥𝛱𝜛`,
	900:  `Mℱ𝐃𝐇𝐔𝑚`,
	950:  `∏∐△𝑀𝑊𝖶`,
	1000: `…←→↔↠↦↪↷⇒⇔∞≪≫⋯𝒩`,
	1050: `Wℋ∑𝒎𝒲`,
	1100: `⨁⨂`,
	1150: `ℳ`,
	1200: `↣𝐖`,
	1550: `⟵⟶⟸⟹⟺⟼`,
})

func widthTable(rows map[int]string) map[rune]int {
	table := map[rune]int{}
	for width, letters := range rows {
		for _, letter := range letters {
			table[letter] = width
		}
	}
	return table
}

func letterWidth(letter rune) int {
	width, known := letterWidths[letter]
	switch {
	case known:
		return width
	case unicode.IsDigit(letter):
		return 500
	case unicode.IsUpper(letter) || letter >= 0x1D400 && !unicode.IsLower(letter):
		return 750
	case unicode.Is(unicode.Sm, letter):
		return 800
	case unicode.IsMark(letter):
		return 0
	}
	return 550
}

// Text is the width of a text in letters of the text size.
func Text(text string) int {
	width := 0
	for _, letter := range strings.Join(strings.Fields(text), " ") {
		width += letterWidth(letter)
	}
	return width
}

// mathWidth estimates a MathML element's width.
func mathWidth(n *pagetree.Node, style mathStyle) int {
	switch n.Name {
	case "", "annotation", "annotation-xml":
		return 0
	case "math":
		block, _ := n.Attr("display")
		style.display = block == "block"
	case "mstyle":
		style = styled(n, style)
	case "mi", "mn", "mtext", "ms":
		return style.scaled(Text(n.TextContent()))
	case "mo":
		return style.scaled(operatorWidth(n, style))
	case "mspace":
		width, _ := lengthOf(n, "width", style)
		return width + marginBefore(n)
	case "mpadded":
		if width, ok := lengthOf(n, "width", style); ok {
			if box, _ := n.Attr("style"); strings.Contains(box, "max-content") {
				width = max(width, sumWidths(n, style))
			}
			return width
		}
	case "mfrac":
		return fractionWidth(n, style)
	case "msqrt":
		return sumWidths(n, style) + style.scaled(900)
	case "msub", "msup", "msubsup", "mmultiscripts", "mroot":
		return scriptsWidth(n, style)
	case "munder", "mover", "munderover":
		return limitsWidth(n, style)
	case "mtable":
		return tableWidth(n, style)
	}
	return sumWidths(n, style)
}

// marginBefore is what a space moves the sign after it back by: the room beside the first column of a matrix lies under its bracket.
func marginBefore(n *pagetree.Node) int {
	margin, _ := inStyle(n, "margin-inline-start:")
	return margin
}

func sumWidths(n *pagetree.Node, style mathStyle) int {
	style.tall = style.tall || holdsTall(n)
	total := 0
	for _, child := range n.Children {
		total += mathWidth(child, style)
	}
	return total
}

// holdsTall says whether a row has a fraction, a table or a sum with limits in it.
func holdsTall(row *pagetree.Node) bool {
	tall := false
	row.Walk(func(n *pagetree.Node) {
		tall = tall || n.Name == "mfrac" || n.Name == "mtable" || n.Name == "munder" || n.Name == "munderover"
	})
	return tall
}

func styled(n *pagetree.Node, style mathStyle) mathStyle {
	if value, ok := n.Attr("displaystyle"); ok {
		style.display = value == "true"
	}
	if value, ok := n.Attr("scriptlevel"); ok {
		if level, err := strconv.Atoi(value); err == nil {
			style.level = max(level, 0)
		}
	}
	return style
}

// operatorWidth is an operator with the space beside it, in its own size.
func operatorWidth(n *pagetree.Node, style mathStyle) int {
	text := strings.TrimSpace(n.TextContent())
	width := Text(text)
	if style.display && strings.ContainsAny(text, "∑∏∐⋃⋂⨁⨂⨀⋁⋀⨆∫∮") {
		width = width * 7 / 5
	}
	if stretchy, _ := n.Attr("stretchy"); style.tall && stretchy != "false" && strings.ContainsAny(text, "()[]{}⌊⌋⌈⌉") {
		width = width*3/2 + 150
	}
	// A bracket as high as the print's states how wide it is drawn (mathexport/fenceroom.go).
	if drawn, ok := inStyle(n, "width:"); ok {
		width = drawn
	}
	for _, side := range []string{"lspace", "rspace"} {
		space, ok := lengthOf(n, side, mathStyle{})
		if !ok && len(text) > 0 && letterWidth([]rune(text)[0]) >= 700 {
			space = 278
		}
		width += space
	}
	return width
}

func fractionWidth(n *pagetree.Node, style mathStyle) int {
	inner := mathStyle{level: style.level}
	if !style.display {
		inner = style.script()
	}
	return widest(Elements(n), inner) + style.scaled(240)
}

func scriptsWidth(n *pagetree.Node, style mathStyle) int {
	elements := Elements(n)
	if len(elements) == 0 {
		return 0
	}
	return mathWidth(elements[0], style) + widest(elements[1:], style.script()) + style.scaled(60)
}

// limitsWidth is a base with something over or under it; a large operator in text has its limits beside it.
func limitsWidth(n *pagetree.Node, style mathStyle) int {
	elements := Elements(n)
	if len(elements) == 0 {
		return 0
	}
	base, others := mathWidth(elements[0], style), widest(elements[1:], style.script())
	if movable, _ := elements[0].Attr("movablelimits"); movable == "true" && !style.display {
		return base + others
	}
	return max(base, others)
}

func tableWidth(n *pagetree.Node, style mathStyle) int {
	_, columns := tableColumns(n, style)
	total := 0
	for _, column := range columns {
		total += column
	}
	return total
}

// tableColumns are the widths of a table's columns, and the style of its cells.
func tableColumns(n *pagetree.Node, style mathStyle) (mathStyle, []int) {
	inner := mathStyle{level: style.level}
	if value, ok := n.Attr("displaystyle"); ok {
		inner.display = value == "true"
	}
	columns := []int{}
	for _, row := range Elements(n) {
		room := besideCell(n, row)
		for index, cell := range Elements(row) {
			if index == len(columns) {
				columns = append(columns, 0)
			}
			columns[index] = max(columns[index], sumWidths(cell, inner)+style.scaled(cellPadding(cell, room)))
		}
	}
	return inner, columns
}

// besideCell is the room on either side of the cells of a row that state none: the browser's half ex, or beside the columns of an array and a
// matrix TeX's \arraycolsep (html/arraycolumns.go), 5 pt.
func besideCell(table, row *pagetree.Node) int {
	_, class := table.Attr("class")
	_, spacing := table.Attr("columnspacing")
	if class || spacing || len(Elements(row)) < 2 {
		return 220
	}
	return 500
}

// cellPadding is the space beside a cell's formula: what the page writes, or the room of its row.
func cellPadding(cell *pagetree.Node, room int) int {
	total := 0
	for _, side := range []string{"padding-inline-start:", "padding-inline-end:"} {
		if width, ok := inStyle(cell, side); ok {
			total += width
		} else {
			total += room
		}
	}
	return total
}

// inStyle is a length the page writes in an element's style, under the name of its property, "width:".
func inStyle(n *pagetree.Node, property string) (int, bool) {
	style, _ := n.Attr("style")
	for declaration := range strings.SplitSeq(style, ";") {
		if value, found := strings.CutPrefix(declaration, property); found {
			return length(value)
		}
	}
	return 0, false
}

func widest(elements []*pagetree.Node, style mathStyle) int {
	width := 0
	for _, element := range elements {
		width = max(width, mathWidth(element, style))
	}
	return width
}

// Elements are the elements among a node's children.
func Elements(n *pagetree.Node) []*pagetree.Node {
	elements := []*pagetree.Node{}
	for _, child := range n.Children {
		if child.Name != "" {
			elements = append(elements, child)
		}
	}
	return elements
}

// lengthOf is a length attribute; one in em grows with the style's size.
func lengthOf(n *pagetree.Node, name string, style mathStyle) (int, bool) {
	value, _ := n.Attr(name)
	width, ok := length(value)
	if strings.HasSuffix(value, "em") {
		width = style.scaled(width)
	}
	return width, ok
}

// length reads a length in em, pt or px, or a bare 0; the page's text size is 16 px, 12 pt.
func length(value string) (int, bool) {
	value = strings.TrimSpace(value)
	if value == "0" {
		return 0, true
	}
	for unit, size := range map[string]float64{"em": 1000, "pt": 1000.0 / 12, "px": 1000.0 / 16} {
		number, found := strings.CutSuffix(value, unit)
		if amount, err := strconv.ParseFloat(number, 64); found && err == nil {
			return int(amount * size), true
		}
	}
	return 0, false
}
