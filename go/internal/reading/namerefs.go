package reading

import (
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/fold"
)

// \nameref prints the title nameref recorded for the label (the third field of \newlabel, the
// label's "title"): the heading's own words, or the "Key Lemma" of \begin{lemma}[Key Lemma]. A
// use is verified when it prints exactly that title and the target's block shows the title where
// its heading is set; a title with a command in it (an accent, a tie, a formula) is never
// compared, so such a use stays unlinked text.

// plainTitle is the label's recorded title when it is plain text: no command, group, tie or math
// shift, whose words are then what the page prints.
func plainTitle(label *LabelRecord) string {
	title := label.Title
	if strings.ContainsAny(title, `\{}$~^_%#&`) {
		return ""
	}
	return strings.TrimSpace(fold.SqueezeSpace(title, " "))
}

// inlineMath: a formula in a title; the candidate text of a heading holds none of its glyphs.
var inlineMath = regexp.MustCompile(`\$[^$]*\$`)

// locatorTitle is the title as the text of its heading's paragraph holds it: the formulas of the
// title left out ("Round $4$: Selection" sets "Round : Selection"), the rest plain text. It only
// finds the heading; what a \nameref prints is compared with plainTitle.
func locatorTitle(label *LabelRecord) string {
	return plainTitle(&LabelRecord{Title: inlineMath.ReplaceAllString(label.Title, "")})
}

// opensWithTitle: text opens with the title. A run-in heading is followed by its paragraph with only
// glue between them, which the candidate text does not hold ("SI Video.1Restorations of"), so no
// word boundary is asked: the title is the label's own, and the block is the one its position names.
func opensWithTitle(text, title string) bool {
	return strings.HasPrefix(text, title)
}

// blockByID finds a block by its id.
func (e *Evidence) blockByID(id any) *Block {
	if e.blockIndex == nil {
		e.blockIndex = map[any]*Block{}
		for _, block := range e.blocks {
			e.blockIndex[block.ID] = block
		}
	}
	return e.blockIndex[id]
}

// numberedTitle: text opens with the number the target prints and then its title ("3 Methods", "4. Methods").
func numberedTitle(text, number, title string) bool {
	rest, ok := strings.CutPrefix(text, number)
	return ok && number != "" && opensWithTitle(strings.TrimLeft(rest, " .:"), title)
}

// kindWord is the word before the number of a chapter or a caption: "Chapter", "Appendix", "Figure", "Fig.".
var kindWord = regexp.MustCompile(`\A\p{L}+\.? `)

// titleHead: the block's heading text opens with the title ("Pairwise random numbers", a run-in
// "S1 Appendix ..."), or after the number the target prints ("3 Methods", "4. Methods"), which the name of its
// kind may precede ("Chapter 1 Introduction", "Figure 1.1: Overview"), or sets it in parentheses after the
// statement's name and number ("Lemma 4 (Key Lemma)").
func titleHead(text, number, title string) bool {
	text = strings.TrimSpace(fold.SqueezeSpace(text, " "))
	if opensWithTitle(text, title) || numberedTitle(text, number, title) || numberedTitle(kindWord.ReplaceAllString(text, ""), number, title) {
		return true
	}
	before, _, found := strings.Cut(text, "("+title+")")
	if !found || number == "" {
		return false
	}
	before = strings.TrimSpace(before)
	words := strings.TrimSpace(strings.TrimSuffix(before, number))
	return strings.HasSuffix(before, number) && len(strings.Fields(words)) <= 3 && !strings.ContainsAny(words, "0123456789")
}

// namerefSelector is the selector of \nameref: its use is the third field of \newlabel.
const namerefSelector = `\@thirdoffive`

// namerefUse: a \nameref prints the target's title, and the target's block shows that title. That of a mark behind a \phantomsection is the
// title of the heading before it, which the marked place does not show; its link leads to the place all the same.
func (e *Evidence) namerefUse(target *Target, printed string) bool {
	title := e.titles[target.Label]
	if title == "" || printed != title {
		return false
	}
	if target.record != nil && starredMark(target.record) && len(e.treeHeadingBlocks(target.record)) == 0 {
		return true
	}
	block := e.blockByID(target.Block)
	return block != nil && titleHead(leadingText(block), target.Number, title)
}
