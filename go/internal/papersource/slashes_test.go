package papersource

import (
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/mathml"
)

const pt = 65536 // sp

// slashPage is a page with one formula: glyphs of a font of 10pt, each at its place, the slash with TeX's metrics.
func slashPage(glyphs ...slashGlyph) glyphMapPage {
	page := glyphMapPage{Page: 1, Metrics: map[string][]int64{"1:54": {0, 694 * pt / 100, 194 * pt / 100},
		"1:824": {0, 694 * pt / 100, 194 * pt / 100}, "1:1": {7 * pt, 5 * pt, 0}, "1:3": {5 * pt, 75 * pt / 10, 25 * pt / 10}, "1:2": {28 * pt / 10, 7 * pt, 2 * pt}}}
	var last int64
	g := &page.Glyphs
	for _, glyph := range glyphs {
		at := int64(glyph.at * pt)
		g.Text, g.Char, g.Font = append(g.Text, glyph.text), append(g.Char, glyph.char), append(g.Font, 1)
		g.DX, g.DY, last = append(g.DX, at-last), append(g.DY, 0), at
		g.Formula, g.Flags = append(g.Formula, max(glyph.formula, 1)), append(g.Flags, 0)
		g.Picture, g.Copy = append(g.Picture, 0), append(g.Copy, 0)
	}
	return page
}

type slashGlyph struct {
	text    string
	char    int64
	at      float64
	formula int64
}

func slashAt(at float64) slashGlyph { return slashGlyph{text: combiningSlash, char: 54, at: at} }

func TestSlashReader(t *testing.T) {
	sign := func(text string, at float64) slashGlyph { return slashGlyph{text: text, char: 1, at: at} }
	for name, test := range map[string]struct {
		glyphs []slashGlyph
		want   []string
	}{
		"on the relation":     {[]slashGlyph{sign("a", 0), slashAt(10), sign("≪", 10), sign("b", 20)}, []string{"≪"}},
		"on a bar":            {[]slashGlyph{slashAt(10), {text: "|", char: 2, at: 10}, sign("b", 20)}, []string{"|"}},
		"on models":           {[]slashGlyph{slashAt(10), {text: "|", char: 2, at: 10}, sign("=", 11.1)}, []string{"⊨"}},
		"a bar and an equals": {[]slashGlyph{slashAt(10), {text: "|", char: 2, at: 10}, sign("=", 13)}, []string{"|"}},
		"on cong":             {[]slashGlyph{slashAt(10), sign("∼", 10), sign("=", 10)}, []string{"≅"}},
		"on a long arrow":     {[]slashGlyph{slashAt(13), sign("=", 10), sign("⇒", 15)}, []string{"⟹"}},
		"signs side by side":  {[]slashGlyph{slashAt(10), sign("=", 10), sign("⇒", 17)}, []string{"="}},
		"an overlay accent":   {[]slashGlyph{{text: combiningSlash, char: 824, at: 17}, sign("⊧", 11)}, []string{"⊧"}},
		"beside the next":     {[]slashGlyph{slashAt(10), sign("≪", 20)}, []string{""}},
		"before the slash":    {[]slashGlyph{slashAt(20), sign("≪", 5)}, []string{""}},
		"of another formula":  {[]slashGlyph{slashAt(10), {text: "≪", char: 1, at: 10, formula: 2}}, []string{""}},
		"at the end":          {[]slashGlyph{sign("a", 0), slashAt(10)}, []string{""}},
		"none":                {[]slashGlyph{sign("a", 0), sign("/", 7), sign("≪", 12)}, nil},
		"slashed":             {[]slashGlyph{sign("a", 0), {text: "/", char: 3, at: 11.5}, sign("D", 10)}, []string{"D"}},
		"a tight fraction":    {[]slashGlyph{{text: "/", char: 3, at: 10}, sign("b", 13.33)}, nil},
		"at its left edge":    {[]slashGlyph{{text: "/", char: 3, at: 10}, sign("D", 10)}, []string{"D"}},
		"at its right edge":   {[]slashGlyph{sign("D", 10), {text: "/", char: 3, at: 12}}, []string{"D"}},
		"sign first":          {[]slashGlyph{sign("D", 10), {text: "/", char: 3, at: 11}, sign("b", 20)}, []string{"D"}},
		"a quotient":          {[]slashGlyph{{text: "/", char: 3, at: 10}, {text: "/", char: 3, at: 10.5}}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			formulas := map[int64]*shippedSlashes{}
			newSlashReader(slashPage(test.glyphs...)).add(formulas)
			if got := formulas[1].over; !slices.Equal(got, test.want) {
				t.Fatalf("got %q, want %q", got, test.want)
			}
		})
	}
	page := slashPage(slashAt(10), sign("≪", 10), slashAt(30), sign("≪", 30))
	page.Glyphs.Copy, page.Glyphs.Picture = []int64{0, 0, 1, 1}, []int64{0, 0, 0, 0}
	formulas := map[int64]*shippedSlashes{}
	newSlashReader(page).add(formulas)
	if got := formulas[1].over; !slices.Equal(got, []string{"≪"}) {
		t.Fatalf("a box set twice: %q", got)
	}
}

// \not\mapsto prints the slash on a bar without width, \not\doteq on an equals sign with a dot over it.
func TestSlashOnASignOfTwoGlyphs(t *testing.T) {
	mapsto := slashPage(slashAt(10), slashGlyph{text: "↦", char: 4, at: 10}, slashGlyph{text: "→", char: 1, at: 10})
	mapsto.Metrics["1:4"] = []int64{0, 5 * pt, 0}
	doteq := slashPage(slashAt(10), slashGlyph{text: ".", char: 2, at: 12.5}, slashGlyph{text: "=", char: 1, at: 10})
	doteq.Glyphs.DY[1], doteq.Glyphs.DY[2] = -5*pt, 5*pt
	for sign, page := range map[string]glyphMapPage{"↦": mapsto, "≐": doteq} {
		formulas := map[int64]*shippedSlashes{}
		newSlashReader(page).add(formulas)
		if got := formulas[1].over; !slices.Equal(got, []string{sign}) {
			t.Errorf("%s: %q", sign, got)
		}
	}
}

// A slash half on a sign may tighten a fraction or strike a letter: nothing is written, and the formula is declared.
func TestUnclearSlash(t *testing.T) {
	for at, unclear := range map[float64]bool{10: false, 11.67: true, 13.33: false} {
		formulas := map[int64]*shippedSlashes{}
		newSlashReader(slashPage(slashGlyph{text: "/", char: 3, at: 10}, slashGlyph{text: "D", char: 1, at: at})).add(formulas)
		if got := formulas[1]; len(got.unclear) > 0 != unclear || len(got.over) > 0 != (at == 10) {
			t.Errorf("D at %g: %+v", at, got)
		}
	}
}

// The slash's line passes beside a small raised letter whose box it overlaps ({}^{h\nu_i}/_{kT}).
func TestSlashBesideRaisedLetter(t *testing.T) {
	slash := [3]int64{441 * pt / 100, 675 * pt / 100, 161 * pt / 100}
	raised, plain := [3]int64{139 * pt / 100, 327 * pt / 100, 0}, [3]int64{28 * pt / 10, 66 * pt / 10, 0}
	if crosses(slash, raised, 0.42*pt, -2.84*pt, 1.39*pt) {
		t.Error("the raised letter is struck")
	}
	if !crosses(slash, plain, 0.8*pt, 0, 2.8*pt) || !crosses(slash, [3]int64{}, 0, 0, pt) {
		t.Error("a letter on the line is not struck")
	}
}

// In a table set sideways the glyphs of a line share one x: the places are read along the line.
func TestTurnedSlash(t *testing.T) {
	for step, struck := range map[float64]bool{4.9: false, -1: true} {
		page := slashPage(slashGlyph{text: "/", char: 3, at: 10}, slashGlyph{text: "D", char: 1, at: 10})
		page.Glyphs.DY[1] = int64(-step * pt)
		page.Matrices = map[string]any{"1": []any{0.0, 1.0, -1.0, 0.0}}
		formulas := map[int64]*shippedSlashes{}
		newSlashReader(page).add(formulas)
		if got := formulas[1]; len(got.over) > 0 != struck || len(got.unclear) > 0 {
			t.Errorf("a step of %g: %+v", step, got)
		}
	}
}

func TestWriteFormulaSlashes(t *testing.T) {
	overlaid := `<math><mi>𝑎</mi><munder><mi mathvariant="normal">⊧</mi></munder><mi>𝑏</mi></math>`
	restored := `<math><mi>𝑎</mi><mo lspace="0" rspace="0">⊧` + combiningSlash + `</mo><mi>𝑏</mi></math>`
	classic := `<math><mi>𝑎</mi><mo lspace="0.278em" rspace="0"≯</mo><mo lspace="0" rspace="0.278em">≪</mo></math>`
	for name, test := range map[string]struct {
		source  string
		shipped shippedSlashes
		want    string
		ok      bool
	}{
		"restored":                  {overlaid, shippedSlashes{over: []string{"⊧"}}, restored, true},
		"on another sign":           {overlaid, shippedSlashes{over: []string{"≪"}}, overlaid, false},
		"another mark":              {overlaid, shippedSlashes{}, overlaid, false},
		"one printed too many":      {overlaid, shippedSlashes{over: []string{"⊧", "⊧"}}, overlaid, false},
		"classic":                   {classic, shippedSlashes{over: []string{"≪"}}, classic, true},
		"classic, over nothing":     {classic, shippedSlashes{over: []string{""}}, classic, false},
		"classic, a slash lost":     {classic, shippedSlashes{over: []string{"≪", "≪"}}, classic, false},
		"no slash left of the sign": {`<math><mo>≪</mo></math>`, shippedSlashes{over: []string{"≪"}}, `<math><mo>≪</mo></math>`, false},
		"negated by the font":       {`<math><mo>≢</mo></math>`, shippedSlashes{whole: []string{"≡"}}, `<math><mo>≢</mo></math>`, true},
		"moved":                     {`<math><mo>/</mo><mspace width="-0.5em"/><mi>𝐸</mi></math>`, shippedSlashes{over: []string{"E"}, plain: []mathml.SlashSide{mathml.SlashOnNext}}, `<math><mi>𝐸` + combiningSlash + `</mi></math>`, true},
		"tightened only":            {`<math><mo>/</mo><mspace width="-0.1em"/><mi>𝐸</mi></math>`, shippedSlashes{plain: []mathml.SlashSide{mathml.SlashBeside}}, `<math><mo>/</mo><mspace width="-0.1em"/><mi>𝐸</mi></math>`, true},
	} {
		t.Run(name, func(t *testing.T) {
			record := map[string]any{"mathml": test.source, "colored": test.source}
			if ok := writeFormulaSlashes(record, test.shipped); ok != test.ok || record["mathml"] != test.want || record["colored"] != test.want {
				t.Fatalf("%t %v, want %t %s", ok, record["mathml"], test.ok, test.want)
			}
		})
	}
}

func TestDeclareLostSlash(t *testing.T) {
	source := &Source{diagnostics: diagnostics.New(map[string]any{"codes": map[string]any{"math.negation_lost": map[string]any{"level": "error"}}}, nil, false)}
	record := map[string]any{"kind": "math", "formula": int64(3), "mathml": `<math><mi>𝑎</mi><mo>≪</mo></math>`, "source": map[string]any{"file": "./a.tex", "line": int64(12)}}
	source.declareLostSlash(record, formulaPlaces([]map[string]any{record})[3], []string{"≪"})
	entries := source.diagnostics.Entries()
	message, _ := entries[0].(map[string]any)["message"].(string)
	if len(entries) != 1 || entries[0].(map[string]any)["level"] != "error" || !strings.Contains(message, "«𝑎≪» (a.tex:12)") {
		t.Fatalf("%v", entries)
	}
}

func TestSlashAdvice(t *testing.T) {
	for signs, want := range map[string][2]bool{"": {false, true}, "≪": {false, true}, "p": {true, false}, "∂": {true, false}, "p ≪": {true, true}} {
		got := slashAdvice(strings.Split(signs, " "))
		if strings.Contains(got, `\slashed{`) != want[0] || strings.Contains(got, `\nleq`) != want[1] {
			t.Errorf("%q: %s", signs, got)
		}
	}
}

// Under \reflectbox the slash of \not is over the mirrored sign, which the formula has too.
func TestSlashOverAMirroredSign(t *testing.T) {
	page := slashPage(slashGlyph{text: "/", char: 3, at: 10}, slashGlyph{text: "D", char: 1, at: 10})
	page.Glyphs.Text[1] = "∈"
	for matrix, want := range map[float64]string{-1: "∋", 1: "∈"} {
		page.Matrices = map[string]any{"1": []any{matrix, 0.0, 0.0, 1.0}, "2": []any{matrix, 0.0, 0.0, 1.0}}
		if got := newSlashReader(page).printed(0, "∈"); got != want {
			t.Errorf("%v: %s, want %s", matrix, got, want)
		}
	}
}
