package html

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The lines of an algorithm (paperdoc.ProgramLine) stand where TeX set them: a paragraph of one line has its indentation
// itself, a paragraph with forced breaks holds a box for each line. A long line goes on under its own words, a line number
// has a box as wide as its distance to the words, and the bars beside the blocks are borders of empty boxes as high as the
// line, so they run on from line to line and wrap with the text. The rules TeX drew them with stay in their places, hidden:
// one of them is as high as its whole block and would push its line apart. Text and order are those of the content.
//
// All of it is inline style, for readers of EPUB that know no custom properties.

const programCSS = `.program { position: relative; margin: 1rem 0; overflow-wrap: break-word; }
.program + .program { margin-top: -1rem; }
.program [data-program-line] { display: block; position: relative; }
.program [data-program-line="rules"] { font-size: 0; line-height: 0; }
.program [data-kind="text"] { line-height: 0; }
.program * { text-indent: 0; }
.program table [data-kind="text"] { line-height: inherit; }
.program [data-program-across] { display: block !important; }
.program [data-program-number] { display: inline-block; white-space: pre; }
.program [data-program-bar] { position: absolute; top: 0; bottom: 0; width: .35em; border-left: 1px solid currentColor; }
.program [data-program-bar="foot"] { border-bottom: 1px solid currentColor; }
.program [data-frame-hidden] { position: absolute !important; top: 0; left: 0; }
`

const (
	// blankEm is the width of a blank: most lines and the words behind most numbers start with one.
	blankEm = .25
	// farEm is an indentation no nesting reaches: a remark set at the right of the line above. It takes at most
	// farShare of the width, so that it can be read in a narrow window.
	farEm    = 12
	farShare = "60%"
	// farCSS is for narrow windows.
	farCSS = ` .program [data-program-far], .program[data-program-far] { padding-left: 35% !important; }`
)

// ems writes a length in ems of the body type.
func (p *Paper) ems(sp int64) float64 {
	return float64(sp) / float64(max(p.base, 1))
}

func emText(value float64) string {
	return strings.TrimSuffix(strings.TrimRight(strconv.FormatFloat(value, 'f', 2, 64), "0"), ".") + "em"
}

// programLines writes a paragraph of an algorithm: its class and attributes, and its content.
func (p *Paper) programLines(node *paperdoc.Node, content []*paperdoc.Span) (class, attributes, html string) {
	around := p.gridSize
	defer func() { p.gridSize = around }()
	p.gridSize = cmp.Or(p.gridSize, p.programSize(node))
	frame := paperdoc.ProgramFrame(content)
	content = hideRules(content, frame)
	lines := paperdoc.ForcedLines(content)
	if len(lines) != len(node.ProgramLines) {
		return "", "", p.spans(content)
	}
	if len(lines) == 1 {
		attributes, html = p.programLine(node, 0, lines[0])
		return " program", attributes, html
	}
	var builder strings.Builder
	for at, line := range lines {
		kind := ""
		if before, behind := paperdoc.EdgeRules(line); len(before)+len(behind) > 0 && !slices.ContainsFunc(line, printsWords) {
			kind = `="rules"` // the line held nothing but the bar of the block below it
		}
		place, words := p.programLine(node, at, line)
		builder.WriteString(`<span data-program-line` + kind + place + `>` + words + `</span>`)
	}
	if frame != nil && len(p.frameCuts[node.ID]) == 0 { // else ruleframe.go marks the paragraph
		attributes = ` data-frame="box"`
	}
	return " program", attributes, builder.String()
}

// printsWords reports a span a reader sees something of besides a rule.
func printsWords(span *paperdoc.Span) bool { return !paperdoc.BlankSpan(span) && span.Type != "rule" }

// programLine is the attributes that place one line of a paragraph, and its markup.
func (p *Paper) programLine(node *paperdoc.Node, place int, content []*paperdoc.Span) (attributes, html string) {
	line := node.ProgramLines[place]
	before, after := paperdoc.EdgeRules(content)
	content = hideRules(content, append(before, after...))
	widths := p.columnWidths()
	edges := extractAcrossRules(content, widths)
	acrossAttr, acrossStyle := "", ""
	if edges.any() {
		if p.inFloat {
			p.floatRuled = true
		}
		content = hideRules(content, edges.hidden)
		acrossAttr, acrossStyle = acrossRuleAttrs(edges)
	}
	indent := p.ems(line.IndentSP)
	at := slices.IndexFunc(content, printsWords)
	var hang float64
	if line.NumberSP != nil && at >= 0 && numberFits(content[at], line.NumberLength) {
		hang, html = p.numberedLine(line, content, at)
	} else {
		hang, html = p.leadingBlanks(content), p.spans(content)
	}
	if last := lastMark(content); len(widths) == 0 && at >= 0 && last >= 0 && content[last].Extra["frame_hidden"] != true && paperdoc.AcrossRule(content[last]) {
		// The rule below the algorithm, which TeX set on a line of its own: it starts at the algorithm's edge.
		cut := strings.LastIndex(html, `<span data-kind="rule"`)
		html = html[:cut] + strings.Replace(html[cut:], `style="`, `data-program-across style="position:relative;left:`+emText(0-indent)+`;`, 1)
	}
	left, far := emText(indent), ""
	if indent > farEm {
		left, far = "min("+left+","+farShare+")", " data-program-far"
	}
	style := "padding-left:" + left + ";text-indent:" + emText(0-hang)
	if acrossStyle != "" {
		style += ";" + acrossStyle
	}
	return far + acrossAttr + ` style="` + style + `"`, p.programBars(line.Bars) + p.programLevel(node, place) + html
}

// programBars are the bars of the blocks beside a line, as empty boxes.
func (p *Paper) programBars(bars []paperdoc.ProgramBar) string {
	var builder strings.Builder
	for _, bar := range bars {
		foot := ""
		if bar.Foot {
			foot = `="foot"`
		}
		builder.WriteString(`<span data-program-bar` + foot + ` style="left:` + emText(p.ems(bar.AtSP)) + `"></span>`)
	}
	return builder.String()
}

// numberedLine is a line whose number starts the span at the place at: the number in a box as wide as the column TeX
// left for it, and how far the number stands left of the words.
func (p *Paper) numberedLine(line paperdoc.ProgramLine, content []*paperdoc.Span, at int) (hang float64, html string) {
	hang = p.ems(line.IndentSP) - p.ems(*line.NumberSP)
	number, rest := cutNumber(content[at], line.NumberLength)
	behind := content[at+1:]
	if rest != nil {
		behind = append([]*paperdoc.Span{rest}, behind...)
	}
	lead := p.leadingBlanks([]*paperdoc.Span{number})
	width := max(0, lead+hang-p.leadingBlanks(behind))
	html = p.spans(content[:at]) + `<span data-program-number style="width:` + emText(width) + `">` +
		p.spans([]*paperdoc.Span{number}) + `</span>`
	written := p.spans(behind)
	if rest != nil { // the browser check joins the two pieces of the span
		written = strings.Replace(written, "data-kind=", "data-join-cont data-kind=", 1)
	}
	return hang + lead + p.leadingBlanks(content[:at]), html + written
}

// lastMark is the place of the last span that is not blank, -1 for none.
func lastMark(content []*paperdoc.Span) int {
	for at, span := range slices.Backward(content) {
		if !paperdoc.BlankSpan(span) {
			return at
		}
	}
	return -1
}

// hideRules is the content with the rules marked hidden.
func hideRules(content, rules []*paperdoc.Span) []*paperdoc.Span {
	if len(rules) == 0 {
		return content
	}
	marked := slices.Clone(content)
	for at, span := range content {
		if slices.Contains(rules, span) {
			marked[at] = hiddenRule(span)
		}
	}
	return marked
}

func hiddenRule(span *paperdoc.Span) *paperdoc.Span {
	copied := *span
	copied.Extra = map[string]any{}
	maps.Copy(copied.Extra, span.Extra)
	copied.Extra["frame_hidden"] = true
	return &copied
}

// numberFits reports a text span that starts with a number of length characters.
func numberFits(span *paperdoc.Span, length int64) bool {
	return span.Type == "text" && span.Text != nil && int64(utf8.RuneCountInString(strings.TrimLeft(*span.Text, " "))) >= length
}

// cutNumber cuts a span behind its number; the rest is nil when the number is all of it.
func cutNumber(span *paperdoc.Span, length int64) (number, rest *paperdoc.Span) {
	letters := []rune(*span.Text)
	end := int64(len(letters)-utf8.RuneCountInString(strings.TrimLeft(*span.Text, " "))) + length
	if end >= int64(len(letters)) {
		return span, nil
	}
	return spanWithText(span, string(letters[:end])), spanWithText(span, string(letters[end:]))
}

// blankWidths are the widths in ems of the blanks that stand for a printed distance.
var blankWidths = map[rune]float64{' ': blankEm, '\u00a0': blankEm, '\u2002': .5, '\u2003': 1, '\u2004': 1 / 3., '\u2005': .25, '\u2006': 1 / 6., '\u2009': 1 / 6.}

// blanks is the width in ems of the blanks a text starts with, and whether words follow them.
func blanks(text string) (width float64, words bool) {
	for _, sign := range text {
		blank, ok := blankWidths[sign]
		if !ok {
			return width, true
		}
		width += blank
	}
	return width, false
}

// leadingBlanks is the width in ems of the blanks the content starts with, each in its own size.
func (p *Paper) leadingBlanks(content []*paperdoc.Span) float64 {
	width := 0.0
	for _, span := range content {
		if span.Type == "rule" {
			continue
		}
		if span.Type != "text" || span.LineBreak || span.Text == nil {
			break
		}
		size := 1.0
		if span.Style != nil && span.Style.SizeSP != nil {
			size = p.ems(*span.Style.SizeSP)
		}
		blank, words := blanks(*span.Text)
		width += float64(blank * size)
		if words {
			break
		}
	}
	return width
}
