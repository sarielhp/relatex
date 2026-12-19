package slides

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

func TestBeamerFramesDriveSectionPageAndUntitledBreaks(t *testing.T) {
	beamer := true
	entity3 := int64(1)
	doc := &paperdoc.Document{
		Root: "root",
		PageGeometry: &paperdoc.PageGeometry{
			Beamer: &beamer,
			BeamerFrames: []paperdoc.BeamerFrame{
				{Frame: 1, Page: 0, SectionPage: false},
				{Frame: 2, Page: 0, SectionPage: true},
				{Frame: 3, Page: 0, SectionPage: false, Entity: &entity3},
				{Frame: 4, Page: 0, SectionPage: false},
			},
		},
		PageNumbers: map[int64]string{1: "1", 2: "2", 3: "3", 4: "4"},
		Nodes: map[string]*paperdoc.Node{
			"root": {ID: "root", Type: "document", Children: []string{"p1", "p2a", "p2b", "h3", "p4"}},
			"p1":   slidePara("p1", "Title page", slideBodySP),
			"p2a":  slidePara("p2a", "Section 1", slideBodySP), // normalsize, still section page via BeamerFrames!
			"p2b":  slidePara("p2b", "Intro", slideBodySP),
			"h3":   {ID: "h3", Type: "heading", Semantics: &paperdoc.Semantics{Entity: &entity3}},
			"p4":   slidePara("p4", "Untitled body", slideBodySP),
		},
	}
	printed := pagesetup.NewPrintedPages(map[string][]int{
		"p1": {1}, "p2a": {2}, "p2b": {2}, "h3": {3}, "p4": {4},
	})
	page := pagesetup.PageSetup{Width: 362.83, Height: 272.13, Columns: 1, Derived: true, TextSize: 9.96, Printed: printed}
	ctx := slideTestCtx(core.DocFacts{Document: doc, Nodes: doc.Nodes}, &slideTestHost{page: page})
	ctx.Deck.SetBegun(true)

	if !SectionPagePara(ctx, doc.Nodes["p2a"]) {
		t.Fatal("expected p2a on section_page frame 2 to be recognized without size heuristic")
	}
	if SectionPagePara(ctx, doc.Nodes["p4"]) {
		t.Fatal("expected p4 on non-section_page frame 4 not to be a section page")
	}
	if got := SlideRootBlock(ctx, "p2a", "Section 1"); got != "#pagebreak()\n\n#v(1fr)\n#block(width: 100%)[#set text(size: 9.96pt); Section 1]" {
		t.Fatalf("expected p2a to open centered section page without early closing spacer, got %q", got)
	}
	if got := SlideRootBlock(ctx, "p2b", "Intro"); got != "#block(width: 100%)[#set text(size: 9.96pt); Intro]\n#v(1fr)" {
		t.Fatalf("expected p2b to close centered section page on same page, got %q", got)
	}
	if !SlideFrameBreakBefore(ctx, "p4") {
		t.Fatal("expected untitled frame p4 on page 4 after frame 3 on page 3 to break")
	}
	if got := SlideRootBlock(ctx, "p4", "Untitled body"); got != "#pagebreak()\n\nUntitled body" {
		t.Fatalf("expected untitled frame p4 to start a new page, got %q", got)
	}
}
