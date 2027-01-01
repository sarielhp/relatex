package frontmatter

import (
	"html"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// The printed form of the author block (collector step 5): the marks of the role table give the lines of an author
// entry; what a page prints inside a line (a separator between names, a raised affiliation mark, an e-mail address)
// is read here from the line's printed text and the sizes of its glyphs. Nothing here reads the source.

const (
	// markOpen and markClose bracket the printed text of an affiliation mark in a role line; markComma stands for a
	// comma inside one ("1,2"), which is not a separator between names.
	markOpen, markClose, markComma = "", "", ""
	// raisedPercent is the size below which a short run of glyphs beside larger ones is a raised mark.
	raisedPercent = 85
	// longestMark is the longest run of small glyphs read as a mark (a larger run is small print).
	longestMark = 6
)

// markedRoles are the roles whose lines print names and addresses.
var markedRoles = map[string]bool{"authors": true, "address": true, "curraddr": true, "email": true}

// noteAddresses are the profiles whose numbered title notes are addresses (bindNoteEmails): IEEEtran, where a
// conference paper sets "$^{1}$Department …" in \thanks.
var noteAddresses = map[string]bool{"IEEEtran": true}

// printing is what the stream says of how items print: the size of each text font (sp) and the characters of the
// formulas that print a few characters only (a mark: IEEE's \IEEEauthorrefmark, "$^{1,2}$").
type printing struct {
	sizes map[int64]int64
	// formulas is the text of each formula (the token text of its MathML, which is what its nodes print); boxes are the
	// owners captured as a box of their own.
	formulas map[int64]string
	// gradedMarks are the marks of the formulas that print a raised mark and then an IEEE grade (gradedMark).
	gradedMarks map[int64]string
	boxes       map[int64]bool
	// inner are the owners captured as a box of any kind, no paragraph and no row of a table.
	inner map[int64]bool
	// epsilons are the formulas that print the lowered letter of the \LaTeXe logo.
	epsilons map[int64]string
	// footnotes are the owners that are a footnote's text (set at the foot of the page, wherever it was typed).
	footnotes map[int64]bool
	// italic are the text fonts set in an italic or slanted shape.
	italic map[int64]bool
}

var mathTag = regexp.MustCompile(`<[^>]*>`)

// longestFormulaMark is the most characters a formula printed as a mark has, unless it is a list of labels.
const longestFormulaMark = 6

// formulaMarkList is a formula that prints a list of short labels and commas, a mark however long ("a,b,†,∗": PoS
// papers/0211).
var formulaMarkList = regexp.MustCompile(`\A[^,\s]{1,2}(?:,[^,\s]{1,2})+\z`)

// printingOfTyped reads font sizes, formula text, box owners, and footnote owners from typed StreamData.
func printingOfTyped(data StreamData) printing {
	out := printing{
		sizes: map[int64]int64{}, formulas: map[int64]string{}, gradedMarks: map[int64]string{},
		boxes: map[int64]bool{}, inner: map[int64]bool{}, epsilons: map[int64]string{}, footnotes: map[int64]bool{}, italic: map[int64]bool{},
	}
	for _, font := range data.Fonts {
		if font.Shape == "it" || font.Shape == "sl" {
			out.italic[font.Font] = true
		}
		if font.SizeSP > 0 {
			out.sizes[font.Font] = font.SizeSP
		}
	}
	for _, m := range data.Maths {
		out.formulas[m.Formula] = html.UnescapeString(mathTag.ReplaceAllString(m.MathML, ""))
		if match := loweredEpsilon.FindStringSubmatch(m.MathML); match != nil {
			out.epsilons[m.Formula] = norm.NFKC.String(match[1])
		}
		if mark, ok := gradedMark(m.MathML); ok {
			out.gradedMarks[m.Formula] = mark
		}
	}
	for _, flow := range data.Flows {
		out.boxes[flow.Owner] = flow.Group == "hbox"
		out.inner[flow.Owner] = strings.HasSuffix(flow.Group, "box")
		if flow.Role == "footnote" {
			out.footnotes[flow.Owner] = true
		}
	}
	return out
}

// firstSize is the font size of the first glyph of items first..last (1-based), 0 when they hold no text.
func (s printing) firstSize(items []FlowItem, first, last int64) int64 {
	for slot := first; slot <= last && slot <= int64(len(items)); slot++ {
		if item := items[slot-1]; item.Type == "text" {
			return s.itemSize(item)
		}
	}
	return 0
}

// inFormula is whether a box's text is text of one of the formulas.
func (s printing) inFormula(owner int64, text string, formulas []int64) bool {
	key := compact(withoutMarkText(text))
	return s.boxes[owner] && key != "" && slices.ContainsFunc(formulas, func(formula int64) bool {
		return strings.Contains(compact(s.formulas[formula]), key)
	})
}

// spanFormulas are the formulas the items of a fact's spans print.
func spanFormulas(fact RoleFact, owners map[int64][]FlowItem) []int64 {
	var formulas []int64
	for _, span := range fact.Spans {
		items := owners[span.Owner]
		for slot := span.First; slot >= 1 && slot <= span.Last && slot <= int64(len(items)); slot++ {
			if item := items[slot-1]; item.Type == "math" {
				formulas = append(formulas, item.Formula)
			}
		}
	}
	return formulas
}

// printedPart is one flow item as printed text.
type printedPart struct {
	text, space string
	mark        bool
}

// itemSize is the size of an item's font, 0 when unknown (a formula).
func (s printing) itemSize(item FlowItem) int64 {
	if item.Type != "text" {
		return 0
	}
	return s.sizes[item.Style]
}

// markText is the printed text of a formula that is a mark: its characters when it prints a few, else "?" (unknown).
func (s printing) markText(item FlowItem) string {
	text := strings.TrimSpace(s.formulas[item.Formula])
	if mark, ok := s.gradedMarks[item.Formula]; ok {
		text = mark
	}
	if joined := strings.Join(strings.Fields(text), ""); joined != text && formulaMarkList.MatchString(joined) {
		text = joined
	}
	if count := utf8.RuneCountInString(text); item.Type != "math" || count == 0 ||
		count > longestFormulaMark && !formulaMarkList.MatchString(text) || strings.ContainsFunc(text, unicode.IsSpace) {
		return "?"
	}
	return text
}

// printedGradedMark is a formula's MathML that opens with a superscript on nothing (a raised mark) and prints more after
// it.
var printedGradedMark = regexp.MustCompile(`\A<math[^>]*><msup><mrow/>(<mn>[^<]*</mn>|<mi>[^<]*</mi>|<mo[^>]*>[^<]*</mo>|` +
	`<mrow>(?:<m[ino][^>]*>[^<]*</m[ino]>)*</mrow>)</msup>(.*)</math>\z`)

// wholeGrade is text that is only an IEEE membership grade (after the comma that ends a name).
var wholeGrade = regexp.MustCompile(`\A\s*` + printedGrade.String() + `\s*\z`)

// gradedMark is the mark of a formula that prints a raised mark and then only an IEEE grade (IEEEtran's
// "$^{1,2},\emph{Senior Member, IEEE}$" after a name, papers/0146): the superscript's text, "1,2". The grade is no name
// and no mark (splitNames drops it); the whole formula's text is too long to be a mark, so the name lost its labels.
func gradedMark(mathml string) (string, bool) {
	match := printedGradedMark.FindStringSubmatch(mathml)
	if match == nil || !wholeGrade.MatchString(html.UnescapeString(mathTag.ReplaceAllString(match[2], ""))) {
		return "", false
	}
	return html.UnescapeString(mathTag.ReplaceAllString(match[1], "")), true
}

// separatorFormula is a formula that prints a separator no mark is labelled with: a vertical bar, a slash or an
// ampersand ("University of Science $\&$ Technology", papers4/1038).
func separatorFormula(text string) bool {
	return text == "|" || text == "∣" || text == "/" || text == "&"
}

// formulaSeparators drops the separators a formula may print (separatorFormula) from a compared key.
var formulaSeparators = strings.NewReplacer("|", "", "∣", "", "/", "", "&", "")

// copyKey is a line as its copies are compared (outerCopy): no white space, and no separator a formula prints, which a
// box that measured the line's text alone lacks (papers3/0669: the bar of "Center for Astrophysics $|$ Harvard").
func copyKey(text string) string {
	return compact(formulaSeparators.Replace(text))
}

// printedParts are the items first..last (1-based) as text.
func printedParts(items []FlowItem, first, last int64, sizes printing, marked bool) []printedPart {
	var parts []printedPart
	var glyphSizes []int64
	var reference int64
	hasPrevious := false
	previous := int64(0)
	for slot := first; slot <= last && slot <= int64(len(items)); slot++ {
		item := items[slot-1]
		note := item.HasNoteMark
		if note && !marked {
			continue
		}
		_, graded := sizes.gradedMarks[item.Formula]
		if marked && item.Type == "math" && item.HasFormula && hasPrevious && item.Formula == previous && (item.Space == "" || graded) {
			continue
		}
		hasPrevious = item.Type == "math" && item.HasFormula
		if hasPrevious {
			previous = item.Formula
		}
		part := printedPart{text: formulaMark, mark: note, space: item.Space}
		switch {
		case item.Type == "text" && item.Text == "[unmapped]":
			if marked {
				part.text, part.mark = "?", true
			}
		case item.Type == "text":
			part.text = item.Text
		case marked && sizes.formulaLetter(items, slot) != "":
			part.text = sizes.formulaLetter(items, slot)
		case marked:
			part.text, part.mark = sizes.markText(item), true
		}
		size := sizes.itemSize(item)
		if note {
			size = 0
		}
		reference = max(reference, size)
		parts, glyphSizes = append(parts, part), append(glyphSizes, size)
	}
	if marked {
		markRaised(parts, glyphSizes, reference)
	}
	return parts
}

// markList is a longer run of small glyphs that is still a mark: a list of short labels (elsarticle's "a,b,c,d,").
var markList = regexp.MustCompile(`\A[\pL\pN*∗⋆†‡§¶]{1,2}(?:,[\pL\pN*∗⋆†‡§¶]{1,2})+,?\z`)

func partsText(parts []printedPart) string {
	var text strings.Builder
	for _, part := range parts {
		text.WriteString(part.space + part.text)
	}
	return text.String()
}

// markRaised sets the mark flag of the short runs of small glyphs, and of the longer ones that are lists of labels.
func markRaised(parts []printedPart, glyphSizes []int64, reference int64) {
	small := func(at int) bool { return glyphSizes[at] > 0 && glyphSizes[at]*100 < reference*raisedPercent }
	for start := 0; start < len(parts); {
		if !small(start) {
			start++
			continue
		}
		end := start
		for end < len(parts) && small(end) {
			end++
		}
		if !logoLetter(parts, start, end) && (end-start <= longestMark || markList.MatchString(partsText(parts[start:end]))) {
			for at := start; at < end; at++ {
				parts[at].mark = true
			}
		}
		start = end
	}
}

// spanText is the printed text of items first..last (1-based); marks are bracketed by markOpen and markClose, a
// formula outside a mark is the formulaMark.
func spanText(items []FlowItem, first, last int64, sizes printing, marked bool) string {
	var text strings.Builder
	open := false
	for _, part := range printedParts(items, first, last, sizes, marked) {
		if part.mark != open {
			text.WriteString(map[bool]string{true: markOpen, false: markClose}[part.mark])
			open = part.mark
		}
		if part.mark {
			text.WriteString(strings.ReplaceAll(part.text, ",", markComma))
		} else {
			text.WriteString(part.space + part.text)
		}
	}
	if open {
		text.WriteString(markClose)
	}
	return strings.TrimSpace(collapseMarks(text.String()))
}

var (
	markRuns          = regexp.MustCompile(markClose + `\s*` + markOpen)
	markGroup         = regexp.MustCompile(markOpen + `([^` + markClose + `]*)` + markClose)
	printedSeparator  = regexp.MustCompile(`\s*,\s*(?:(?:and|AND)\s+)?|\s+(?:and|AND)(?:\s+|\z)|\s*&\s*`)
	printedEmail      = regexp.MustCompile(`(?:\{[^}]*\}|[\pL\pN._+-]+(?:[!'%~][\pL\pN._+-]+)*)@[\pL\pN-]+(?:\.[\pL\pN-]+)+`)
	printedEmailLabel = regexp.MustCompile(`(?i)\b(?:e[.\-]?mails?\b(?:\s+address(?:es)?)?|electronic\s+(?:mail(?:\s+address(?:es)?)?|address(?:es)?)\b)\s*:?`)
	printedEmailJoin  = regexp.MustCompile(`\A(?i:and|&)\z`)
	printedEmptyList  = regexp.MustCompile(`[{(\[][\s,;]*[})\]]`)
	// printedContactLabel is the label a note of e-mails may open with ("Corresponding author:", "Correspondence
	// address:"), after any note symbol printed as text before it ("*Correspondence address: …"). It is a label only
	// at the opening of the text: the same words inside a sentence ("Please write to the corresponding author …")
	// are that sentence's words, and "Correspondence to ..." opens a sentence, not a label, so neither is matched.
	printedContactLabel = regexp.MustCompile(`(?i)\A(\s*(?:[∗*⋆★✉†‡§¶‖•+]+\s*)?)(?:(?:corresponding|contact)\s+authors?|correspondence\s+address(?:es)?|author\s+to\s+whom\s+correspondence\s+should\s+be\s+addressed)\b`)
	// printedContactAt is the at that introduces the address a leading contact label names ("Corresponding author at …").
	printedContactAt   = regexp.MustCompile(`\A\s+at\s+\p{Lu}`)
	printedOpenList    = regexp.MustCompile(`(?:,|\s(?:and|AND|&))\s*\z`)
	printedOpenAnd     = regexp.MustCompile(`\s(?:and|AND)\s*\z`)
	printedConjunction = regexp.MustCompile(`\A(?:and|AND|And|&)\z`)
	printedSuffix      = regexp.MustCompile(`\A(?:Jr|JR|Sr|SR|II|III|IV|Ph\.?D)\.?\z`)
	unknownMarks       = regexp.MustCompile(`\?+`)
)

// withoutLeadingContactLabel drops a contact label the text opens with, keeping any note symbol before it: only
// where the label is a label, separated from what follows by its punctuation ("Corresponding author. Department …",
// "Corresponding author, Department …", "*Correspondence address: …"), where it stands alone before an e-mail
// ("Corresponding author(bob@…)" once the address is out), or where it introduces an address with "at"
// ("Corresponding author at Department …", the "at" kept for the caller that strips it). A label the text merely
// contains, mid-sentence, is left whole: no printed word of a sentence is cut out of the text typed from it.
func withoutLeadingContactLabel(text string) string {
	at := printedContactLabel.FindStringSubmatchIndex(text)
	if at == nil {
		return text
	}
	prefix, rest := text[:at[3]], text[at[1]:]
	after := strings.TrimLeft(rest, " \t")
	first, size := utf8.DecodeRuneInString(after)
	switch {
	case after == "":
		return prefix
	case first == '(':
		return prefix + after
	case strings.ContainsRune(":.,;-—–", first):
		return prefix + after[size:]
	case printedContactAt.MatchString(rest):
		return prefix + rest
	}
	return text
}

// collapseMarks joins neighbouring marks, a run of formula items ("$^{1,2}$") being one mark.
func collapseMarks(text string) string {
	return unknownMarks.ReplaceAllString(markRuns.ReplaceAllString(text, ""), "?")
}

// withoutMarks is a line without its marks, and the marks (an unknown one, a formula, has no label).
func withoutMarks(line string) (string, []string) {
	var marks []string
	for _, match := range markGroup.FindAllStringSubmatch(line, -1) {
		marks = append(marks, markLabels(match[1])...)
	}
	return squeeze(markGroup.ReplaceAllString(line, "")), marks
}

// printedMarkLabel is one label of a mark: a note symbol (a bullet, a card suit or a plus among them: papers5/1445 labels
// an address "•"), a number or a run of letters ("∗2" is two labels; "aa" is one, see singleLetterMarks).
var printedMarkLabel = regexp.MustCompile(`[∗*⋆★✉†‡§¶‖•♠♣♥♦♯◇⋄+]|\d+|\pL+`)

// markLabels are the labels in the printed text of a mark (commas separate them, or nothing does).
func markLabels(text string) []string {
	return printedMarkLabel.FindAllString(strings.ReplaceAll(text, markComma, " "), -1)
}

func squeeze(text string) string { return strings.Join(strings.Fields(text), " ") }
