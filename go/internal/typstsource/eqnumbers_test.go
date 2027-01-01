package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

var eqSetupOneColumn = pagesetup.PageSetup{Width: 595.28, Height: 841.89, Left: 85, Right: 85, Columns: 1}

func TestTagsLeftSettings(t *testing.T) {
	left := hosted(core.DocFacts{}, &testWriter{})
	left.ctx.Page = pagesetup.PageSetup{Width: 595.28, Height: 841.89, Left: 85, Right: 85, Columns: 1, TagsLeft: true}
	if got := tagClearanceRules(left.ctx); !strings.Contains(got, "#align(left)[#tag]") {
		t.Errorf("leqno tagClearance does not align the dropped tag left:\n%s", got)
	}
	if got := documentSettings(left.ctx); !strings.Contains(got, "#set math.equation(number-align: start)") {
		t.Errorf("leqno settings lack number-align: start:\n%s", got)
	}
	right := hosted(core.DocFacts{}, &testWriter{})
	right.ctx.Page = eqSetupOneColumn
	if got := tagClearanceRules(right.ctx); !strings.Contains(got, "#align(right)[#tag]") {
		t.Errorf("reqno tagClearance changed:\n%s", got)
	}
	if got := documentSettings(right.ctx); strings.Contains(got, "number-align") {
		t.Errorf("reqno settings gained a number-align:\n%s", got)
	}
}

// A document with notes has the rule that lets a paragraph whose note is on another page break anywhere.
func TestNotedParagraphsMayBreakToTheirNotes(t *testing.T) {
	e := headTestExporter(map[string]*paperdoc.Node{"root": {ID: "root", Type: "document", Children: []string{}}})
	e.ctx.Doc.Document.NoteOrder = nil
	if got := documentSettings(e.ctx); strings.Contains(got, "ltd-noted") {
		t.Errorf("settings without notes = %q", got)
	}
	e.ctx.Doc.Document.NoteOrder = []string{"n"}
	if got := documentSettings(e.ctx); strings.Count(got, notedParagraphs) != 1 {
		t.Errorf("settings with a note = %q", got)
	}
}
