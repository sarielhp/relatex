package typstinline

import (
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// Notes called in a page-wide float (core.Env.PageFloat: a two-column title block or abstract). Typst 0.15 never
// prints a footnote set inside a float, though it counts it: the notes were lost from the page and the body's notes
// numbered as if they printed. Such a note is written after the float instead, hidden and out of the flow
// (#place(hide[...])): its entry prints at the foot of the page the float opens, and the counter steps there, before
// the body's notes, as it stepped in the float. The float keeps the call's mark (a formula mark) and a reference to
// the note with the note's own numbering.
//
// The writer renders a float's content before it knows where the float ends, so the deferred note is carried in its
// text between FloatNoteOpen and FloatNoteClose, and ReleaseFloatNotes moves it to the next FloatNotesRelease, which
// the float's writer puts after its closing bracket. The three are control characters text.Escape drops from model
// text.
const (
	FloatNoteOpen     = "\x1d"
	FloatNoteClose    = "\x1e"
	FloatNotesRelease = "\x1f"
)

// floatNoteLabel: the note's label name and suffix; a note without a label gets one (fn-N), which a later call of it
// refers to as well.
func floatNoteLabel(ctx *core.Ctx, note *paperdoc.Node, label string) (name, suffix string) {
	name = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(label), "<"), ">")
	if name != "" {
		return name, label
	}
	name = "fn-" + strconv.Itoa(ctx.NoteNumbers.LabelCount()+1)
	ctx.NoteNumbers.SetLabel(note.ID, name)
	return name, " <" + name + ">"
}

// floatNote: the call's reference to the labelled note, and the note itself carried for ReleaseFloatNotes. The
// reference takes the note's own head: a footnote reference prints the referred note's counter in the reference's
// numbering, not the note's ("1" where the note prints "∗").
func floatNote(head, name, footnote string) string {
	reference := head + "(<" + name + ">)"
	if open, ok := strings.CutSuffix(head, ")"); ok {
		reference = open + ", <" + name + ">)"
	}
	return reference + FloatNoteOpen + "#place(hide[" + footnote + "])" + FloatNoteClose
}

// ReleaseFloatNotes moves every carried float note to the next release mark, one per line, in call order, and drops
// the marks. Each float is closed, and its mark set, in the same text it opens in (frontMatterBlock; a book unit and
// the document body end with closeAbstract), so a note is never left inside a float. A note with no release mark
// after it, or marks out of their order, is a writer fault: the stage fails rather than write the note inside the
// float or drop it.
func ReleaseFloatNotes(source string) string {
	marks := FloatNoteOpen + FloatNoteClose + FloatNotesRelease
	if !strings.ContainsAny(source, marks) {
		return source
	}
	var out strings.Builder
	var held []string
	for rest := source; rest != ""; {
		at := strings.IndexAny(rest, marks)
		if at < 0 {
			out.WriteString(rest)
			break
		}
		out.WriteString(rest[:at])
		mark := rest[at : at+1]
		rest = rest[at+1:]
		switch mark {
		case FloatNotesRelease:
			out.WriteString(releasedNotes(held))
			held = nil
		case FloatNoteClose:
			stagefail.Fail("typst writer: a float note's end mark without its start")
		default:
			note, after, closed := strings.Cut(rest, FloatNoteClose)
			if !closed || strings.ContainsAny(note, FloatNoteOpen+FloatNotesRelease) {
				stagefail.Fail("typst writer: a float note without its end mark")
			}
			held = append(held, note)
			rest = after
		}
	}
	if len(held) > 0 {
		stagefail.Fail("typst writer: %d float notes with no float end after them", len(held))
	}
	return out.String()
}

func releasedNotes(notes []string) string {
	if len(notes) == 0 {
		return ""
	}
	return "\n" + strings.Join(notes, "\n")
}
