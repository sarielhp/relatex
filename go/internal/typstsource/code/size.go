package code

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// A listing keeps LaTeX's columns (decision 120): Typst sets code at 0.8 of the text's size in a face wider than most
// typewriter faces, and a line LaTeX just fits ran over into a second one (papers5/1392). The build's glyph positions
// give the width of a column in print, and the listing is set at the size at which Typst's face has that width.

// rawAdvance is the width of a letter of DejaVu Sans Mono, the face Typst sets code in, in ems.
const rawAdvance = 1233.0 / 2048

// lineNumber is the number a printed line opens with, which need not stand on the columns of its code.
var lineNumber = regexp.MustCompile(`\A\s*\d+\s`)

// printedLine is one line of a listing as LaTeX set it.
type printedLine struct {
	columns int     // its characters, spaces included
	broken  bool    // LaTeX broke it over two printed lines or more
	span    int     // the columns from the first to the last letter that was measured
	width   float64 // the width of one of them in bp
}

// sized sets a listing's markup at the size that gives its letters the width they have in print. Of the lines LaTeX did
// not break, the longest must fit.
func sized(ctx *core.Ctx, paragraphs []string, body string) string {
	longest, best := 0, printedLine{}
	for _, id := range paragraphs {
		line := measuredLine(ctx, id)
		if !line.broken {
			longest = max(longest, line.columns)
		}
		if line.span > best.span {
			best = line
		}
	}
	if body == "" || best.width <= 0 {
		return body
	}
	size := strconv.FormatFloat(strtext.RubyRound(best.width/rawAdvance), 'f', -1, 64)
	return "#ltd-listing(" + size + "pt, " + strconv.Itoa(longest) + ")[" + body + "]"
}

// lineText is a line's text up to the first formula or picture in it, and the number of all its characters.
func lineText(node *paperdoc.Node) (text string, columns int) {
	var letters strings.Builder
	whole := true
	for _, span := range node.Content {
		value := strtext.PtrText(span.Text)
		columns += len([]rune(value))
		whole = whole && (span.Type == "text" || span.Type == "rule")
		if whole {
			letters.WriteString(value)
		}
	}
	return letters.String(), columns
}

// measuredLine reads a line's columns off the positions of its letters, those of lineText. A line whose glyphs are not its
// letters one by one has no width.
func measuredLine(ctx *core.Ctx, id string) printedLine {
	text, columns := lineText(ctx.Node(id))
	line := printedLine{columns: columns}
	if columns == 0 || ctx.Page.Printed == nil {
		return line
	}
	glyphs := ctx.Page.Printed.Glyphs(id)
	number := len([]rune(lineNumber.FindString(text)))
	first, last := -1, -1
	var from, to pagesetup.Glyph
	at := 0
	for column, letter := range []rune(text) {
		if unicode.IsSpace(letter) {
			continue
		}
		if at == len(glyphs) || glyphs[at].Text != string(letter) {
			break
		}
		glyph := glyphs[at]
		at++
		if column < number {
			continue
		}
		if first < 0 {
			first, from = column, glyph
		} else if below(from, glyph) {
			break
		}
		last, to = column, glyph
	}
	for _, glyph := range glyphs {
		line.broken = line.broken || below(glyphs[0], glyph)
	}
	if last > first {
		line.span, line.width = last-first, (to.X-from.X)/float64(last-first)
	}
	return line
}

// below tells whether a glyph stands on a later printed line than the first: lower and not a script's distance, or on a later page.
func below(first, glyph pagesetup.Glyph) bool {
	return glyph.Page != first.Page || glyph.Y-first.Y > scriptDrop
}

// scriptDrop is the most a script stands below its line, in bp; the lines of the smallest code are further apart.
const scriptDrop = 4.0
