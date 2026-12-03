package contrast

import (
	"math"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/rubynum"
)

func parse(t *testing.T, hex string) RGB {
	t.Helper()
	color, ok := Parse(hex)
	if !ok {
		t.Fatalf("unparsable %s", hex)
	}
	return color
}

// The WCAG ratios of known pairs.
func TestRatioOfKnownPairs(t *testing.T) {
	for _, row := range []struct {
		a, b string
		want float64
	}{{"#000000", "#ffffff", 21}, {"#777777", "#ffffff", 4.48}, {"#0000ff", "#ffffff", 8.59}, {"#ffffff", "#ffffff", 1}} {
		if got := rubynum.Round(Ratio(parse(t, row.a), parse(t, row.b)), 2); got != row.want {
			t.Errorf("%s on %s: %v, want %v", row.a, row.b, got, row.want)
		}
	}
	if _, ok := Parse("rgb(0, 0, 0)"); ok {
		t.Error("parsed a non-hex color")
	}
}

// An adjusted ink reaches the ratio, keeps its hue, moves the right way, and is the smallest such
// move: a lightness 0.01 closer to the ink fails.
func TestAdjustIsTheSmallestLightnessChange(t *testing.T) {
	cases := []struct {
		ink, background string
		lighten         bool
	}{{"#00ff00", "#faf9f6", false}, {"#ff0000", "#faf9f6", false}, {"#ff00ff", "#eef7ea", false}, {"#00ffff", "#faf9f6", false},
		{"#0000ff", "#1b1d22", true}, {"#000080", "#202836", true}, {"#ff0000", "#1f2a21", true}, {"#000066", "#1b1d22", true}}
	for _, row := range cases {
		ink, background := parse(t, row.ink), parse(t, row.background)
		adjusted := Adjust(ink, []RGB{background}, TextRatio, row.lighten)
		if Ratio(adjusted, background) < TextRatio {
			t.Errorf("%s: %s reads at %.2f", row.ink, adjusted.Hex(), Ratio(adjusted, background))
		}
		lightness, chroma, hue := ink.oklch()
		moved, newChroma, newHue := adjusted.oklch()
		if (moved > lightness) != row.lighten {
			t.Errorf("%s: lightness %.3f to %.3f", row.ink, lightness, moved)
		}
		if newChroma > 0.03 && math.Abs(math.Remainder(newHue-hue, 2*math.Pi)) > 0.05 {
			t.Errorf("%s: hue %.3f to %.3f", row.ink, hue, newHue)
		}
		step := 0.01
		if row.lighten {
			step = -0.01
		}
		closer := fromOKLCH(moved+step, chroma, hue).quantized()
		if Ratio(closer, background) >= TextRatio {
			t.Errorf("%s: %s is not the smallest change (%s passes)", row.ink, adjusted.Hex(), closer.Hex())
		}
	}
}

// An ink that already reads keeps its exact value.
func TestAdjustKeepsAReadableInk(t *testing.T) {
	navy := parse(t, "#000080")
	if Adjust(navy, []RGB{parse(t, "#faf9f6")}, TextRatio, false) != navy {
		t.Error("navy changed on the light page")
	}
	if got := Dark.Shown("#ffffaa", nil); got != "#ffffaa" {
		t.Errorf("light yellow changed to %s in the dark theme", got)
	}
	if got := Dark.Shown("not a color", nil); got != "not a color" {
		t.Errorf("unparsable color changed to %s", got)
	}
}

func colorDocument() map[string]any {
	span := func(color string) map[string]any { return map[string]any{"type": "text", "text": "x", "color": color} }
	return map[string]any{"nodes": map[string]any{
		"d":  map[string]any{"type": "document", "children": []any{"p1", "t"}},
		"p1": map[string]any{"type": "paragraph", "content": []any{span("#00ff00"), span("#000080"), span("#000000"), map[string]any{"type": "rule", "color": "#ffff00"}}},
		"t":  map[string]any{"type": "theorem", "children": []any{"pr"}},
		"pr": map[string]any{"type": "proof", "children": []any{"p2"}},
		"p2": map[string]any{"type": "paragraph", "content": []any{span("#ff0000")}},
	}}
}

// The inks are the text spans' colors with the innermost structure's background; black and rules
// are not inks.
func TestInksAndTheirBackgrounds(t *testing.T) {
	inks := Inks(colorDocument())
	want := map[string][]string{"#00ff00": {"page"}, "#000080": {"page"}, "#ff0000": {"proof"}}
	if !canonjson.Equal(len(inks), len(want)) {
		t.Fatalf("inks %v", inks)
	}
	for color, kinds := range want {
		if len(inks[color]) != 1 || inks[color][0] != kinds[0] {
			t.Errorf("%s: %v, want %v", color, inks[color], kinds)
		}
	}
}

// The record names each failing ink with its adjustment, and Restore reads the adjusted ink back
// as the PDF's while refusing a record the inks do not give.
func TestAdjustmentsRecordAndRestore(t *testing.T) {
	document := colorDocument()
	record := Adjustments(document)
	items := record["items"].([]any)
	first, second := items[0].(map[string]any), items[1].(map[string]any)
	if len(items) != 2 || first["ink"] != "#00ff00" || second["ink"] != "#ff0000" {
		t.Fatalf("record %v", record)
	}
	if first["background"] != "#faf9f6" || second["background"] != "#eef7ea" {
		t.Errorf("backgrounds %v", items)
	}
	document[Field] = record
	adjusted := first["adjusted"].(string)
	inventory := map[string]any{"blocks": []any{map[string]any{"content": []any{map[string]any{"color": adjusted, "text": adjusted}}}},
		"text_paint": []any{map[string]any{"color": cssRGB(adjusted)}}, "tables": []any{map[string]any{"run_colors": []any{cssRGB(adjusted), nil}}}}
	restored := Restore(inventory, document)
	span := restored["blocks"].([]any)[0].(map[string]any)["content"].([]any)[0].(map[string]any)
	if span["color"] != "#00ff00" || span["text"] != adjusted {
		t.Errorf("restored span %v", span)
	}
	if restored["text_paint"].([]any)[0].(map[string]any)["color"] != "rgb(0, 255, 0)" {
		t.Errorf("restored paint %v", restored["text_paint"])
	}
	if colors := restored["tables"].([]any)[0].(map[string]any)["run_colors"].([]any); colors[0] != "rgb(0, 255, 0)" || colors[1] != nil {
		t.Errorf("restored run colors %v", colors)
	}
	first["adjusted"] = "#000000"
	defer func() {
		if recover() == nil {
			t.Error("a forged adjustment was accepted")
		}
	}()
	Restore(inventory, document)
}

func TestDocumentBackdropsAndCanvasScoped(t *testing.T) {
	doc := map[string]any{
		"nodes": map[string]any{"bad": map[string]any{"children": "not-a-list"}},
		"text_paint": map[string]any{
			"canvas": "#f0f1f2",
			"backdrops": []any{
				map[string]any{"ink": "#112233", "fill": "#ddeeff", "text": "hello"},
			},
		},
	}
	if got := Canvas(doc); got != "#f0f1f2" {
		t.Fatalf("Canvas = %q", got)
	}
	backdrops := DocumentBackdrops(doc)
	if len(backdrops["#112233"]) != 1 || backdrops["#112233"][0].Fill != "#ddeeff" {
		t.Fatalf("DocumentBackdrops = %+v", backdrops)
	}
}
