package paperdoc

import (
	"reflect"
	"testing"
)

func TestNoteKindValidationAndFallback(t *testing.T) {
	for _, kind := range []NoteKind{NoteKindFootnote, NoteKindEndnote, NoteKindMarginpar, NoteKindTitleNote, NoteKindBibnote} {
		if !kind.Valid() {
			t.Errorf("expected %q to be valid", kind)
		}
	}
	if NoteKind("unknown").Valid() {
		t.Error("expected unknown note kind to be invalid")
	}

	if got := InferNoteKind("marginpar", false); got != NoteKindMarginpar {
		t.Errorf("InferNoteKind(marginpar) = %q", got)
	}
	if got := InferNoteKind("1", true); got != NoteKindTitleNote {
		t.Errorf("InferNoteKind(title) = %q", got)
	}
	if got := InferNoteKind("2", false); got != NoteKindFootnote {
		t.Errorf("InferNoteKind(footnote) = %q", got)
	}

	// Typed NoteKind wins over Number.
	typed := &Node{Type: "note", Number: new("1"), Semantics: &Semantics{Kind: new("note"), NoteKind: NoteKindMarginpar}}
	if !typed.IsMarginpar() {
		t.Error("expected typed marginpar note to match IsMarginpar")
	}
	// Legacy document.json fallback when semantics.note_kind is absent.
	legacy := &Node{Type: "note", Number: new("marginpar")}
	if !legacy.IsMarginpar() {
		t.Error("expected legacy marginpar sentinel to match IsMarginpar")
	}
	footnote := &Node{Type: "note", Number: new("3")}
	if footnote.IsMarginpar() || footnote.ResolvedNoteKind() != NoteKindFootnote {
		t.Errorf("unexpected footnote kind %q", footnote.ResolvedNoteKind())
	}
}

func TestParseHeadingParts(t *testing.T) {
	cases := []struct {
		name    string
		text    string
		levels  int
		printed *string
		want    HeadingParts
	}{
		{
			name: "numbered section",
			text: "2.1 Results",
			want: HeadingParts{Number: "2.1", Title: "Results"},
		},
		{
			name: "appendix section",
			text: "Appendix A. Proofs",
			want: HeadingParts{Prefix: "Appendix ", Number: "A", Separator: ".", Title: "Proofs"},
		},
		{
			name:    "observed unnumbered with leading digit",
			text:    "3D Models",
			printed: new(""),
			want:    HeadingParts{Title: "3D Models"},
		},
		{
			name:    "observed printed glued number",
			text:    "2.1.Results",
			printed: new("2.1"),
			want:    HeadingParts{Number: "2.1", Separator: ".", Title: "Results"},
		},
		{
			name:    "observed letter number without separator",
			text:    "A Survey",
			printed: new("A"),
			want:    HeadingParts{Number: "A", Title: "Survey"},
		},
		{
			name:    "a word in capitals that the number's letter opens (books/0014)",
			text:    "APPENDIX A Symbolic notation",
			printed: new("A"),
			want:    HeadingParts{Number: "A", Title: "APPENDIX A Symbolic notation"},
		},
		{
			name: "a title in capitals",
			text: "ACKNOWLEDGMENTS",
			want: HeadingParts{Title: "ACKNOWLEDGMENTS"},
		},
		{
			name:    "a number set against its title",
			text:    "AProofs",
			printed: new("A"),
			want:    HeadingParts{Number: "A", Title: "Proofs"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ParseHeadingParts(tc.text, tc.levels, tc.printed); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestParseCaptionPartsAndHeadText(t *testing.T) {
	got := ParseCaptionParts("Figure 1: Overview of results.", "Figure 1", '\uE000', 0)
	want := &CaptionParts{Head: "Figure 1", Separator: ":", Body: "Overview of results."}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("printed caption parts = %+v, want %+v", got, want)
	}

	derived := ParseCaptionParts("Table 2. Summary values", "", '\uE000', 0)
	wantDerived := &CaptionParts{Head: "Table 2", Separator: ".", Body: "Summary values"}
	if !reflect.DeepEqual(derived, wantDerived) {
		t.Errorf("derived caption parts = %+v, want %+v", derived, wantDerived)
	}

	node := &Node{
		Type: "float_caption",
		Semantics: &Semantics{
			Kind:         new("caption"),
			PrintedHead:  new("Figure 1"),
			CaptionParts: &CaptionParts{Head: "Fig. 1", Separator: ":", Body: "Body"},
		},
	}
	if head, ok := CaptionHeadText(node); !ok || head != "Fig. 1" {
		t.Errorf("CaptionHeadText typed = (%q, %v)", head, ok)
	}
	legacy := &Node{Type: "float_caption", Semantics: &Semantics{Kind: new("caption"), PrintedHead: new("Table 3")}}
	if head, ok := CaptionHeadText(legacy); !ok || head != "Table 3" {
		t.Errorf("CaptionHeadText legacy = (%q, %v)", head, ok)
	}
}

func TestSemanticsUnifiedFieldsRoundTripAndClone(t *testing.T) {
	orig := &Semantics{
		Kind:         new("heading"),
		NoteKind:     NoteKindEndnote,
		HeadingParts: &HeadingParts{Prefix: "Appendix ", Number: "A", Separator: ".", Title: "Proofs"},
		CaptionParts: &CaptionParts{Head: "Figure 1", Separator: ":", Body: "Overview"},
	}
	raw := orig.Map()
	decoded := SemanticsFromMap(raw)
	if decoded.NoteKind != orig.NoteKind {
		t.Errorf("NoteKind = %q, want %q", decoded.NoteKind, orig.NoteKind)
	}
	if !reflect.DeepEqual(decoded.HeadingParts, orig.HeadingParts) {
		t.Errorf("HeadingParts = %+v, want %+v", decoded.HeadingParts, orig.HeadingParts)
	}
	if !reflect.DeepEqual(decoded.CaptionParts, orig.CaptionParts) {
		t.Errorf("CaptionParts = %+v, want %+v", decoded.CaptionParts, orig.CaptionParts)
	}
	cloned := orig.clone()
	cloned.HeadingParts.Title = "Changed"
	cloned.CaptionParts.Body = "Changed"
	if orig.HeadingParts.Title != "Proofs" || orig.CaptionParts.Body != "Overview" {
		t.Error("clone mutated original parts")
	}

	// Empty NoteKind and nil parts are omitted on serialization.
	empty := (&Semantics{Kind: new("heading")}).Map()
	for _, key := range []string{"note_kind", "heading_parts", "caption_parts"} {
		if _, present := empty[key]; present {
			t.Errorf("expected %q to be omitted when empty", key)
		}
	}
}

func TestApplySemanticsPartsPreservesUntypedHeadings(t *testing.T) {
	doc := &Document{
		Nodes: map[string]*Node{
			"untyped": {ID: "untyped", Type: "heading", Content: []*Span{{Type: "text", Text: new("1 Intro")}}},
			"typed": {
				ID:        "typed",
				Type:      "heading",
				Content:   []*Span{{Type: "text", Text: new("Appendix B. Proofs")}},
				Semantics: &Semantics{Kind: new("heading"), PrintedNumber: new("B")},
			},
			"cap": {
				ID:        "cap",
				Type:      "float_caption",
				Children:  []string{"cp"},
				Semantics: &Semantics{Kind: new("caption"), PrintedHead: new("Figure 2")},
			},
			"cp": {
				ID:      "cp",
				Type:    "paragraph",
				Content: []*Span{{Type: "text", Text: new("Figure 2: A plot.")}},
			},
		},
	}
	applySemanticsParts(doc)
	if doc.Nodes["untyped"].Semantics != nil {
		t.Error("applySemanticsParts must not invent Semantics on untyped headings")
	}
	wantH := &HeadingParts{Prefix: "Appendix ", Number: "B", Separator: ".", Title: "Proofs"}
	if !reflect.DeepEqual(doc.Nodes["typed"].Semantics.HeadingParts, wantH) {
		t.Errorf("typed HeadingParts = %+v, want %+v", doc.Nodes["typed"].Semantics.HeadingParts, wantH)
	}
	wantC := &CaptionParts{Head: "Figure 2", Separator: ":", Body: "A plot."}
	if !reflect.DeepEqual(doc.Nodes["cap"].Semantics.CaptionParts, wantC) {
		t.Errorf("caption CaptionParts = %+v, want %+v", doc.Nodes["cap"].Semantics.CaptionParts, wantC)
	}
}

func TestTitleNoteIDs(t *testing.T) {
	raw := []any{
		map[string]any{"code": "footnote_title_note", "note": int64(7)},
		map[string]any{"code": "footnote_body_without_call", "note": int64(9)},
	}
	ids := titleNoteIDs(raw)
	if !ids[7] || ids[9] {
		t.Errorf("titleNoteIDs = %v, want {7:true}", ids)
	}
}
