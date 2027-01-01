package mathml

import (
	"regexp"
	"strings"
)

// A number is a text without attributes, or with the face TeX set its words in (wordface.go); its style is recorded apart (tag_style).

// trailingTag is an equation's printed number set as the last text of a display formula.
var trailingTag = regexp.MustCompile(`<mtext(?: data-relatex-face="[^"]*")?>\s*(\([^()<>\s]{1,16}\)|\[[^\[\]<>\s]{1,16}\])\s*</mtext>((?:</[a-z]+>)+)\z`)

// positionedTag is the same number laid out in positioned boxes: glyph by glyph, or as one run of
// text (a text box inside a formula reads as words, relatex-external-boxes.lua). Empty
// zero-width boxes may follow it: an overfull equation+split sets the number in a cell of its own,
// and the cell's empty boxes after the number are placeholders (papers2/0262).
var positionedTag = regexp.MustCompile(`((?:<mpadded [^>]*><mtext(?: data-relatex-face="[^"]*")?>[^<\s]{1,18}</mtext></mpadded>){1,18})` +
	`(?:<mpadded [^>]*><mspace [^>]*width="0(?:\.0+)?pt"[^>]*/></mpadded>)*((?:</[a-z]+>)+)\z`)

// leadingTag is the number in a box of its own at the head of the line: article with leqno and fleqn sets it in the indent of the
// formula (papers4/0935).
var leadingTag = regexp.MustCompile(`\A<math [^>]*>(?:<mpadded [^>]*>|<mrow>|<mstyle [^>]*>|<mspace [^>]*/>)*?` +
	`((?:<mpadded [^>]*><mtext(?: data-relatex-face="[^"]*")?>[^<\s]{1,18}</mtext></mpadded>){1,18})`)

var (
	formulaToken = regexp.MustCompile(`<m(?:i|n|o)[ >]|<mtext(?: data-relatex-face="[^"]*")?>`)
	glyphText    = regexp.MustCompile(`<mtext(?: data-relatex-face="[^"]*")?>([^<]+)</mtext>`)
	tagText      = regexp.MustCompile(`\A(?:\([^()\s]{1,16}\)|\[[^\[\]\s]{1,16}\])\z`)
)

// SplitEquationTag separates the printed number a flush-left (fleqn) display carries inside
// its line box: the display formula ends with the number as an mtext (or as one positioned
// mtext per glyph). It returns the formula without the number and the number; a formula that
// is nothing but the number, or no display, is returned as it is with no number. The number is
// split off only when TeX recorded it (recorded: the collector marked glyphs of this display as
// its tag, an equation number or \tag); trailing parenthesised text without that record stays in
// the formula, whatever it looks like (papers5/1229: \textbf{f$^{-1}$(\textbf{s})} ends in "(s)").
func SplitEquationTag(source string, recorded bool) (formula, tag string) {
	// A display row that carries its number as its label cell already has it: text that ends the
	// row (an \eqref in a \text{} annotation: amsldoc's "by (3.24)") is the formula's own.
	if !recorded || !strings.Contains(source, `display="block"`) || strings.Contains(source, `intent=":equation-label"`) {
		return source, ""
	}
	if found := trailingTag.FindStringSubmatchIndex(source); found != nil {
		return keepRest(source, found[0], source[found[4]:found[5]], source[found[2]:found[3]])
	}
	found := positionedTag.FindStringSubmatchIndex(source)
	if found == nil {
		return splitLeadingTag(source)
	}
	tag = boxedTag(source[found[2]:found[3]])
	if tag == "" {
		return source, ""
	}
	return keepRest(source, found[0], source[found[4]:found[5]], tag)
}

// boxedTag is the number that the boxes print; "" when they print anything else.
func boxedTag(boxes string) string {
	var glyphs strings.Builder
	for _, match := range glyphText.FindAllStringSubmatch(boxes, -1) {
		glyphs.WriteString(match[1])
	}
	if !tagText.MatchString(glyphs.String()) {
		return ""
	}
	return glyphs.String()
}

func splitLeadingTag(source string) (formula, tag string) {
	found := leadingTag.FindStringSubmatchIndex(source)
	if found == nil {
		return source, ""
	}
	tag = boxedTag(source[found[2]:found[3]])
	if tag == "" || !formulaToken.MatchString(source[found[3]:]) {
		return source, ""
	}
	return source[:found[2]] + source[found[3]:], tag
}

// TagLeads reports whether the number that SplitEquationTag separates is printed before the formula.
func TagLeads(source, tag string) bool {
	_, leading := splitLeadingTag(source)
	return tag != "" && leading == tag
}

// scriptClosers is a closing element that makes the last text a script or a part of a
// construct (an \underbrace label, a subscript, a fraction term): the number of a display is
// set in its line box, never inside one of these.
var scriptClosers = regexp.MustCompile(`</(?:munder|mover|munderover|msub|msup|msubsup|mmultiscripts|mfrac|msqrt|mroot)>`)

// keepRest drops the number at start: the formula keeps what precedes it and the closing
// elements after it; a formula that holds nothing but the number stays whole.
func keepRest(source string, start int, closers, tag string) (string, string) {
	if !formulaToken.MatchString(source[:start]) || scriptClosers.MatchString(closers) {
		return source, ""
	}
	return source[:start] + closers, tag
}
