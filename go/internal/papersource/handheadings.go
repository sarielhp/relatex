package papersource

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Headings set by hand (decision 247): {\bf 1 The model} on a line of its own is a heading for the eye only. Two forms leave little doubt, a
// line that only names a part every paper has, and lines whose numbers count up from 1 with text between them. A missed heading is better
// than a wrong one.

const (
	// headingScale is from how many times the size of the text on a line is set in large letters.
	headingScale = 1.15
	// maxHeadingLetters are the most letters of such a line, longText the fewest of a paragraph of text: a list of contents has none
	// between its lines.
	maxHeadingLetters, longText = 110, 100
	// minHandSections are the fewest numbered lines that count as the sections of a paper.
	minHandSections = 2
)

var (
	partName     = regexp.MustCompile(`(?i)\A(?:references|bibliography|acknowledge?ments?|appendix|appendices)[.:]?\z`)
	numberedLine = regexp.MustCompile(`\A([0-9]+(?:\.[0-9]+)*)[.)]?\s+\p{L}`)
)

// handLine is a paragraph of the text as the rule reads it.
type handLine struct {
	id     string
	head   bool  // a heading of the document
	text   bool  // a paragraph of text, or a list, a theorem or a display: no list of contents has one
	number []int // that of a line set apart that begins with one
	part   bool  // a line set apart that names a part
}

// headingsByHand are the lines of a document set by hand as headings, with their levels: 1 for a section's.
func headingsByHand(document *paperdoc.Document) []paperdoc.InferredHeading {
	if document.Nodes[document.Root] == nil || onScreen(document.PageGeometry) {
		return nil
	}
	depths, lines := sectionDepths(document), handLines(document)
	levels := map[string]int{}
	for at, line := range lines {
		if line.part && at+1 < len(lines) {
			levels[line.id] = 1
		}
	}
	for _, line := range countedLines(lines) {
		levels[line.id] = depths[line.id] + len(line.number)
	}
	var found []paperdoc.InferredHeading
	for _, line := range lines {
		if level := levels[line.id]; level > 0 {
			found = append(found, paperdoc.InferredHeading{Block: line.id, Level: level})
		}
	}
	return found
}

// handLines reads the paragraphs that print something, and the blocks of other types; those of a title set by hand are none.
func handLines(document *paperdoc.Document) []handLine {
	depths, text, title := sectionDepths(document), textSize(document), map[string]bool{}
	if document.Frontmatter != nil {
		for _, id := range document.Frontmatter.TitleBlocks {
			title[id] = true
		}
	}
	var lines []handLine
	for _, id := range document.MainBlockOrder {
		node := document.Nodes[id]
		if node == nil || title[id] {
			continue
		}
		if node.Type != "paragraph" {
			lines = append(lines, handLine{id: id, head: node.Type == "heading", text: node.Type != "heading"})
			continue
		}
		words := wordsOf(document, []string{id})
		if words == "" {
			continue
		}
		line := handLine{id: id, text: len([]rune(words)) >= longText}
		if _, inText := depths[id]; inText {
			line.part, line.number = setApart(node, words, text)
		}
		lines = append(lines, line)
	}
	return lines
}

// setApart tells of a short line of words alone whether it is set as a part's name, and the number it begins with when it is set as a heading.
func setApart(node *paperdoc.Node, words string, text int64) (part bool, number []int) {
	if !onlyWords(node) || node.Beside || len([]rune(words)) > maxHeadingLetters {
		return false, nil
	}
	set := typeOf(node)
	apart := set.bold || text > 0 && float64(set.size) >= headingScale*float64(text) || smallCaps(node)
	if match := numberedLine.FindStringSubmatch(words); match != nil && apart && !strings.HasSuffix(words, ".") {
		number = numbersOf(match[1])
	}
	return partName.MatchString(words) && (apart || node.Align != nil && *node.Align == "center"), number
}

// countedLines are the lines whose numbers count up from 1, each with text behind the one before; a heading of the document ends the count.
func countedLines(lines []handLine) []handLine {
	var counted, run []handLine
	finish := func() {
		sections := 0
		for _, line := range run {
			if len(line.number) == 1 {
				sections++
			}
		}
		if sections >= minHandSections {
			counted = append(counted, run...)
		}
		run = nil
	}
	text := false
	for _, line := range lines {
		switch {
		case line.head:
			finish()
		case line.number == nil:
			text = text || line.text
			continue
		case len(line.number) == 1 && line.number[0] == 1:
			finish()
			run = append(run, line)
		case len(run) > 0 && nextNumber(run[len(run)-1].number, line.number, text):
			run = append(run, line)
		default:
			continue
		}
		text = false
	}
	finish()
	return counted
}

// nextNumber tells that a number is the next one: 2 or 1.1 behind 1, 1.2 or 2 behind 1.1. Text stands between them, but for the first part of a section.
func nextNumber(before, next []int, text bool) bool {
	last := len(next) - 1
	if len(next) == len(before)+1 {
		return next[last] == 1 && samePart(before, next)
	}
	return text && len(next) <= len(before) && next[last] == before[last]+1 && samePart(before[:last], next)
}

func samePart(part, number []int) bool {
	for at, value := range part {
		if number[at] != value {
			return false
		}
	}
	return true
}

func numbersOf(text string) []int {
	var numbers []int
	for piece := range strings.SplitSeq(text, ".") {
		value, err := strconv.Atoi(piece)
		if err != nil {
			return nil
		}
		numbers = append(numbers, value)
	}
	return numbers
}

func smallCaps(node *paperdoc.Node) bool {
	for _, span := range node.Content {
		if span.Type == "text" && !paperdoc.BlankSpan(span) && (span.Style == nil || span.Style.Shape == nil || !strings.Contains(*span.Style.Shape, "sc")) {
			return false
		}
	}
	return true
}

// sectionDepths is how many sections hold each block that stands in the text itself, in no list, box or float.
func sectionDepths(document *paperdoc.Document) map[string]int {
	depths := map[string]int{}
	var enter func(id string, depth int)
	enter = func(id string, depth int) {
		node := document.Nodes[id]
		if node == nil {
			return
		}
		for _, child := range node.Children {
			if inside := document.Nodes[child]; inside != nil && inside.Type == "section" {
				enter(child, depth+1)
				continue
			}
			depths[child] = depth
		}
	}
	enter(document.Root, 0)
	return depths
}

// recordInferred records what the source of a document does not say: its name, and the headings and authors set by hand.
func (s *Source) recordInferred(document *paperdoc.Document) {
	s.recordPageTitle(document)
	s.inferHeadings(document)
	s.inferAuthors(document)
}

// inferHeadings records the headings set by hand and says so.
func (s *Source) inferHeadings(document *paperdoc.Document) {
	if document == nil {
		return
	}
	found := headingsByHand(document)
	if len(found) == 0 {
		return
	}
	document.SetInferredHeadings(found)
	if s.diagnostics == nil {
		return
	}
	names := make([]string, len(found))
	for at, heading := range found {
		names[at] = strconv.Quote(wordsOf(document, []string{heading.Block}))
	}
	s.diagnostics.Add("heading.inferred", fmt.Sprintf("%s set by hand, taken as headings: %s; set them with \\section", countedNames(len(names)), strings.Join(names, ", ")), nil)
}

func countedNames(count int) string {
	if count == 1 {
		return "1 line"
	}
	return strconv.Itoa(count) + " lines"
}
