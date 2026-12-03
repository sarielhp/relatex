package pdfpaint

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/sarielhp/relatex/internal/schema"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

func classicInput(grid map[string]any) (reading, document, source map[string]any) {
	source = map[string]any{"id": int64(4), "pages": []any{int64(5)}}
	reading = map[string]any{"blocks": []any{map[string]any{"id": int64(4)}}, "notes": map[string]any{"notes": []any{map[string]any{"blocks": []any{source}}}}}
	span := map[string]any{"type": "table_grid", "id": "t", "grid": grid}
	node := map[string]any{"provenance": map[string]any{"inspection_key": int64(4)}, "content": []any{span}}
	document = map[string]any{"nodes": map[string]any{"n": node}, "block_order": []any{"n"}}
	return reading, document, source
}

func TestClassicEntryUsesSnapshotAfterSchemaRestored(t *testing.T) {
	root := t.TempDir()
	const unit int64 = 65782 // 1 bp rounded to scaled points.
	left := map[string]any{"x": int64(0), "width": 2 * unit, "height": 5 * unit, "depth": unit}
	right := map[string]any{"x": 8 * unit, "width": 2 * unit, "height": 5 * unit, "depth": unit}
	cell := map[string]any{"text": "x", "width_sp": 10 * unit, "height_sp": 5 * unit, "depth_sp": unit, "borders": []any{left, right}, "font_size_sp": 12 * unit}
	border := map[string]any{"after_row": int64(1), "width": 10 * unit, "height": 2 * unit, "depth": int64(0)}
	grid := map[string]any{"preamble": "|c|", "width_sp": 10 * unit, "rows": []any{[]any{cell}}, "horizontal_borders": []any{border}}
	reading, doc, source := classicInput(grid)
	entries, err := ReadTables(root, reading, doc)
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries: %#v, %v", entries, err)
	}
	entry := entries[0]
	if _, verifyErr := entry.verifyClassic(nil); !errors.Is(verifyErr, os.ErrNotExist) {
		t.Fatalf("missing schema: %v", verifyErr)
	}
	cell["text"], right["width"], border["after_row"], source["pages"] = "changed", nil, nil, nil
	contract := filepath.Join("schemas", "table-grid.schema.json")
	data, err := os.ReadFile(filepath.Join("../../..", contract))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Join(root, "schemas"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, contract), data, 0o600); err != nil {
		t.Fatal(err)
	}
	stroke := func(x1, y1, x2, y2 int) string {
		return fmt.Sprintf(`<stroke_path linewidth="2" linecap="0,0,0" colorspace="DeviceGray" color="0" transform="1 0 0 -1 0 0"><moveto x="%d" y="%d"/><lineto x="%d" y="%d"/></stroke_path>`, x1, y1, x2, y2)
	}
	trace := `<document><page number="5">` + stroke(1, 0, 1, -6) + stroke(9, 0, 9, -6) + stroke(0, -7, 10, -7) +
		`<fill_text colorspace="DeviceGray" color="0" transform="1 0 0 -1 0 0"><span><g unicode="x" x="5" y="-3"/></span></fill_text></page></document>`
	match, err := entry.verifyClassic([]byte(trace))
	if err != nil || match == nil || match.Glyphs != 1 || match.Rules != 3 {
		t.Fatalf("geometry after schema restoration: %#v, %v", match, err)
	}
}

func TestReadTablesFirstRefusal(t *testing.T) {
	reading, doc, source := classicInput(nil)
	node := doc["nodes"].(map[string]any)["n"].(map[string]any)
	span := node["content"].([]any)[0].(map[string]any)
	for _, step := range []struct {
		change  func()
		message string
		lookup  bool
	}{
		{func() { delete(source, "pages"); delete(span, "id"); delete(span, "grid") }, `key not found: "grid"`, true},
		{func() { span["grid"] = false }, `key not found: "id"`, true},
		{func() { span["id"] = "t" }, `key not found: "pages"`, true},
		{func() { source["pages"] = "5" }, "expected an array, got string", false},
		{func() { source["pages"] = []any{int64(5), int64(6)} }, "PDF paint requires a table on one page", false},
		{func() { source["pages"] = []any{"5"} }, "expected an integer, got string", false},
		{func() { source["pages"] = []any{int64(5)} }, "expected an object, got bool", false},
		{func() { node["provenance"] = map[string]any{"inspection_key": "missing"} }, `key not found: "missing"`, true},
		{func() { reading["blocks"] = []any{nil}; reading["notes"] = nil }, "expected an object, got <nil>", false},
	} {
		step.change()
		want := stagefail.Failure{Message: step.message, Lookup: step.lookup}
		if got, err := ReadTables("../../..", reading, doc); got != nil || !errors.Is(err, want) {
			t.Fatalf("got %#v, %#v; want %#v", got, err, want)
		}
	}
}

func TestReadTablesMalformedSourceKeyReturnsError(t *testing.T) {
	reading, doc, source := classicInput(nil)
	source["id"] = []any{"not scalar"}
	got, err := ReadTables("../../..", reading, doc)
	if _, ok := errors.AsType[runtime.Error](err); got != nil || !ok {
		t.Fatalf("unhashable key: %#v, %T %v", got, err, err)
	}
}

func TestClassicSchemaRefusalWaitsForGeometry(t *testing.T) {
	reading, doc, _ := classicInput(map[string]any{})
	t.Setenv("RELATEX_MUTOOL", filepath.Join(t.TempDir(), "missing"))
	entries, err := ReadTables("../../..", reading, doc)
	if err != nil || len(entries) != 1 {
		t.Fatalf("grid refused before capture: %v", err)
	}
	for _, test := range []struct {
		list []TableEntry
		want string
	}{
		{entries, "PDF paint helper unavailable"},
		{[]TableEntry{entries[0], entries[0]}, "Ambiguous PDF ownership: multiple tables on one page"},
	} {
		got, captureErr := CaptureTableEntries("", test.list)
		if got != (TableCapture{}) || !errors.Is(captureErr, (stagefail.Failure{Message: test.want})) {
			t.Fatalf("capture: %#v, %#v", got, captureErr)
		}
	}
	want := stagefail.Failure{Message: "Schema missing field at $: preamble, width_sp, rows, horizontal_borders"}
	if _, gridErr := entries[0].verifyClassic(nil); !errors.Is(gridErr, want) {
		t.Fatalf("grid refusal: %#v", gridErr)
	}

	entries, err = ReadTables(t.TempDir(), reading, doc)
	if err != nil || len(entries) != 1 {
		t.Fatalf("contract error before capture: %v", err)
	}
	_, err = entries[0].verifyClassic(nil)
	var contractError schema.ContractError
	if !errors.As(err, &contractError) || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing contract: %T %v", err, err)
	}
}

func TestReadTextPaintReturnsTraceArgumentError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test helper uses a POSIX shell")
	}
	dir := t.TempDir()
	t.Setenv("RELATEX_RUNS_DIR", dir)
	tool := filepath.Join(dir, "mutool")
	script := `#!/bin/sh
if [ "$1" = "-v" ]; then echo "mutool version 1.28.1"; exit 0; fi
while [ "$#" -gt 1 ]; do
  if [ "$1" = "-o" ]; then
    echo '<document><page number="bad" mediabox="0 0 10 10"/></document>' > "$2"
    exit $?
  fi
  shift
done
exit 1
`
	if err := os.WriteFile(tool, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RELATEX_MUTOOL", tool)
	pdf := filepath.Join(dir, "paper.pdf")
	if err := os.WriteFile(pdf, []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}
	proof, directory, err := ReadTextPaint(pdf, false)
	if !errors.Is(err, (stagefail.ReturnedArgumentError{ArgumentError: stagefail.ArgumentError{Message: `invalid value for Float(): "bad"`}})) || directory != "" || proof.Status != "" {
		t.Fatalf("text capture: %#v, %q, %#v", proof, directory, err)
	}
}

func TestReadRichFragmentCoordinateAndLookupOrder(t *testing.T) {
	glyph := map[string]any{"text": "g", "font": "F", "baseline_sp": []any{}}
	f := map[string]any{"page": int64(1), "glyphs": []any{glyph}}
	reading, doc, _ := classicInput(map[string]any{"schema_version": tablemodel.Version, "native_fragments": []any{f}})
	for _, step := range []struct {
		change  func()
		message string
		lookup  bool
	}{
		{func() {}, "Invalid geometry vector", false},
		{func() { glyph["baseline_sp"] = []any{int64(2), int64(3)} }, `key not found: "width_sp"`, true},
		{func() { glyph["width_sp"] = "bad" }, "expected a number, got string", false},
		{func() { glyph["width_sp"] = int64(7) }, `key not found: "size_sp"`, true},
		{func() { glyph["size_sp"] = int64(9) }, `key not found: "rules"`, true},
		{func() { f["rules"] = []any{} }, `key not found: "rows"`, true},
	} {
		step.change()
		if got, err := ReadTables("../../..", reading, doc); got != nil || !errors.Is(err, (stagefail.Failure{Message: step.message, Lookup: step.lookup})) {
			t.Fatalf("fragment: %#v, %#v", got, err)
		}
	}
	f["rows"] = []any{}
	tables, err := ReadTables("../../..", reading, doc)
	if err != nil || len(tables) != 1 {
		t.Fatalf("read: %#v, %v", tables, err)
	}
	glyph["baseline_sp"].([]any)[0] = nil
	glyph["text"] = "changed"
	got := tables[0].Fragments[0].Glyphs[0]
	if got.Text != "g" || got.BaselineSP != [2]float64{2, 3} {
		t.Fatalf("glyph aliases record: %#v", got)
	}
}
