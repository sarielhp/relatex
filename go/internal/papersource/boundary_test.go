package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"

	"github.com/sarielhp/relatex/internal/glyphowner"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

func TestPageAndChapterRecordsMatchAfterDocumentRoundTrip(t *testing.T) {
	counter := "chapter"
	doc := &paperdoc.Document{
		MainBlockOrder: []string{"n1"},
		Nodes: map[string]*paperdoc.Node{
			"n1": {
				ID:         "n1",
				Type:       "heading",
				Semantics:  &paperdoc.Semantics{Counter: &counter},
				Provenance: paperdoc.Provenance{InspectionKey: "b1", SourceHint: "unavailable"},
			},
		},
	}
	docMap := doc.Map()
	tableDir, textDir := "/tmp/tables", "/tmp/text"
	src := &Source{
		streamPath:     "external/output/pass-2.jsonl",
		manifest:       map[string]string{"external/output/pass-2.jsonl": "abcd"},
		manifestBytes:  []byte(`{}`),
		selected:       SelectedPaper{ID: "p1", Draw: 1, ZipSHA256: "zip"},
		inputSHA:       "insha",
		inspectionSHA:  "inspsha",
		tablePaintDir:  &tableDir,
		textPaintDir:   &textDir,
		blockPages:     map[string]int64{"b1": 3},
		pageSets:       map[string][]int64{"b1": {3}},
		pageLabels:     map[int64]string{3: "iii"},
		pageCountProof: &PageCountProof{Pages: 4, Raw: map[string]any{"pages": int64(4)}},
		slotBlocks:     map[reading.SlotKey]string{},
	}

	cp := src.ChapterPages(doc)
	cpMap := encodeChapterPages(src.ChapterPages(paperdoc.FromMap(docMap)))
	if !canonjson.Equal(cpMap, encodeChapterPages(cp)) {
		t.Fatalf("ChapterPages mismatch: got %v", cpMap)
	}

	pl := src.PageList(doc, nil)
	plMap := encodePageList(src.PageList(paperdoc.FromMap(docMap), nil))
	if !canonjson.Equal(plMap, encodePageList(pl)) {
		t.Fatalf("PageList mismatch: got %v", plMap)
	}
	if len(pl.Pages) != 4 || pl.Pages[2].Label != "iii" || pl.Pages[3].Node != "" {
		t.Fatalf("unexpected PageList: %+v", pl)
	}

	var want *glyphowner.Owners
	if got, err := src.GlyphOwners(paperdoc.FromMap(docMap)); got != want || err != nil {
		t.Fatalf("expected nil owners without glyph map, got %+v, %v", got, err)
	}
}
