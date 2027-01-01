package paperdoc

import (
	"strings"
	"testing"
)

// A display in a listing is declared; a listing of lines and a float is as it should be.
func TestForeignBlocksInCodeAreReported(t *testing.T) {
	b := degradeBuilder(t)
	b.nodes = map[string]*Node{"c": {Type: "code", Children: []string{"l", "f"}}, "l": {Type: "paragraph"}, "f": {Type: "table_float"},
		"d": {Type: "display_math"}}
	b.reportForeignInCode()
	if len(b.diagnostics.Entries()) != 0 {
		t.Fatalf("lines and a float: %v", b.diagnostics.Entries())
	}
	b.nodes["c"].Children = []string{"l", "d", "f"}
	b.reportForeignInCode()
	if lines := strings.Join(b.diagnostics.Lines("whatever"), "\n"); !strings.Contains(lines, "code.foreign_block") || !strings.Contains(lines, "1 blocks") {
		t.Fatalf("diagnostics: %s", lines)
	}
}
