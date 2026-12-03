package stream

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
)

func TestStaleCollectorVersionRefused(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join("..", "..", "..")
	stage := map[string]any{"exit": int64(0), "timeout": false}
	write := func(name, collector string) string {
		path := filepath.Join(dir, name)
		lines := []string{
			`{"seq":1,"kind":"header","protocol":"0.6","collector":"` + collector + `","attempt":"unit","pass":1,"input":"abc","engine":"test","adapter":"external"}`,
			`{"seq":2,"kind":"end","pages":1,"records":2}`,
		}
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}

	if _, err := Load(write("stale.jsonl", "0.6.2"), root, stage); err == nil || !strings.Contains(err.Error(), "Stale collector stream") {
		t.Fatalf("expected stale collector refusal, got %v", err)
	}
	if _, err := Load(write("fresh.jsonl", "0.6.3"), root, stage); err != nil {
		t.Fatalf("expected 0.6.3 stream to pass, got %v", err)
	}
}

func TestTableAdaptersGateTypedTableRecords(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join("..", "..", "..")
	stage := map[string]any{"exit": int64(0), "timeout": false}
	write := func(name string, extensions string, records ...string) string {
		path := filepath.Join(dir, name)
		header := `{"seq":1,"kind":"header","protocol":"0.6","collector":"0.6.3","attempt":"unit","pass":1,"input":"abc","engine":"test","adapter":"external","extensions":` + extensions + `}`
		lines := append([]string{header}, records...)
		lines = append(lines, fmt.Sprintf(`{"seq":%d,"kind":"end","pages":1,"records":%d}`, len(lines)+1, len(lines)+1))
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	classic := `{"seq":2,"kind":"table","type":"presence","source":"native-classic-alignment","page":1,"table":1,"glyphs":1,"rules":0}`
	rich := `{"seq":3,"kind":"rich_table","type":"presence","source":"native-array-cells","table":1,"page":1,"counts":{"glyphs":1,"rules":0,"row_glyphs":1,"row_rules":0}}`

	if _, err := Load(write("no-t01.jsonl", `[]`, classic), root, stage); err == nil || !strings.Contains(err.Error(), "Table evidence without declared extension") {
		t.Fatalf("expected tables-0.1 refusal, got %v", err)
	}
	if _, err := Load(write("t01.jsonl", `["tables-0.1"]`, classic), root, stage); err != nil {
		t.Fatalf("expected tables-0.1 to pass, got %v", err)
	}
	if _, err := Load(write("no-t02.jsonl", `["tables-0.1"]`, classic, rich), root, stage); err == nil || !strings.Contains(err.Error(), "Rich table evidence without declared extension") {
		t.Fatalf("expected tables-0.2 refusal, got %v", err)
	}
	if _, err := Load(write("t02.jsonl", `["tables-0.1","tables-0.2"]`, classic, rich), root, stage); err != nil {
		t.Fatalf("expected tables-0.2 to pass, got %v", err)
	}
}

func TestDeclaredExtensions(t *testing.T) {
	const notes = "notes-0.1"
	for _, tc := range []struct {
		name, protocol, adapter string
		declared                any
		valid, notesEnabled     bool
	}{
		{"empty", "0.1", "", []any{}, true, false},
		{"null", "0.6", "external", nil, false, false},
		{"non-string", "0.6", "external", []any{notes, map[string]any{}}, false, false},
		{"unknown", "0.6", "external", []any{notes, "future"}, false, false},
		{"duplicate", "0.6", "external", []any{notes, notes}, false, false},
		{"out of order", "0.6", "external", []any{"tables-0.2", notes}, false, false},
		{"graphics conflict", "0.6", "bridge", []any{notes, "graphics-0.1", "graphics-0.2"}, false, false},
		{"old protocol", "0.5", "external", []any{notes}, false, false},
		{"external only", "0.6", "bridge", []any{notes, "text-style-0.1"}, false, false},
		{"bridge", "0.6", "bridge", []any{notes, "tables-0.1", "tables-0.2"}, true, true},
		{"external", "0.6", "external", []any{notes, "text-style-0.1"}, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			header := map[string]any{"extensions": tc.declared, "protocol": tc.protocol, "adapter": tc.adapter}
			if got := ValidExtensions(header); got != tc.valid {
				t.Errorf("ValidExtensions = %v, want %v", got, tc.valid)
			}
			if got := Enabled(header, notes); got != tc.notesEnabled {
				t.Errorf("Enabled(%q) = %v, want %v", notes, got, tc.notesEnabled)
			}
		})
	}
}

func TestOverlappingFlowExtensionsReportFirstRefusal(t *testing.T) {
	item := map[string]any{"type": "image", "note_mark": 1, "external_link": 1, "table_cell": 1, "style": "bold"}
	record := map[string]any{"kind": "flow_candidate", "items": []any{item}}
	for _, tc := range []struct {
		extensions []any
		want       string
	}{
		{nil, "Note evidence without declared extension"},
		{[]any{"notes-0.1"}, "Graphic evidence without declared extension"},
		{[]any{"notes-0.1", "graphics-0.2"}, "External link evidence without declared extension"},
		{[]any{"notes-0.1", "graphics-0.2", "external-links-0.1"}, "Rich table evidence without declared extension"},
		{[]any{"notes-0.1", "graphics-0.2", "tables-0.2", "external-links-0.1"}, "Text styles without declared extension"},
	} {
		header := map[string]any{"extensions": tc.extensions, "protocol": "0.6", "adapter": "external"}
		s := Stream{Records: []map[string]any{header}}
		var err error
		func() {
			defer stagefail.Recover(&err)
			s.validateAdapter(record)
		}()
		if err == nil || err.Error() != tc.want {
			t.Errorf("extensions %v: got %v, want %q", tc.extensions, err, tc.want)
		}
	}
}
