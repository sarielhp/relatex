package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/typsttables"
)

// A cell has the author's colour, and its text the ink the page shows on that colour (decision 099).
func TestColouredCellHasItsFillAndInk(t *testing.T) {
	shown := []any{
		map[string]any{"ink": "#ff0000", "fill": "#ffcccc", "adjusted": "#c00000"},
		map[string]any{"ink": "#0000ff", "adjusted": "#000099"},
	}
	document := &paperdoc.Document{Extra: map[string]any{contrast.Field: map[string]any{"items": shown}}}
	e := hosted(core.DocFacts{Document: document}, &testWriter{})
	for _, test := range []struct{ name, fill, ink, want string }{
		{"white on black", "#000000", "#ffffff", `table.cell(fill: rgb("#000000"))[#text(fill: rgb("#ffffff"))[word]]`},
		{"an ink adjusted for the fill", "#ffcccc", "#ff0000", `table.cell(fill: rgb("#ffcccc"))[#text(fill: rgb("#c00000"))[word]]`},
		{"an ink adjusted for the page only", "#ffcccc", "#0000ff", `table.cell(fill: rgb("#ffcccc"))[#text(fill: rgb("#0000ff"))[word]]`},
		{"no ink", "#ffcccc", "", `table.cell(fill: rgb("#ffcccc"))[word]`},
		{"no fill", "", "#ffffff", `[word]`},
		{"no colour", "red", "#ffffff", `[word]`},
	} {
		if got := typsttables.TableCell(e.ctx, core.Env{}, colouredCell(test.fill, test.ink)); got != test.want {
			t.Errorf("%s: %s, want %s", test.name, got, test.want)
		}
	}
}

// In a cell without a colour the text and the formulas have the ink the light page shows on its own background; outside a
// table they have none. An ink that cannot be read on the paper is left out and declared.
func TestTextInACellHasItsInk(t *testing.T) {
	shown := []any{
		map[string]any{"ink": "#00ff00", "adjusted": "#008600"},
		map[string]any{"ink": "#ff0000", "fill": "#ffcccc", "adjusted": "#c00000"},
	}
	document := &paperdoc.Document{Extra: map[string]any{contrast.Field: map[string]any{"items": shown}}}
	const left = "[word]"
	for _, test := range []struct {
		name, ink, want string
		lost            int
	}{
		{"an ink", "#0000ff", `[#text(fill: rgb("#0000ff"))[word]]`, 0},
		{"an ink adjusted for the page", "#00ff00", `[#text(fill: rgb("#008600"))[word]]`, 0},
		{"an ink adjusted for a fill only", "#ff0000", left, 1},
		{"white", "#ffffff", left, 1},
		{"black", "#000000", left, 0},
	} {
		e := hosted(core.DocFacts{Document: document}, &testWriter{})
		if got := typsttables.TableCell(e.ctx, core.Env{TableDepth: 1}, colouredCell("", test.ink)); got != test.want {
			t.Errorf("%s: %s, want %s", test.name, got, test.want)
		}
		if lost := len(e.ctx.Losses.All()); lost != test.lost {
			t.Errorf("%s: %d losses, want %d", test.name, lost, test.lost)
		}
		if got := typsttables.TableCell(e.ctx, core.Env{}, colouredCell("", test.ink)); got != test.want {
			t.Errorf("%s outside a table: %s", test.name, got)
		}
	}
}

// A table in a coloured cell stands on that colour, and its own cells' colours count first.
func TestTableInAColouredCellStandsOnItsColour(t *testing.T) {
	e := hosted(core.DocFacts{Document: &paperdoc.Document{}}, &testWriter{})
	inherited := typsttables.TableCell(e.ctx, core.Env{Ground: "#000000"}, colouredCell("", "#ffffff"))
	if !strings.Contains(inherited, `rgb("#ffffff")`) || strings.Contains(inherited, "table.cell") {
		t.Errorf("a cell without a colour in a black one: %s", inherited)
	}
}

func colouredCell(fill, ink string) *paperdoc.Cell {
	span := map[string]any{"type": "text", "text": "word"}
	if ink != "" {
		span["color"] = ink
	}
	cell := map[string]any{"row": int64(0), "column": int64(0), "rowspan": int64(1), "colspan": int64(1), "content": []any{span}}
	if fill != "" {
		cell["fill"] = fill
	}
	return paperdoc.CellFromMap(cell)
}
