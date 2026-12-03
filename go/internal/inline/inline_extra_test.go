package inline

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/tablemodel"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

var testSchemaRoot = filepath.Join("..", "..", "..")

func gridSpan(rows [][]tablefixture.Cell) map[string]any {
	return tablefixture.Span("t1", tablefixture.Grid(rows, nil))
}

func texts(spans []map[string]any) []string {
	result := []string{}
	for _, span := range spans {
		if text, ok := span["text"].(string); ok {
			result = append(result, text)
		}
	}
	return result
}

func TestFlatAndCellsExpandGrids(t *testing.T) {
	grid := gridSpan([][]tablefixture.Cell{{{Text: "a"}, {Text: "b"}}, {{Text: "c"}, {Text: "d"}}})
	content := []any{map[string]any{"type": "text", "text": "before"}, grid}
	if got := texts(Flat(testSchemaRoot, content, false)); len(got) != 5 || got[0] != "before" || got[4] != "d" {
		t.Errorf("flat order %v", got)
	}
	cells := Cells(testSchemaRoot, grid, false)
	if len(cells) != 4 {
		t.Fatalf("cells %d", len(cells))
	}
	if content, ok := cells[2]["content"].([]any); !ok || len(content) != 1 || asObj(content[0])["text"] != "c" {
		t.Errorf("third cell %v", cells[2])
	}
	if got := Cells(testSchemaRoot, grid, true); len(got) != 4 {
		t.Errorf("presentation cells %d", len(got))
	}
}

func TestFlatShownMarksRepeatedRows(t *testing.T) {
	grid := gridSpan([][]tablefixture.Cell{{{Text: "a"}}, {{Text: "b"}}})
	inner := asObj(grid["grid"])
	first := asObj(inner["native_fragments"].([]any)[0])["rows"].([]any)[0]
	inner["native_fragments"] = append(inner["native_fragments"].([]any),
		map[string]any{"page": int64(2), "rows": []any{first}})
	shown := FlatShown(testSchemaRoot, []any{grid})
	if len(shown) != 3 || shown[0].Repeat || shown[1].Repeat || !shown[2].Repeat {
		t.Fatalf("shown %#v", shown)
	}
	if shown[2].Span["text"] != "a" {
		t.Errorf("repeat span %v", shown[2].Span)
	}
}

func TestOfTypeDescendsNestedGrids(t *testing.T) {
	nested := map[string]any{"type": "table_grid", "grid": map[string]any{"cells": []any{
		map[string]any{"content": []any{map[string]any{"type": "text", "text": "x"}}},
	}}}
	content := []any{
		map[string]any{"type": "text", "text": "a"},
		map[string]any{"type": "math"},
		map[string]any{"type": "table_grid", "grid": map[string]any{"cells": []any{
			map[string]any{"content": []any{map[string]any{"type": "math"}, nested}},
			map[string]any{"content": []any{map[string]any{"type": "text", "text": "b"}}},
		}}},
	}
	if got := OfType(content, "math"); len(got) != 2 {
		t.Errorf("math spans %d", len(got))
	}
	if got := texts(OfType(content, "text")); len(got) != 3 || got[0] != "a" || got[1] != "x" || got[2] != "b" {
		t.Errorf("text spans %v", got)
	}
	if got := OfType(content, "symbol"); len(got) != 0 {
		t.Errorf("symbol spans %d", len(got))
	}
}

func TestContentsAndFetchHelpers(t *testing.T) {
	spans := []map[string]any{{"type": "text"}, {"type": "math"}}
	if got := Contents(spans); len(got) != 2 || asObj(got[1])["type"] != "math" {
		t.Errorf("contents %v", got)
	}
	if got := fetchArray(map[string]any{"k": []any{1, 2}}, "k"); len(got) != 2 {
		t.Errorf("array %v", got)
	}
	if got := fetchIntVal(map[string]any{"k": int64(7)}, "k"); got != 7 {
		t.Errorf("int %v", got)
	}
}

func TestMalformedRecordsAreRefused(t *testing.T) {
	refused := func(run func(), want string) {
		t.Helper()
		defer func() {
			t.Helper()
			if got := fmt.Sprint(recover()); !strings.Contains(got, want) {
				t.Errorf("panic %q, want %q", got, want)
			}
		}()
		run()
	}
	refused(func() { asObj("x") }, "expected an object")
	refused(func() { fetchField(map[string]any{}, "gone") }, `key not found: "gone"`)
	refused(func() { fetchArray(map[string]any{"k": 1}, "k") }, "expected an array")
	refused(func() { fetchIntVal(map[string]any{"k": "s"}, "k") }, "expected an integer")
}

func TestDeepRefusesAndRowCopiesOutOfRange(t *testing.T) {
	defer func() {
		t.Helper()
		if got := fmt.Sprint(recover()); !strings.Contains(got, "outside of array bounds") {
			t.Errorf("panic %q", got)
		}
	}()
	grid := map[string]any{"native_fragments": []any{map[string]any{"rows": []any{map[string]any{"row": int64(5)}}}}}
	displayRowCopies(grid, [][]*tablemodel.Cell{{}})
}

func TestDeepPanicsOnMalformedContent(t *testing.T) {
	defer func() {
		t.Helper()
		if got := fmt.Sprint(recover()); !strings.Contains(got, "expected an object") {
			t.Errorf("panic %q", got)
		}
	}()
	Deep([]any{"x"})
}

func TestWalkDeepVisitsSymbolImageAndRefusesBadCells(t *testing.T) {
	seen := []string{}
	visit := func(span map[string]any) { seen = append(seen, span["type"].(string)) }
	symbol := map[string]any{"type": "symbol", "image": map[string]any{"type": "image"}}
	if err := WalkDeep([]any{symbol}, visit); err != nil || len(seen) != 2 || seen[1] != "image" {
		t.Fatalf("symbol walk %v %v", seen, err)
	}
	grid := map[string]any{"type": "table_grid", "grid": map[string]any{"schema_version": tablemodel.Version}}
	if err := WalkDeep([]any{grid}, visit); err == nil || !strings.Contains(err.Error(), "cells") {
		t.Errorf("missing cells %v", err)
	}
	grid["grid"] = map[string]any{"schema_version": tablemodel.Version, "cells": "no"}
	if err := WalkDeep([]any{grid}, visit); err == nil {
		t.Error("non-array cells accepted")
	}
	grid["grid"] = map[string]any{"schema_version": tablemodel.Version, "cells": []any{7}}
	if err := WalkDeep([]any{grid}, visit); err == nil {
		t.Error("non-object cell accepted")
	}
}
