package typstinline

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// A bare \footnotetext before any \footnote prints LaTeX's mark "0" while the footnote series
// is at 0: the planned update is -1, which Typst's footnote counter cannot hold. The note
// prints the constant mark "0", writes no negative update, and restores the counter so the
// following ordinary \footnote keeps its number.
func TestBareFootnotetextZeroMarkHasNoNegativeCounterUpdate(t *testing.T) {
	zero, one := "0", "1"
	notes := []*paperdoc.Node{
		{ID: "n0", Type: "note", Number: &zero},
		{ID: "n1", Type: "note", Number: &one},
	}
	ctx := core.New(core.DocFacts{Nodes: map[string]*paperdoc.Node{"n0": notes[0], "n1": notes[1]}}, nil)
	ctx.NoteNumbers.Reset()
	for _, note := range notes {
		ctx.NoteNumbers.Plan(note.ID, core.PrintedMark(note))
	}
	first := Footnote(ctx, core.Env{}, notes[0])
	if strings.Contains(first, "update(-") {
		t.Errorf("footnotetext emitted a negative counter update: %s", first)
	}
	if want := `#footnote(numbering: _ => "0")[]` + `#counter(footnote).update(0)`; first != want {
		t.Errorf("footnotetext = %s, want %s", first, want)
	}
	if second := Footnote(ctx, core.Env{}, notes[1]); second != "#footnote[]" {
		t.Errorf("following footnote = %s, want #footnote[]", second)
	}
}

// A called note without text is a \footnotemark: the mark alone (papers6/1236), no entry.
func TestFootnotemarkPrintsItsMarkAlone(t *testing.T) {
	mark := "*"
	note := &paperdoc.Node{ID: "n", Type: "note", Number: &mark, HasNote: true, Callsites: []paperdoc.Callsite{{}}}
	ctx := core.New(core.DocFacts{Nodes: map[string]*paperdoc.Node{"n": note}}, nil)
	if got := Footnote(ctx, core.Env{}, note); got != `#super[\*]` {
		t.Errorf("mark = %q", got)
	}
}
