package papersource

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestLineRunsLeaveOutPictures(t *testing.T) {
	var page glyphMapPage
	err := json.Unmarshal([]byte(`{"page":3,"fonts":{"1":{"name":"cmr10"},"2":{"name":"line10"}},"metrics":{"2:1":[65781,131563,0],"2:65":[65781,131563,0]},
		"glyphs":{"font":[1,2,2,2],"char":[120,1,1,65],"dx":[0,65781,0,0],"dy":[0,0,0,0],"formula":[4,4,5,0],"picture":[0,0,1,0],"flags":[0,0,0,0]}}`), &page)
	if err != nil {
		t.Fatal(err)
	}
	runs := lineRuns{formulas: map[int64][]shippedLine{}, pages: map[int64]int{}}
	runs.addPage(page)
	if runs.pages[3] != 3 || len(runs.formulas) != 1 || len(runs.formulas[4]) != 1 {
		t.Fatalf("%+v", runs)
	}
	if line := runs.formulas[4][0]; !line.Up || line.place != 0 || line.Width < 0.9 || line.Height < 1.9 {
		t.Errorf("%+v", line)
	}
}

// A line the document does not show is declared with its formula and its place in the source.
func TestDeclareUnreadStroke(t *testing.T) {
	source := &Source{diagnostics: diagnostics.New(map[string]any{"codes": map[string]any{"math.stroke_unread": map[string]any{"level": "warning"}}}, nil, false)}
	records, err := decodeOwnerStreamRecords([]map[string]any{{"kind": "math", "formula": int64(4), "source": map[string]any{"file": "./a.tex", "line": int64(12)}},
		{"kind": "math", "formula": int64(5), "entity": int64(1), "source": map[string]any{"file": "./a.tex", "line": int64(20)}},
		{"kind": "math", "formula": int64(8), "entity": int64(1)}, {"kind": "math", "formula": int64(9)}})
	if err != nil {
		t.Fatal(err)
	}
	source.ownerHints = readOwnerHints(records)
	source.declareUnreadStroke(&struckFormula{formula: 4, nodes: []*paperdoc.Node{{ID: "n", MathML: new("<math><mi>𝑎</mi><mi>𝑏</mi></math>")}}})
	source.declareUnreadStroke(&struckFormula{formula: 8})
	source.declareUnreadStroke(&struckFormula{formula: 9})
	for at, want := range []string{"in the formula «𝑎𝑏» (a.tex:12)", "in a formula the document does not have (a.tex:20)", "(its source line is not recorded)"} {
		if message, _ := source.diagnostics.Entries()[at].(map[string]any)["message"].(string); !strings.Contains(message, want) {
			t.Errorf("%s", message)
		}
	}
}

func TestStrikeColor(t *testing.T) {
	lines := []shippedLine{{page: 1, place: 0}, {page: 1, place: 1}}
	pages, strike := map[int64]int{1: 2}, mathml.Strike{Glyphs: []int{0, 1}}
	for name, test := range map[string]struct {
		painted []string
		want    string
	}{
		"one colour":        {[]string{"#ff0000", "#ff0000"}, "#ff0000"},
		"two colours":       {[]string{"#ff0000", "#000000"}, ""},
		"no colour":         {[]string{"#ff0000", ""}, ""},
		"another line more": {[]string{"#ff0000", "#ff0000", "#ff0000"}, ""},
	} {
		if got := strikeColor(strike, lines, pages, map[int64][]string{1: test.painted}); got != test.want {
			t.Errorf("%s: %q", name, got)
		}
	}
}
