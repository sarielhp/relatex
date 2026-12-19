// Package typstinline holds the Typst writer's inline content (decision 204): styled text, references,
// citations, footnotes, links, inline math and images, and the paragraphs that carry them.
package typstinline

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/roles"
	"github.com/sarielhp/relatex/internal/typstsource/bibliography"
	"github.com/sarielhp/relatex/internal/typstsource/code"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/front"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// ---- paragraphs ----

// Paragraph is a paragraph's markup, in env.
func Paragraph(ctx *core.Ctx, env core.Env, node *paperdoc.Node) string {
	if ctx.Bibliography.StyledBlock(node.ID) {
		return bibliography.StyledItem(ctx, node.ID)
	}
	if len(ctx.Citations.InBlock(node.ID)) > 0 {
		return bibliographyItem(ctx, env, node)
	}
	if ctx.Front.EmailLine(node.ID) {
		return ""
	}
	content := node.Content
	if slices.Contains(ctx.Front.FrontBlocks(), node.ID) {
		content = front.StackedEmailSpans(ctx, node, front.SpacedFrontSpans(content))
	}
	// A paragraph holding only a frame rule (a ruled [H] algorithm's top rule): the rule
	// stands as its own full-width line, as recorded, before inline rule markup can draw it.
	var text string
	if rules := code.SoleFrameRules(env, node); rules != "" {
		text = rules
	} else if code.AlgorithmParagraph(env, node) {
		// An algorithm body set as running text (defect 6) is rebuilt as its lines.
		text = code.AlgorithmText(ctx, env, node)
	} else {
		abstract := abstractText(ctx, node, strtext.ProtectStart(trimTrailingBreak(strtext.Strip(Inline(ctx, env, content, node.ID, ctx.Theorems.HeadSkip(node.ID))))))
		text = code.FrameAroundText(env, content, abstract)
	}
	if text == "" {
		return ""
	}
	if anchors := ctx.AnchorPlacer().Anchors(node.ID); anchors != "" {
		text = anchors + " " + text
	}
	if node.Align != nil {
		return "#align(" + *node.Align + ")[" + text + "]"
	}
	// Title-page lines are centered; a long paragraph before the first section is body text.
	if slices.Contains(ctx.Front.FrontBlocks(), node.ID) && !slices.Contains(ctx.Front.AbstractBlocks(), node.ID) && len(strtext.Fields(markup.Plain(node))) <= 40 {
		return "#align(center)[" + text + "]"
	}
	return text
}

// trimTrailingBreak drops a line break that ends a paragraph: before a closing bracket it
// would read as the escaped bracket and leave the content block unclosed.
func trimTrailingBreak(text string) string {
	for strings.HasSuffix(text, ` \`) {
		text = strtext.Strip(strings.TrimSuffix(text, ` \`))
	}
	return text
}

func abstractText(ctx *core.Ctx, node *paperdoc.Node, text string) string {
	if !slices.Contains(ctx.Front.AbstractBlocks(), node.ID) {
		return text
	}
	if firstAbstractBlock(ctx) == node.ID && !ctx.Front.AbstractRunIn() {
		text = dropAbstractWord(text)
	}
	return text
}

// firstAbstractBlock: the abstract block that prints first, the first one a heading line did not
// consume. Only its leading Abstract word is dropped (the wrapper prints the title); the wrapper now
// opens before its blocks render, so whether it is open no longer tells the first block.
func firstAbstractBlock(ctx *core.Ctx) string {
	for _, id := range ctx.Front.AbstractBlocks() {
		if !ctx.Consumed(id) {
			return id
		}
	}
	return ""
}

// dropAbstractWord is sub(/\A(?:\\?\s)*(?:Abstract|ABSTRACT)[.:—–]?\s*/, ”).
func dropAbstractWord(text string) string {
	runes := []rune(text)
	at := 0
loop:
	for {
		switch {
		case at < len(runes) && strtext.IsSpace(runes[at]):
			at++
		case at+1 < len(runes) && runes[at] == '\\' && strtext.IsSpace(runes[at+1]):
			at += 2
		default:
			break loop
		}
	}
	rest := string(runes[at:])
	word := ""
	for _, candidate := range []string{"Abstract", "ABSTRACT"} {
		if strings.HasPrefix(rest, candidate) {
			word = candidate
			break
		}
	}
	if word == "" {
		return text
	}
	after := []rune(rest[len(word):])
	index := 0
	if index < len(after) && strings.ContainsRune(".:—–", after[index]) {
		index++
	}
	for index < len(after) && strtext.IsSpace(after[index]) {
		index++
	}
	return string(after[index:])
}

// bibliographyItem: an entry printed with its label ([12] ...), or an author-year entry,
// which has none.
func bibliographyItem(ctx *core.Ctx, env core.Env, node *paperdoc.Node) string {
	entries := ctx.Citations.InBlock(node.ID)
	entry, merged := entries[0], entries[1:]
	printed := entry.Number
	pattern := regexp.MustCompile(`\A[ \t\n\v\f\r]*\[?` + regexp.QuoteMeta(printed) + `\]?[ \t\n\v\f\r]*`)
	text := markup.Marked(node)
	location := pattern.FindStringIndex(text)
	skip := 0
	// An author-year item's number is "" (it printed none): the empty pattern finds no label.
	numbered := location != nil && printed != ""
	if numbered {
		skip = strtext.RuneOffset(text, location[1])
	}
	body := strtext.ProtectStart(strtext.Strip(Inline(ctx, env, node.Content, node.ID, skip)))
	var anchors strings.Builder
	for _, other := range merged {
		if !ctx.Citations.Cited(other) {
			continue
		}
		ctx.Labels.Place("cite:"+other.Key, markup.Anchor)
		ctx.Labels.Merge(other.Key)
		anchors.WriteString(" #metadata(none) <" + ctx.LabelReader().Typst("cite:"+other.Key) + ">")
	}
	// A \label in the entry (\label{LastBibItem}) is a link target there.
	if own := ctx.AnchorPlacer().Anchors(node.ID); own != "" {
		anchors.WriteString(" " + own)
	}
	label := "none"
	if numbered {
		label = strtext.TypstString(printed)
	}
	item := "#bibitem(" + label + ")[" + body + anchors.String() + "]"
	if !ctx.Citations.Cited(entry) {
		return item
	}
	name := "cite:" + entry.Key
	ctx.Labels.Place(name, markup.Anchor)
	if numbered {
		ctx.Labels.Place(name, markup.Element)
	}
	return item + " <" + ctx.LabelReader().Typst(name) + ">"
}

// TypstSource is how the registry (schemas/roles.json) says this export treats a container: "children" renders
// only its children, roles.Special has its own case in renderNodeOnly, roles.Omit leaves it out.
func TypstSource(kind string) string {
	role, _ := roles.Lookup(kind)
	return role.TypstSource
}
