package papersource

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/frontmatter"
	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// A title set by hand (decision 216): a paper without \title prints its title as large text at the top of the first page. The first text of
// such a document is taken as its title, recorded as inferred, where its printed size and place leave little doubt; a title that is missed is
// better than a wrong one.

const (
	// titleScale is from how many times the size of the text on a first paragraph is a title: \Large is 1.44 in a class of 10 pt, 1.31 in
	// one of 11 pt and 1.44 in one of 12 pt, \large never more than 1.2.
	titleScale = 1.3
	// A title's letters: fewer are a mark or a running word, more are a text in large type.
	minTitleLetters, maxTitleLetters = 8, 300
)

// boldSeries are the series of the font selection that are bold.
var boldSeries = regexp.MustCompile(`\A[seu]?b[a-z]*\z`)

// noTitle is a line that names a part of a document and not the document.
var noTitle = regexp.MustCompile(`(?i)\A(?:(?:table of )?contents|abstract|summary|introduction|preface|foreword|acknowledge?ments?|references|` +
	`bibliography|index|solutions?|appendix|supplementary materials?|list of (?:figures|tables)|` +
	`(?:chapter|part|section|appendix|lecture)[ .]*(?:[0-9]+|[ivxlc]+|[a-z])?)[.:]?\z`)

// overTitle begins a line that often stands in bold letters over a title, or over a text without one: a draft, a journal, a letterhead, "Exercise 1".
var overTitle = regexp.MustCompile(`(?i)\A(?:the )?(?:preliminary|draft|extended abstract|journal|proceedings|transactions|annals|bulletin|university|department|institute|faculty|school|college|` +
	`(?:exercise|problem|homework|assignment|exam|theorem|lemma|proposition|corollary|definition|question|sheet|week)s? *[0-9])`)

// minBoldWords are the fewest words of a title in bold letters that are not large: a name has two or three.
const minBoldWords = 4

// numberWords are the most words of a line that is the number of a report.
const numberWords = 4

// blockType is the type a paragraph is set in; one is false when its words have several sizes, bold true when all are bold.
type blockType struct {
	size, largest int64
	fonts         []string
	one, bold     bool
}

// typeOf reads the sizes and fonts of a paragraph's words, its formulas and note marks aside; the zero value has no words.
func typeOf(node *paperdoc.Node) blockType {
	var found blockType
	for _, span := range node.Content {
		if span == nil || span.Type != "text" || paperdoc.BlankSpan(span) {
			continue
		}
		size, font := int64(0), ""
		if span.Style != nil && span.Style.SizeSP != nil {
			size = *span.Style.SizeSP
		}
		if span.Style != nil && span.Style.FontName != nil {
			font = *span.Style.FontName
		}
		if found.largest == 0 {
			found.size, found.one, found.bold = size, true, true
		}
		found.bold = found.bold && span.Style != nil && span.Style.Series != nil && boldSeries.MatchString(*span.Style.Series)
		found.one = found.one && size == found.size
		found.size, found.largest = min(found.size, size), max(found.largest, size)
		if !slices.Contains(found.fonts, font) {
			found.fonts = append(found.fonts, font)
		}
	}
	slices.Sort(found.fonts)
	return found
}

// onlyWords reports whether a block is a paragraph of words, formulas and note marks alone.
func onlyWords(node *paperdoc.Node) bool {
	return node != nil && node.Type == "paragraph" && !slices.ContainsFunc(node.Content, func(span *paperdoc.Span) bool {
		return span == nil || span.Type != "text" && span.Type != "math" && span.Type != "note_reference"
	})
}

// aboveRule is a paragraph without the rule its last line is, which a title page prints under the title (books/0005); the same node when it has none.
func aboveRule(node *paperdoc.Node) *paperdoc.Node {
	if node == nil {
		return nil
	}
	last := len(node.Content) - 1
	for last >= 0 && node.Content[last] != nil && paperdoc.BlankSpan(node.Content[last]) {
		last--
	}
	if last < 1 || node.Content[last] == nil || !paperdoc.AcrossRule(node.Content[last]) || node.Content[last].MarginRightSP != nil {
		return node // a rule wider than its line has margins (decision 272, review)
	}
	words := *node
	words.Content = node.Content[:last]
	return &words
}

// beforeTitle reports whether a block may stand above a title: a picture, a rule or nothing.
func beforeTitle(node *paperdoc.Node) bool {
	return node != nil && node.Type == "paragraph" && !slices.ContainsFunc(node.Content, func(span *paperdoc.Span) bool {
		return span == nil || span.Type != "image" && span.Type != "rule" && !paperdoc.BlankSpan(span)
	})
}

// numberOverTitle reports whether a block is what reports print over their title, in letters too small for one: words at the right edge, as
// their number and its date (papers4/1142), or lines of a few words that all hold a digit, as their numbers (papers4/1079).
func numberOverTitle(node *paperdoc.Node, text int64) bool {
	if !onlyWords(node) || float64(typeOf(node).largest) >= titleScale*float64(text) {
		return false
	}
	return node.Align != nil && *node.Align == "right" || !slices.ContainsFunc(paperdoc.ForcedLines(node.Content), func(line []*paperdoc.Span) bool {
		var words strings.Builder
		for _, span := range line {
			words.WriteString(textOfSpan(span))
		}
		return len(strings.Fields(words.String())) > numberWords || !strings.ContainsAny(words.String(), "0123456789")
	})
}

// textSize is the size most of the words in the paragraphs of a document have.
func textSize(document *paperdoc.Document) int64 {
	letters := map[int64]int{}
	for _, id := range document.MainBlockOrder {
		node := document.Nodes[id]
		if node == nil || node.Type != "paragraph" {
			continue
		}
		for _, span := range node.Content {
			if size := paperdoc.TextSize(span); size > 0 {
				letters[size] += len([]rune(textOfSpan(span)))
			}
		}
	}
	best := int64(0)
	for size, count := range letters {
		if count > letters[best] || count == letters[best] && size > best {
			best = size
		}
	}
	return best
}

func textOfSpan(span *paperdoc.Span) string {
	if span.Text == nil {
		return ""
	}
	return *span.Text
}

// onScreen reports whether the document is a deck: Beamer's, or pages wider than high.
func onScreen(geometry *paperdoc.PageGeometry) bool {
	if geometry == nil {
		return false
	}
	return geometry.Beamer != nil && *geometry.Beamer ||
		geometry.PaperWidthSP != nil && geometry.PaperHeightSP != nil && *geometry.PaperWidthSP > *geometry.PaperHeightSP
}

// titleSetByHand are the paragraphs that print a title in large letters as the first text of the document, the lines of one title; nil when
// the first text is none. firstPage reports whether a block stands on the first page.
func titleSetByHand(document *paperdoc.Document, firstPage func(*paperdoc.Node) bool) []string {
	root := document.Nodes[document.Root]
	if root == nil || onScreen(document.PageGeometry) {
		return nil
	}
	order := document.MainBlockOrder
	underNumber, text := false, textSize(document)
	first := slices.IndexFunc(order, func(id string) bool {
		if numberOverTitle(document.Nodes[id], text) {
			underNumber = true
			return false
		}
		return !beforeTitle(document.Nodes[id])
	})
	if first < 0 {
		return nil
	}
	inTitle := func(id string) bool {
		node := document.Nodes[id]
		return onlyWords(aboveRule(node)) && !node.Beside && slices.Contains(root.Children, id) && firstPage(node)
	}
	if !inTitle(order[first]) {
		return nil
	}
	set := typeOf(document.Nodes[order[first]])
	large := float64(set.size) >= titleScale*float64(text)
	inBold := func(id string) bool {
		align := document.Nodes[id].Align
		return !underNumber && set.bold && set.size >= text && align != nil && *align == "center"
	}
	if !set.one || !large && !inBold(order[first]) {
		return nil
	}
	last := first + 1
	for last < len(order) && aboveRule(document.Nodes[order[last-1]]) == document.Nodes[order[last-1]] && inTitle(order[last]) && typeOf(document.Nodes[order[last]]).same(set) && (large || inBold(order[last])) {
		last++
	}
	if words := wordsOf(document, order[first:last]); !namesDocument(words) || !large && !namesInBold(words) ||
		!largest(document, order[last:], set, !large, firstPage) {
		return nil
	}
	return slices.Clone(order[first:last])
}

// same reports whether two paragraphs are set in one type: the lines of one title. An author's name in letters as large has another font.
func (t blockType) same(other blockType) bool {
	return t.one && other.one && t.size == other.size && slices.Equal(t.fonts, other.fonts)
}

// wordsOf is the text of the blocks, its spaces collapsed.
func wordsOf(document *paperdoc.Document, blocks []string) string {
	var text strings.Builder
	for _, id := range blocks {
		for _, span := range document.Nodes[id].Content {
			if span.Type == "text" {
				text.WriteString(textOfSpan(span))
			}
		}
		text.WriteString(" ")
	}
	return strings.Join(strings.Fields(text.String()), " ")
}

// namesInBold reports whether words in bold letters of the size of the text can be a title: a missed title is better than a wrong one.
func namesInBold(words string) bool {
	return len(strings.Fields(words)) >= minBoldWords && !overTitle.MatchString(words)
}

// namesDocument reports whether a text can be a title by its words: neither a name of a part ("Contents") nor a sentence.
func namesDocument(words string) bool {
	letters := 0
	for _, char := range words {
		if unicode.IsLetter(char) {
			letters++
		}
	}
	return minTitleLetters <= letters && letters <= maxTitleLetters && !strings.HasSuffix(words, ".") && !noTitle.MatchString(words)
}

// largest reports whether the text goes on in smaller letters behind a title, or in letters that are not bold behind a title in bold ones, and
// nothing on the first page before a heading is set in larger ones: the name of a journal over the title (papers5/1405) is no title.
func largest(document *paperdoc.Document, rest []string, title blockType, inBold bool, firstPage func(*paperdoc.Node) bool) bool {
	follows := false
	for _, id := range rest {
		node := document.Nodes[id]
		if node == nil {
			continue
		}
		set := typeOf(node)
		if set.largest == 0 {
			continue
		}
		if follows && !firstPage(node) {
			break
		}
		alike := set.largest >= title.size
		if inBold {
			alike = set.bold
		}
		if !follows && alike || node.Type != "heading" && set.size > title.size {
			return false
		}
		if follows = true; node.Type == "heading" {
			break
		}
	}
	return follows
}

// inferTitle records a title set by hand as the document's, when TeX set nothing in the title role; whether it did.
func (s *Source) inferTitle(stream *StreamInspection, document *paperdoc.Document) bool {
	if s.declaredTitle != "" || slices.ContainsFunc(stream.RoleTitle, func(fact *reading.DiagnosticRecord) bool { return len(fact.Spans) > 0 }) {
		return false
	}
	blocks := titleSetByHand(document, func(node *paperdoc.Node) bool { return s.blockPages[nodeInspectionKey(node)] == 1 })
	if len(blocks) == 0 {
		return false
	}
	title, err := frontpage.BlocksTextTyped(toFrontpageView(document), blocks)
	if err != nil {
		return false
	}
	// A mark of a note, raised in a formula or not, is no part of the name.
	if title = strings.TrimSuffix(frontmatter.TrimTitleMark(title), "^"); title == "" {
		return false
	}
	kept := document.PageDecorations
	document.Frontmatter = &frontpage.Frontmatter{
		Status: "source_bound", Title: title, TitleInferred: true, TitleBlocks: blocks, Language: frontpage.DefaultLanguage,
		Source: frontpage.SourceRef{Path: s.main, SHA256: document.Identity.InputSHA256}, Decorations: kept,
	}
	document.PageDecorations = nil
	if document.CheckFrontpage() != nil {
		document.Frontmatter, document.PageDecorations = nil, kept
		return false
	}
	if s.diagnostics != nil {
		reason, advice := "no title is declared", "; name the title with \\title and print it with \\maketitle"
		if s.blocksWithoutRole(frontmatter.DecodeStreamData(stream.records).RoleFacts)[nodeInspectionKey(document.Nodes[blocks[0]])] {
			reason, advice = "the class prints the title in a way relatex has no profile for", ""
		}
		s.diagnostics.Add("title.inferred", fmt.Sprintf("%s: the first text of the document, set in large or bold letters, is taken as its title, %q%s",
			reason, title, advice), nil)
	}
	return true
}
