package fontmodel

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/schema"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// Page decorations name fonts (Spans) but the reading page shows none, so the browser's
// presentation spans leave them out (decision 016, amendment 2026-11-17).
func TestPresentationSpansLeaveOutPageDecorations(t *testing.T) {
	run := map[string]any{"text": "1", "style": map[string]any{"family": "lmr"}}
	document := map[string]any{"block_order": []any{}, "nodes": map[string]any{}, "note_order": []any{},
		"page_decorations": []any{map[string]any{"id": "n-1", "runs": []any{run}}}}
	if styles, err := ReadStyles(document); err != nil || len(styles) != 1 {
		t.Errorf("ReadStyles = %v, %v, want 1 style", styles, err)
	}
	if spans, err := PresentationSpans("../../..", document); err != nil || len(spans) != 0 {
		t.Errorf("PresentationSpans = %v, %v, want no spans", spans, err)
	}
}

func TestStyleWalkUsesNoteOrderAndTableCoordinates(t *testing.T) {
	document := readObject(t, `{
		"block_order":["b","a","b"],"note_order":["n1","n2"],
		"nodes":{
			"a":{"content":[{"style":{"font_name":"a"}}]},
			"b":{"content":[
				{"type":"table_grid","grid":{"schema_version":"table-2","cells":[
					{"row":1,"column":2,"content":[{"style":{"font_name":"right"}}]},
					{"row":1,"column":1,"content":[{"style":{"font_name":"left"}}]}
				]}},
				{"type":"table_grid","grid":{"rows":[[{"text":"plain"},{"runs":[{"style":{"font_name":"classic"}}]}]]}}
			]},
			"n1":{"labels":[{"block":"a","style":{"font_name":"n1"}}]},
			"n2":{"labels":[{"block":"b","style":{"font_name":"n2","family":"first"}},{"style":{"font_name":"n2","family":"second"}}]}
		},
		"page_decorations":[{"runs":[{"style":{"font_name":"old"}}]}],
		"frontmatter":{"decorations":[{"runs":[{"style":{"font_name":"decoration"}}]}]}
	}`)
	styles, err := ReadStyles(document)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"n2", "left", "right", "classic", "n1", "a", "decoration"}
	if len(styles) != len(want) {
		t.Fatalf("styles = %v, want %v", styles, want)
	}
	for i, name := range want {
		if styles[i].Name != name {
			t.Errorf("style %d = %q, want %q", i, styles[i].Name, name)
		}
	}
	if styles[0].Family != "first" || styles[1].Generic != "unknown" {
		t.Fatalf("first style or default changed: %v", styles[:2])
	}
}

func TestNoteLabelWireProjectionPreservesNullAndOwnsItsStyle(t *testing.T) {
	document := readObject(t, `{
		"note_order":["note"],"nodes":{"note":{"labels":[
			{"block":"b","style":{"font_name":"face","extra":[{"name":"first"}]},"text":null},
			{"style":{"font_name":"face"}},
			{"text":"unstyled"}
		]}}
	}`)
	labels, err := NoteLabelSpans(document, "b")
	if err != nil {
		t.Fatal(err)
	}
	const want = `[{"style":{"extra":[{"name":"first"}],"font_name":"face"},"text":null},{"style":{"font_name":"face"}}]`
	requireRecordJSON(t, []any{labels[0], labels[1]}, want)
	style := labels[0]["style"].(map[string]any)
	style["extra"].([]any)[0].(map[string]any)["name"] = "changed"
	labels, err = NoteLabelSpans(document, "b")
	if err != nil {
		t.Fatal(err)
	}
	requireRecordJSON(t, []any{labels[0], labels[1]}, want)
}

func TestPresentationSpansDeferFieldFailuresAndKeepLookupIdentity(t *testing.T) {
	document := readObject(t, `{
		"fonts":{"items":[{"font_name":1}]},
		"block_order":["a"],"nodes":{"a":{"content":[{"style":{"font_name":1.0}},{"style":null,"text":""}]}}
	}`)
	spans, err := PresentationSpans("../../..", document)
	if err != nil || len(spans) != 2 {
		t.Fatalf("presentation = %v, %#v", spans, err)
	}
	if !errors.Is(spans[0].TextError, (stagefail.Failure{Message: `key not found: "text"`, Lookup: true})) {
		t.Fatalf("missing text = %#v", spans[0].TextError)
	}
	if font, lookupErr := spans[0].LookupFont(document); lookupErr != nil || font["font_name"] != int64(1) {
		t.Fatalf("numeric font lookup = %#v, %#v", font, lookupErr)
	}
	if _, lookupErr := spans[1].LookupFont(document); !errors.Is(lookupErr, (stagefail.Failure{Message: "expected an object, got <nil>"})) {
		t.Fatalf("null style = %#v", lookupErr)
	}
}

func TestPresentationSpansReturnsTableContractError(t *testing.T) {
	root := t.TempDir()
	document := readObject(t, `{
		"block_order":["a"],"nodes":{"a":{"content":[{"type":"table_grid","grid":{}}]}}
	}`)
	spans, err := PresentationSpans(root, document)
	var contract schema.ContractError
	var pathErr *os.PathError
	wantPath := filepath.Join(root, "schemas", "table-grid.schema.json")
	if spans != nil || !errors.As(err, &contract) || !errors.Is(err, os.ErrNotExist) ||
		!errors.As(err, &pathErr) || pathErr.Path != wantPath {
		t.Fatalf("missing table contract = %#v, %v", spans, err)
	}
}
