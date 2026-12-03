package paintmodel

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/schema"
)

// A table-paint-4 table's colour is a computed CSS colour (TableColor), black or a table ink; the
// contracts admit that pattern and nothing else (the cohort smoke's paper-document refused it once).
func TestTablePaintColorContract(t *testing.T) {
	file, err := os.Open(filepath.Join("..", "..", "..", "schemas", "table-paint-v4.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	value, err := canonjson.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	tables := value.(map[string]any)["properties"].(map[string]any)["tables"].(map[string]any)
	color := tables["items"].(map[string]any)["properties"].(map[string]any)["color"].(map[string]any)
	for text, valid := range map[string]bool{"rgb(0, 0, 0)": true, "rgb(35, 55, 59)": true, "#23373b": false, "rgb(35,55,59)": false} {
		failed := func() (failed bool) {
			defer func() { failed = recover() != nil }()
			schema.Validate(text, color, "$.color")
			return false
		}()
		if failed == valid {
			t.Errorf("%q: valid %v, want %v", text, !failed, valid)
		}
	}
}
