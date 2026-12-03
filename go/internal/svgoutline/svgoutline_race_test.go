package svgoutline

import (
	"sync"
	"testing"
)

func TestConcurrentOutlineReadingAndBinding(t *testing.T) {
	svg := markerSVG("", markerUse(""))
	painted := []map[string]any{markerPaint(0, "fill_text", 20)}
	glyphs := []map[string]any{markerGlyph(20)}
	const workers = 8
	var wait sync.WaitGroup
	for range workers {
		wait.Go(func() {
			outlines := For(svg)
			if outlines == nil || len(outlines.TypedUses) != 1 {
				t.Errorf("outlines = %+v", outlines)
				return
			}
			use := outlines.TypedUses[0]
			if use.Path != "font_5_77" || use.Status != "measured" || !use.HasBounds {
				t.Errorf("use = %+v", use)
			}
			// A caller changing its copy must not corrupt the memoized reading.
			outlines.Uses[0]["path"] = "corrupted"
			if again := For(svg); again.TypedUses[0].Path != "font_5_77" {
				t.Error("memoized reading was corrupted")
			}
			bound := Bind(svg, painted, glyphs)
			if len(bound) != 1 {
				t.Errorf("bound = %v", bound)
				return
			}
			binding, ok := bound[0]["outline_binding"].(map[string]any)
			if !ok || binding["status"] != "measured" || binding["path"] != "font_5_77" {
				t.Errorf("binding = %v", binding)
			}
			if binding["bounds"] == nil {
				t.Error("binding without bounds")
			}
		})
	}
	wait.Wait()
}

func TestMalformedOutlinesAreRefused(t *testing.T) {
	cases := map[string]string{
		"Malformed SVG outline path":      `<path id="font_5_77" d="M0 0 L1 2 !"/>`,
		"Invalid SVG outline coordinate":  `<path id="font_5_77" d="M 1. 2 L 3 4"/>`,
		"Unsupported SVG outline command": `<path id="font_5_77" d="M0 0 A1 1 0 0 0 2 2"/>`,
	}
	for want, target := range cases {
		if got := bindFailure(func() { For(markerSVG(target, markerUse(""))) }); got != want {
			t.Errorf("For(%q) failure = %q, want %q", target, got, want)
		}
	}
	missing := markerSVG(`<path id="other" d="M0 0H1V1H0Z"/>`, markerUse(""))
	if got := bindFailure(func() { For(missing) }); got != "Missing SVG glyph outline" {
		t.Errorf("missing target failure = %q", got)
	}
	if got := bindFailure(func() { For([]byte("not an svg")) }); got != "" {
		t.Errorf("a non-SVG document failed: %q", got)
	}
	if outlines := For([]byte("not an svg")); outlines == nil || len(outlines.TypedUses) != 0 {
		t.Errorf("non-SVG reading = %+v", outlines)
	}
}

func TestEmptyOutline(t *testing.T) {
	outlines := For(markerSVG(`<path id="font_5_77" d=""/>`, markerUse("")))
	if outlines == nil || len(outlines.TypedUses) != 1 {
		t.Fatalf("outlines = %+v", outlines)
	}
	use := outlines.TypedUses[0]
	if use.Status != "empty_outline" || use.HasBounds {
		t.Errorf("empty outline = %+v", use)
	}
	if use.Bounds != [4]float64{} {
		t.Errorf("empty outline bounds = %v", use.Bounds)
	}
}
