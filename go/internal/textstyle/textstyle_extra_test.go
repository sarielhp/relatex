package textstyle

import (
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

func styleOf(font, size int64) map[string]any {
	m := style(size)
	m["font_id"] = font
	return m
}

func typedDecl(seq, font int64) FontDecl {
	decoded, _ := stylemodel.DecodeStyle(styleOf(font, 655_360))
	return FontDecl{Seq: seq, Font: font, Style: decoded}
}

func TestBuildCatalogValidatesDeclarations(t *testing.T) {
	catalog, err := BuildCatalog([]FontDecl{typedDecl(1, 17)}, nil, nil)
	if err != nil || len(catalog) != 1 || catalog[17].FontName != "LMRoman10-Regular" {
		t.Fatalf("catalog %v err %v", catalog, err)
	}
	bad := typedDecl(1, 17)
	bad.Style.Series = "q"
	if _, err := BuildCatalog([]FontDecl{bad}, nil, nil); err == nil || err.Error() == "" {
		t.Fatalf("invalid style err %v", err)
	}
	if _, err := BuildCatalog([]FontDecl{typedDecl(1, 17), typedDecl(2, 17)}, nil, nil); err == nil {
		t.Fatal("duplicate declaration accepted")
	}
	mismatch := typedDecl(1, 18)
	mismatch.Font = 19
	if _, err := BuildCatalog([]FontDecl{mismatch}, nil, nil); err == nil {
		t.Fatal("font id mismatch accepted")
	}
}

func TestBuildCatalogExplainsOnlyValidConflicts(t *testing.T) {
	decls := []FontDecl{typedDecl(4, 17)}
	good := FontConflict{Seq: 5, Font: 17, HasFont: true, Fields: []string{"size_sp", "shape"}, HasField: true}
	if _, err := BuildCatalog(decls, []FontConflict{good}, nil); err != nil {
		t.Fatalf("explained conflict: %v", err)
	}
	bad := []FontConflict{
		{Seq: 5, Fields: []string{"size_sp"}, HasField: true},
		{Seq: 3, Font: 17, HasFont: true, Fields: []string{"size_sp"}, HasField: true},
		{Seq: 5, Font: 17, HasFont: true, Fields: nil, HasField: false},
		{Seq: 5, Font: 17, HasFont: true, Fields: []string{"bogus"}, HasField: true},
	}
	for _, conflict := range bad {
		if _, err := BuildCatalog(decls, []FontConflict{conflict}, nil); err == nil {
			t.Fatalf("conflict %+v accepted", conflict)
		}
	}
}

func TestBuildCatalogChecksStyledUses(t *testing.T) {
	decls := []FontDecl{typedDecl(3, 17)}
	styled := FlowItem{HasStyle: true, StyleID: 17}
	if _, err := BuildCatalog(decls, nil, []FlowCandidate{{Seq: 4, Items: []FlowItem{styled}}}); err != nil {
		t.Fatalf("declared use: %v", err)
	}
	if _, err := BuildCatalog(decls, nil, []FlowCandidate{{Seq: 4, Items: []FlowItem{{HasStyle: true, StyleID: 99}}}}); err == nil {
		t.Fatal("undeclared use accepted")
	}
	if _, err := BuildCatalog(decls, nil, []FlowCandidate{{Seq: 3, Items: []FlowItem{styled}}}); err == nil {
		t.Fatal("premature use accepted")
	}
}

func TestMergeTextRunsJoinsAndTrims(t *testing.T) {
	catalog := map[int64]stylemodel.Style{17: typedDecl(1, 17).Style}
	items := []FlowItem{
		{Text: "one"}, {Space: " ", Text: "two"},
		{Text: "styled", HasStyle: true, StyleID: 17},
		{Text: " other", HasStyle: true, StyleID: 17},
		{Text: "plain"},
	}
	runs, err := MergeTextRuns(items, catalog, false)
	if err != nil || len(runs) != 3 {
		t.Fatalf("runs %+v err %v", runs, err)
	}
	if runs[0].Text != "one two" || runs[0].Style != nil || runs[1].Text != "styled other" ||
		runs[1].Style == nil || runs[2].Text != "plain" || runs[2].Style != nil {
		t.Fatalf("runs %+v", runs)
	}
	runs[1].Text = "changed"
	if catalog[17].FontName == "" || runs[1].Style.FontName != "LMRoman10-Regular" {
		t.Fatal("runs share the catalog style")
	}
	if _, mergeErr := MergeTextRuns([]FlowItem{{Text: "x", HasStyle: true, StyleID: 99}}, catalog, false); mergeErr == nil {
		t.Fatal("undeclared run style accepted")
	}
	padded := []FlowItem{{Text: " \t\n"}, {Text: "\x00\f"}, {Text: "  mid "}, {Text: " \v\r"}}
	trimmed, err := MergeTextRuns(padded, nil, true)
	if err != nil || len(trimmed) != 1 || trimmed[0].Text != "mid" {
		t.Fatalf("trimmed %+v err %v", trimmed, err)
	}
	if all, _ := MergeTextRuns([]FlowItem{{Text: " "}, {Text: "\t"}}, nil, true); len(all) != 0 {
		t.Fatalf("whitespace-only runs %+v", all)
	}
}

func headerRecord(extensions ...any) map[string]any {
	if extensions == nil {
		extensions = []any{"text-style-0.1"}
	}
	return map[string]any{"protocol": "0.6", "adapter": "external", "extensions": extensions}
}

func declRecord(seq, font int64, m map[string]any) map[string]any {
	return map[string]any{"seq": seq, "kind": "font", "type": "declared", "source": "nfss-selectfont", "font": font, "style": m}
}

func expectFailure(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatalf("want failure %q", want)
		}
		if failure, ok := recovered.(stagefail.Failure); !ok || failure.Message != want {
			t.Fatalf("failure %v, want %q", recovered, want)
		}
	}()
	f()
}

func TestDecodeCatalogReadsDeclarations(t *testing.T) {
	records := []map[string]any{
		headerRecord(),
		declRecord(1, 17, styleOf(17, 655_360)),
		{"kind": "font", "type": "conflict", "seq": int64(2), "font": int64(17), "fields": map[string]any{"size_sp": 1}},
		{"kind": "flow_candidate", "seq": int64(3), "owner": "p1", "items": []any{map[string]any{"style": int64(17)}}},
	}
	if raw := NewCatalog(records); len(raw) != 1 || raw[17]["font_name"] != "LMRoman10-Regular" {
		t.Fatalf("raw catalog %v", raw)
	}
	styles, err := DecodeCatalog(records)
	if err != nil || styles[17].Series != "m" {
		t.Fatalf("typed catalog %v err %v", styles, err)
	}
	if styles, err := DecodeCatalog(nil); err != nil || len(styles) != 0 {
		t.Fatalf("empty catalog %v err %v", styles, err)
	}
	noExtension := []map[string]any{headerRecord([]any{}), declRecord(1, 17, styleOf(17, 655_360))}
	wrongSource := append([]map[string]any{headerRecord()}, declRecord(1, 17, styleOf(17, 655_360)))
	wrongSource[1]["source"] = "other"
	for _, input := range [][]map[string]any{noExtension, wrongSource} {
		if _, err := DecodeCatalog(input); err == nil {
			t.Fatal("invalid declaration accepted")
		}
	}
}

func TestDecodeCatalogRejectsBadRecords(t *testing.T) {
	base := declRecord(1, 17, styleOf(17, 655_360))
	mismatch := declRecord(1, 18, styleOf(17, 655_360))
	extra, missing := declRecord(1, 17, styleOf(17, 655_360)), declRecord(1, 17, styleOf(17, 655_360))
	extra["note"] = "x"
	delete(missing, "style")
	notInt, badSeq := declRecord(1, 17, styleOf(17, 655_360)), declRecord(1, 17, styleOf(17, 655_360))
	notInt["font"] = 17
	badSeq["seq"] = "one"
	badStyle := styleOf(17, 655_360)
	badStyle["font_id"] = "17"
	badFontID := declRecord(1, 17, badStyle)
	conflict := map[string]any{"kind": "font", "type": "conflict", "font": int64(17)}
	use := map[string]any{"kind": "flow_candidate", "seq": int64(1), "items": []any{map[string]any{"style": int64(17)}}}
	duplicate := declRecord(2, 17, styleOf(17, 786_432))
	bad := [][]map[string]any{
		{headerRecord(), mismatch}, {headerRecord(), extra}, {headerRecord(), missing},
		{headerRecord(), notInt}, {headerRecord(), badSeq}, {headerRecord(), badFontID},
		{headerRecord(), base, conflict}, {headerRecord(), base, use}, {headerRecord(), base, duplicate},
	}
	for _, input := range bad {
		if _, err := DecodeCatalog(input); err == nil {
			t.Fatalf("invalid catalog accepted: %v", input)
		}
	}
}

func TestCatalogAccessors(t *testing.T) {
	records := []map[string]any{headerRecord(), declRecord(1, 17, styleOf(17, 655_360))}
	catalog := NewCatalog(records)
	if !catalog.Has(17) || catalog.Has(18) {
		t.Fatalf("Has = %v %v", catalog.Has(17), catalog.Has(18))
	}
	if got := catalog.Style(int64(17), "no font"); got["font_name"] != "LMRoman10-Regular" {
		t.Fatalf("Style = %v", got)
	}
	expectFailure(t, "no font", func() { catalog.Style(int64(18), "no font") })
	expectFailure(t, "no font", func() { catalog.Style("17", "no font") })
	for _, item := range []map[string]any{{"style": nil}, {"style": false}, {}} {
		if got := catalog.ItemStyle(item, "no font"); got != nil {
			t.Fatalf("ItemStyle(%v) = %v", item, got)
		}
	}
	if got := catalog.ItemStyle(map[string]any{"style": int64(17)}, "no font"); got["font_name"] != "LMRoman10-Regular" {
		t.Fatalf("styled ItemStyle = %v", got)
	}
	expectFailure(t, "no font", func() { catalog.ItemStyle(map[string]any{"style": int64(18)}, "no font") })
	runs := catalog.Runs([]any{map[string]any{"space": "", "text": "a"}, map[string]any{"space": " ", "text": "b", "style": int64(17)}})
	if len(runs) != 2 || runs[0]["text"] != "a" || runs[1]["style"] == nil {
		t.Fatalf("Runs = %v", runs)
	}
}

func unobservedEvent(font int64, name string, first rune) StreamEvent {
	return StreamEvent{Kind: "font", SubType: "unobserved", Unobserved: &UnobservedFontEvent{
		Font: font, FontName: name, SizeSP: 720_896, FirstChar: int64(first),
		HasFirstChar: first != 0, HasFontSpec: true,
	}}
}

func candidateEvent(entity any, owner any, role any, texts ...string) StreamEvent {
	candidate := &FlowCandidate{Owner: owner, Role: role}
	for _, text := range texts {
		candidate.Items = append(candidate.Items, FlowItem{Text: text})
	}
	return StreamEvent{Kind: "flow_candidate", HasEntity: true, Entity: entity, Candidate: candidate}
}

func TestResolveUnobservedOwnersAssignsStyles(t *testing.T) {
	base := typedDecl(1, 21).Style
	base.Family = "abc"
	catalog := map[int64]stylemodel.Style{21: base}
	events := []StreamEvent{
		candidateEvent("e1", "p0", "body", "x"),
		unobservedEvent(18, "abcb", 'x'),
		candidateEvent("e1", "p1", "body", "xyz"),
		candidateEvent("e2", "p2", "footnote", "x"),
		unobservedEvent(19, "abcm", 'x'),
		candidateEvent("e1", "p1", "body", "x"),
	}
	resolved := ResolveUnobservedOwners(events, catalog)
	if resolved["p1"].Series != "b" {
		t.Fatalf("p1 style = %+v", resolved["p1"])
	}
	if _, seen := resolved["p2"]; seen {
		t.Fatal("an entity mismatch was assigned")
	}
	observed := styleOf(21, 786_432)
	observed["family"] = "abc"
	if got := UnobservedOwnerStyles([]map[string]any{
		{"kind": "font", "type": "unobserved", "font": int64(18), "font_name": "abcb", "size_sp": int64(720_896), "first_text": "x"},
		{"kind": "flow_candidate", "owner": "p1", "role": "body", "items": []any{map[string]any{"text": "xyz"}}},
	}, Catalog{21: observed}); got["p1"] == nil {
		t.Fatalf("UnobservedOwnerStyles = %v", got)
	}
}

func TestDecodeOwnerEventsReadsRecords(t *testing.T) {
	records := []map[string]any{
		{"kind": "font", "type": "unobserved", "font": int64(18), "font_name": "abcb", "size_sp": int64(720_896), "first_text": "x"},
		{"kind": "font", "type": "unobserved", "font": int64(19), "font_name": "abcm", "size_sp": int64(720_896), "first_text": "", "first_char": int64('y')},
		{"kind": "font", "type": "unobserved"},
		{"kind": "flow_candidate", "owner": "p1", "role": "body", "items": []any{map[string]any{"text": "x"}, map[string]any{"style": int64(17), "text": "y"}}},
		{"kind": "page"},
	}
	events, err := DecodeOwnerEvents(records)
	if err != nil || len(events) != 5 {
		t.Fatalf("events %v err %v", events, err)
	}
	if !events[0].Unobserved.HasFirstChar || events[0].Unobserved.FirstChar != 'x' ||
		events[1].Unobserved.FirstChar != 'y' || events[2].Unobserved.HasFontSpec {
		t.Fatalf("font events %+v", events[:3])
	}
	if events[3].Candidate.Owner != "p1" || !events[3].Candidate.Items[1].HasStyle {
		t.Fatalf("candidate %+v", events[3].Candidate)
	}
	if _, err := DecodeOwnerEvents([]map[string]any{{"kind": "flow_candidate"}}); err == nil {
		t.Fatal("flow candidate without items accepted")
	}
	if _, err := DecodeOwnerEvents([]map[string]any{{"kind": "flow_candidate", "items": "x"}}); err == nil {
		t.Fatal("non-array items accepted")
	}
}
