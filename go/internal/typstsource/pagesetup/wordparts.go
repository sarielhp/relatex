package pagesetup

// GlyphRun is one run of a word's glyphs: full-size, or script (smaller than the word's
// largest glyph and raised above its baseline).
type GlyphRun struct {
	Text   string
	Script bool
}

// Runs returns the word's glyphs in runs, in order, each full-size or script: a glyph
// recorded smaller than the word's largest and raised above its baseline is a script glyph
// (elsarticle fuses an author's mark with the name, "D’Onofrioa," its "a" at 6.97pt
// beside 9.96pt letters and its baseline 3.6pt up, test/cases/20261215-author-rows). Small
// capitals set smaller on the letters' own baseline are no script. Nil when no glyph is a
// script glyph, or a glyph's size, text or baseline is not recorded (stored pages older
// than the glyph text field).
func (word LayoutWord) Runs() []GlyphRun {
	largest, base := 0.0, 0.0
	for _, link := range word.Glyphs {
		if link.size <= 0 || link.text == "" || !link.baselineOK {
			return nil
		}
		if link.size > largest {
			largest, base = link.size, link.baseline
		}
	}
	runs, cut := []GlyphRun{}, false
	for _, link := range word.Glyphs {
		script := link.size < largest && link.baseline < base
		cut = cut || script
		if len(runs) > 0 && runs[len(runs)-1].Script == script {
			runs[len(runs)-1].Text += link.text
			continue
		}
		runs = append(runs, GlyphRun{Text: link.text, Script: script})
	}
	if !cut {
		return nil
	}
	return runs
}

// PrintedParts returns the word's text in runs of full-size glyphs, cut where a script glyph
// stands (Runs). Nil when nothing is cut.
func (word LayoutWord) PrintedParts() []string {
	runs := word.Runs()
	if runs == nil {
		return nil
	}
	parts := []string{}
	for _, run := range runs {
		if !run.Script {
			parts = append(parts, run.Text)
		}
	}
	return parts
}

// baselineOf is a stored baseline point (x, y) as floats, nil for anything else.
func baselineOf(value any) []float64 {
	point, ok := value.([]any)
	if !ok || len(point) != 2 {
		return nil
	}
	return []float64{num(point[0]), num(point[1])}
}
