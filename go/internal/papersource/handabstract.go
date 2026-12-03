package papersource

import (
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/frontmatter"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// printedAbstractLabel is the label a hand-set abstract opens with ("Abstract. Hu et. al …", "Abstract: …").
var printedAbstractLabel = regexp.MustCompile(`\A(?i:abstract)\s*[.:—–-]`)

// printedAbstractAlone is a block that prints the label "Abstract" and nothing else.
var printedAbstractAlone = regexp.MustCompile(`\A(?i:abstract)\s*[.:—–-]?\z`)

// frontLabel opens a paragraph of the front matter that follows an abstract and is no part of it ("Key words. …",
// "AMS subject classifications. …", "PACS: …", "Index Terms— …").
var frontLabel = regexp.MustCompile(`\A(?i:key\s*words?|keywords?|index\s+terms|pacs|ams|msc|mathematics\s+subject|` +
	`subject\s+class|jel|ccs|classification)\b`)

// handSetAbstract declares an abstract set by hand, in no role, by its full printed text: the first paragraph before
// the first heading that opens with the label "Abstract" (papers/0130 `\textbf{Abstract}. Hu et. al …`, papers/0139
// `{\uno Abstract}.`) and every paragraph after it up to a heading, a block that is no paragraph or a paragraph a
// front-matter label opens ("Key words.", "PACS:"), each formula as the formula mark ("; printed abstract «…»",
// frontmatter.PrintedAbstract); "" when there is none. The record does not type it (no role marks it): it is declared
// frontmatter.abstract_missing, and the observed check accepts the loss only when the declared text is the printed
// abstract in full (author's ruling, 2026-11-22).
//
// A block that prints the label alone (revtex's `\section*{Abstract}` heading "ABSTRACT", papers4/0950; the heading
// article's `\abstract` prints when called as a command, outside the environment the role taps, papers2/0487) is
// followed by the abstract: the paragraphs after it are named.
func handSetAbstract(document *paperdoc.Document) string {
	if start := handSetAbstractStart(document.Nodes, document.BlockOrder); start >= 0 {
		return frontmatter.PrintedAbstract(abstractParagraphs(document.Nodes, document.BlockOrder[start:]))
	}
	return ""
}

// handSetAbstractStart is the index in order of a hand-set abstract's first paragraph; -1 when there is none.
func handSetAbstractStart(nodes map[string]*paperdoc.Node, order []string) int {
	labelled := false
	for index, id := range order {
		node := nodes[id]
		if node == nil {
			continue
		}
		text := proseBeforeFormula(node)
		switch {
		case (node.Type == "heading" || node.Type == "paragraph") && printedAbstractAlone.MatchString(text):
			labelled = true
		case node.Type == "heading":
			return -1
		case node.Type != "paragraph" || blockText(node) == "":
		case labelled || printedAbstractLabel.MatchString(text):
			return index
		}
	}
	return -1
}

// handSetFrontLines are the declarations of the front-matter lines a label opens after a hand-set abstract and before
// the first heading ("Key words. …", "AMS subject classifications. …": papers/0130), each by its exact printed text
// (frontmatter.PrintedText): the record has no field for them, and the observed check accepts a paragraph after the
// declared abstract only as a role's text or a declared printed line. A line holding a formula names no exact text and
// is not declared.
func handSetFrontLines(document *paperdoc.Document) []string {
	start := handSetAbstractStart(document.Nodes, document.BlockOrder)
	if start < 0 {
		return nil
	}
	lines := []string{}
	for _, id := range document.BlockOrder[start+len(abstractParagraphs(document.Nodes, document.BlockOrder[start:])):] {
		node := document.Nodes[id]
		if node == nil {
			continue
		}
		if node.Type == "heading" {
			break
		}
		text := blockText(node)
		if node.Type != "paragraph" || !frontLabel.MatchString(text) {
			continue
		}
		if declared := frontmatter.PrintedText(text); declared != "" {
			lines = append(lines, declared)
		}
	}
	return lines
}

// abstractParagraphs are the printed texts of the abstract's paragraphs: the first block and the paragraphs after it,
// up to a heading, a block that is no paragraph, an empty paragraph or one a front-matter label opens.
func abstractParagraphs(nodes map[string]*paperdoc.Node, order []string) []string {
	texts := []string{blockText(nodes[order[0]])}
	for _, id := range order[1:] {
		node := nodes[id]
		if node == nil {
			break
		}
		text := blockText(node)
		if node.Type != "paragraph" || text == "" || frontLabel.MatchString(text) {
			break
		}
		texts = append(texts, text)
	}
	return texts
}

// blockText is the text a block prints, each formula as the formula mark.
func blockText(node *paperdoc.Node) string {
	if node == nil {
		return ""
	}
	var text strings.Builder
	for _, span := range node.Content {
		if span == nil {
			continue
		}
		if span.Type == "math" {
			text.WriteString(frontmatter.FormulaMark)
			continue
		}
		if span.Text != nil {
			text.WriteString(*span.Text)
		}
	}
	return strings.TrimSpace(text.String())
}

// proseBeforeFormula is the text a block prints before its first formula.
func proseBeforeFormula(node *paperdoc.Node) string {
	text, _, _ := strings.Cut(blockText(node), frontmatter.FormulaMark)
	return strings.TrimSpace(text)
}
