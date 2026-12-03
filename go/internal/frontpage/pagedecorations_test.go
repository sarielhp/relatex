package frontpage

import (
	"errors"
	"testing"
)

func noticeRecords() []map[string]any {
	return []map[string]any{
		{"kind": "candidate", "candidate": int64(1), "text": "ab", "glyphs": int64(2)},
		{"code": "excluded_page_decoration", "char": "a", "text": "a", "candidate": int64(1), "position": int64(1),
			"page": int64(1), "source": "acmart-copyright"},
		{"code": "excluded_page_decoration", "char": "b", "text": "b", "candidate": int64(1), "position": int64(2),
			"page": int64(1), "source": "acmart-copyright"},
	}
}

func noticeDocument() map[string]any {
	return map[string]any{"identity": map[string]any{"input_sha256": "abc"}, "nodes": map[string]any{}}
}

func checkedDecorations(t *testing.T, records []map[string]any, document map[string]any) ([]Decoration, error) {
	t.Helper()
	evidence, err := DecodeDecorationEvidence(records)
	if err != nil {
		return nil, err
	}
	view := abstractView(t, document)
	rows, _, err := ReadDecorations(evidence, view.InputSHA256, nil)
	if err != nil {
		return nil, err
	}
	return rows, CheckDecorations(rows, view)
}

func TestPageDecorationsStandOnTheirOwn(t *testing.T) {
	document := noticeDocument()
	rows, err := checkedDecorations(t, noticeRecords(), document)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Text != "ab" {
		t.Fatalf("rows %v", rows)
	}
	document["page_decorations"] = EncodeDecorations(rows)
	if err := CheckStored(document); err != nil {
		t.Fatal(err)
	}
	if got := DecorationRecords(document); len(got) != 1 {
		t.Errorf("Decorations without front matter: %v", got)
	}
}

func TestStandaloneDecorationRefusalKeepsItsErrorType(t *testing.T) {
	rows := []Decoration{{}}
	want := failError("Invalid retained page decoration")
	if err := CheckDecorations(rows, DocumentView{}); !errors.Is(err, want) {
		t.Errorf("standalone check returned %#v, want %#v", err, want)
	}
	if err := CheckDecorationRecords(noticeDocument(), rows); !errors.Is(err, want) {
		t.Errorf("standalone check with document records returned %#v, want %#v", err, want)
	}
}

func TestDecorationsPreferTheFrontMatter(t *testing.T) {
	document := map[string]any{"frontmatter": map[string]any{"decorations": []any{map[string]any{"id": "front"}}},
		"page_decorations": []any{map[string]any{"id": "own"}}}
	got := DecorationRecords(document)
	if len(got) != 1 || got[0].(map[string]any)["id"] != "front" {
		t.Errorf("got %v", got)
	}
	if got := DecorationRecords(map[string]any{}); len(got) != 0 {
		t.Errorf("empty document: %v", got)
	}
}

func TestPageDecorationsFailOnAnUnboundRow(t *testing.T) {
	document := noticeDocument()
	records := noticeRecords()[:2]
	_, err := checkedDecorations(t, records, document)
	if err == nil || err.Error() != "Incomplete page decoration glyph coverage" {
		t.Fatalf("unexpected refusal: %v", err)
	}
}

// acmart's copyright block runs over a page break (papers5/1224: 487 glyphs, 305 on page 1 and 182 on page 2): each page's
// row holds its own run of the candidate's text, and a page whose run leaves a hole still fails.
func TestPageDecorationSpanningPagesTypesEachPageOnItsOwn(t *testing.T) {
	glyph := func(char string, position, page int64) map[string]any {
		return map[string]any{"code": "excluded_page_decoration", "char": char, "text": char, "candidate": int64(1), "position": position,
			"page": page, "source": "acmart-copyright"}
	}
	records := []map[string]any{{"kind": "candidate", "candidate": int64(1), "text": "ab cd", "glyphs": int64(4)},
		glyph("a", 1, 1), glyph("b", 2, 1), glyph("c", 3, 2), glyph("d", 4, 2)}
	document := noticeDocument()
	rows, err := checkedDecorations(t, records, document)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Text != "ab" || rows[1].Text != "cd" {
		t.Fatalf("rows %v", rows)
	}
	if rows[0].Glyphs != int64(2) || rows[1].Page != int64(2) {
		t.Fatalf("rows %v", rows)
	}
	document["page_decorations"] = EncodeDecorations(rows)
	if checkErr := CheckStored(document); checkErr != nil {
		t.Fatal(checkErr)
	}
	hole := []map[string]any{records[0], glyph("a", 1, 1), glyph("b", 2, 1), glyph("d", 4, 2)}
	_, err = checkedDecorations(t, hole, document)
	if err == nil || err.Error() != "Incomplete page decoration glyph coverage" {
		t.Fatalf("unexpected refusal: %v", err)
	}
}

func TestBackgroundDecorationsAreAccepted(t *testing.T) {
	records := []map[string]any{
		{"kind": "candidate", "candidate": int64(3), "text": "Notice", "glyphs": int64(6)},
	}
	for index, ch := range []string{"N", "o", "t", "i", "c", "e"} {
		records = append(records, map[string]any{
			"code": "excluded_page_decoration", "char": int64(ch[0]), "text": ch,
			"candidate": int64(3), "position": int64(index + 1), "page": int64(1), "source": "background",
		})
	}
	document := noticeDocument()
	rows, err := checkedDecorations(t, records, document)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Source != "background" || rows[0].Text != "Notice" {
		t.Fatalf("rows %v", rows)
	}
	document["page_decorations"] = EncodeDecorations(rows)
	if err := CheckStored(document); err != nil {
		t.Fatal(err)
	}
}
