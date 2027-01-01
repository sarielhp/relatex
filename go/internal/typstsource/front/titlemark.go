package front

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// titleTail: how many of the title's last words are searched on page 1 (a title of several lines may be broken by a
// formula or a hyphen further up).
const titleTail = 3

// titleCalls: whether the page prints the mark after the title, for a note the model has no call of. Such a note is
// a \thanks of the title (papers/0015's ⋆), or one the page calls elsewhere or nowhere (aastex's \altaffiltext
// notes, whose marks stand on the names, papers5/1245; a \footnotetext, papers2/0297): its mark in the title would
// be one the PDF does not print. A title page 1's words do not show keeps the mark.
func titleCalls(ctx *core.Ctx, mark string) bool {
	blocks := fm(ctx).titleBlocks
	if len(blocks) == 0 {
		return len(ctx.Doc.FirstWords) == 0
	}
	parts := []string{}
	for token := range strings.FieldsSeq(markup.Plain(ctx.Node(blocks[len(blocks)-1]))) {
		if flat := markup.ComparableText(token); flat != "" {
			parts = append(parts, flat)
		}
	}
	parts = parts[max(0, len(parts)-titleTail):]
	if len(parts) == 0 {
		return true
	}
	words, tokens := readableWords(ctx.Doc.FirstWords)
	found := false
	for at := findTokens(tokens, parts, 0); at >= 0; at = findTokens(tokens, parts, at+1) {
		found = true
		if markFollows(words, at+len(parts)-1, parts[len(parts)-1], mark) {
			return true
		}
	}
	return !found
}

// markFollows: the mark stands after the word at index, fused with it or as the next word.
func markFollows(words []pagesetup.LayoutWord, index int, word, mark string) bool {
	after := strings.TrimPrefix(starMark.Replace(strtext.Downcase(words[index].Text)), word)
	if index+1 < len(words) {
		after += " " + starMark.Replace(words[index+1].Text)
	}
	marks := strings.FieldsFunc(after, func(char rune) bool { return strings.ContainsRune(" ,.;:!?)", char) })
	return len(marks) > 0 && strings.HasPrefix(marks[0], starMark.Replace(mark))
}

// starMark: the characters fonts print a star or asterisk mark with, as one.
var starMark = strings.NewReplacer("∗", "*", "⋆", "*", "★", "*")

// indexUncalledNotes: a note the model has no call of goes to the author after whose name page 1 prints its symbol,
// where the name has no such mark in the model (A&A's \thanks in \author, papers/0136): its call goes after the
// name's marks. A number is an affiliation's.
func indexUncalledNotes(ctx *core.Ctx, called map[string]bool) {
	boxes, words, found := nameBoxes(ctx, authorNames(ctx))
	if !found {
		return
	}
	fm(ctx).placedNotes = map[*paperdoc.Span]*paperdoc.Node{}
	for _, id := range ctx.Doc.Document.NoteOrder {
		note := ctx.Node(id)
		mark := core.PrintedMark(note)
		if called[id] || len(note.Callsites) > 0 || mark == "" || !strings.Contains(markSymbols, mark) {
			continue
		}
		for index, box := range boxes {
			author := &fm(ctx).authors[index]
			fused := starMark.Replace(words[box.end].Text)
			if !strings.Contains(fused, starMark.Replace(mark)) || printsMark(*author, mark) {
				continue
			}
			if after := lastMarkOf(ctx, author.Name); after != nil {
				addAuthorNote(author, note)
				fm(ctx).placedNotes[after] = note
			}
			break
		}
	}
}

// printsMark: the model has the mark after the author's name.
func printsMark(author AuthorInfo, mark string) bool {
	return slices.ContainsFunc(authorMarks(author), func(part markPart) bool {
		return strings.Contains(starMark.Replace(part.text), starMark.Replace(mark))
	})
}

// lastMarkOf: the last mark the author blocks set after the name, or the name's own span; nil where no text ends with
// the name.
func lastMarkOf(ctx *core.Ctx, name string) *paperdoc.Span {
	for _, id := range fm(ctx).authorBlocks {
		content := ctx.Node(id).Content
		for index, span := range content {
			if name == "" || span.Type != "text" || !strings.HasSuffix(strtext.Strip(plainTextOf(span)), name) {
				continue
			}
			for index+1 < len(content) && opensMark(ctx, content[index+1]) {
				index++
			}
			return content[index]
		}
	}
	return nil
}

func opensMark(ctx *core.Ctx, span *paperdoc.Span) bool {
	return isRoleMark(ctx, span) || span.Type == "note_reference" || strtext.PtrText(span.Script) == "super"
}

// withPlacedNotes: the spans with the calls indexUncalledNotes placed.
func withPlacedNotes(ctx *core.Ctx, spans []*paperdoc.Span) []*paperdoc.Span {
	placed := []*paperdoc.Span{}
	for _, span := range spans {
		placed = append(placed, span)
		if note, ok := fm(ctx).placedNotes[span]; ok {
			placed = append(placed, &paperdoc.Span{Type: "note_reference", Target: &note.ID})
		}
	}
	return placed
}
