package pagesetup

import (
	"slices"
	"strings"
)

// A formula in a running head (papers6/0499, "THE Out(F_n)-ACTION ON H_b^2(F_n, R)"): where every glyph of
// the line records its baseline and text, each script is set as one (#sub, #super). The line's words carry
// private-use marks for this until they are written (furnSegmentText).
const (
	furnSubMark   = '\uE000'
	furnSuperMark = '\uE001'
	furnEndMark   = '\uE002'
	// furnLatexMark and furnTexMark stand for the logos \LaTeX and \TeX (furnLogo).
	furnLatexMark = '\uE003'
	furnTexMark   = '\uE004'
	// furnStackSlack is how far, in points, a subscript must start inside the word before it to be stacked.
	furnStackSlack = 0.5
)

// furnMark reports one of the marks above or of a name's stand-ins (furnheads.go).
func furnMark(r rune) bool { return r >= furnSubMark && r <= furnRightName }

var furnScriptMarkup = strings.NewReplacer(string(furnSubMark), "#sub[", string(furnSuperMark), "#super[",
	string(furnEndMark), "];", string(furnLatexMark), furnLatexMarkup, string(furnTexMark), furnTexMarkup)

// The logos as LaTeX sets them (latex.ltx \TeX and \LaTeX): the E half an ex low, the A small and raised, all kerned together.
const (
	furnTexMarkup   = "T#h(-0.1667em);#text(baseline: 0.215em)[E];#h(-0.125em);X"
	furnLatexMarkup = "L#h(-0.36em);#text(size: 0.7em, baseline: -0.29em)[A];#h(-0.15em);" + furnTexMarkup
)

// furnMarkScripts is the line with its scripts marked; false when a glyph is neither on the line's baseline
// nor a small glyph off it, or the glyphs do not spell their word: then the text is not printed.
func furnMarkScripts(line []furnWord) ([]furnWord, bool) {
	median := furnLineSize(line)
	baseline, ok := furnLineBaseline(line)
	if !ok || median <= 0 {
		return nil, false
	}
	out := slices.Clone(line)
	for index, word := range line {
		marked, spelled := furnWordScripts(word, baseline, furnScriptShare*median)
		if !spelled {
			return nil, false
		}
		out[index].text = marked
	}
	return furnStackScripts(out), true
}

// furnStackScripts joins a subscript word standing under the superscript that ends the word before it (H_b^2
// is the words "H2" and "b") into that word, ahead of the superscript: LaTeX reads it "Hb2".
func furnStackScripts(line []furnWord) []furnWord {
	out := line[:1]
	for _, word := range line[1:] {
		last := &out[len(out)-1]
		at := strings.LastIndex(last.text, string(furnSuperMark))
		if word.x0 >= last.x1-furnStackSlack || at < 0 || !furnOneSubscript(word.text) {
			out = append(out, word)
			continue
		}
		last.text = last.text[:at] + word.text + last.text[at:]
		last.x1 = max(last.x1, word.x1)
	}
	return out
}

// furnOneSubscript reports a word that is one subscript run and nothing else.
func furnOneSubscript(text string) bool {
	rest, ok := strings.CutPrefix(text, string(furnSubMark))
	return ok && strings.Index(rest, string(furnEndMark)) == len(rest)-len(string(furnEndMark))
}

// furnWordScripts is one word's text with each run of subscript or superscript glyphs between marks.
func furnWordScripts(word furnWord, baseline, small float64) (string, bool) {
	if logo := furnLogo(word, baseline); logo != 0 {
		return string(logo), true
	}
	var marked, spelled strings.Builder
	open := rune(0)
	for _, glyph := range word.glyphs {
		mark, ok := furnScriptMark(glyph, baseline, small)
		if !ok {
			return "", false
		}
		if mark != open {
			if open != 0 {
				marked.WriteRune(furnEndMark)
			}
			if mark != 0 {
				marked.WriteRune(mark)
			}
			open = mark
		}
		marked.WriteString(glyph.text)
		spelled.WriteString(glyph.text)
	}
	if open != 0 {
		marked.WriteRune(furnEndMark)
	}
	return marked.String(), len(word.glyphs) > 0 && spelled.String() == word.text
}

// furnScriptMark is the mark a glyph is set under, 0 on the line's baseline. Baselines grow downward.
func furnScriptMark(glyph layoutGlyphLink, baseline, small float64) (rune, bool) {
	switch {
	case !glyph.baselineOK:
		return 0, false
	case absFloat(glyph.baseline-baseline) <= furnCoordinateTolerance:
		return 0, true
	case glyph.size >= small:
		return 0, false
	case glyph.baseline > baseline:
		return furnSubMark, true
	default:
		return furnSuperMark, true
	}
}

// furnLogo is the mark of the TeX logo a word prints, 0 for any other word: the letters T, E and X with the E
// alone set lower (Springer's "Springer Nature 2021 \LaTeX\ template" at the top of every page, papers3/0707),
// and before them, for \LaTeX, an L and a raised A.
func furnLogo(word furnWord, baseline float64) rune {
	letters := strings.TrimPrefix(word.text, "LA")
	if letters != "TEX" || len(word.glyphs) != len(word.text) {
		return 0
	}
	for index, glyph := range word.glyphs {
		shift := glyph.baseline - baseline
		switch letter := word.text[index]; {
		case !glyph.baselineOK || glyph.text != string(letter):
			return 0
		case letter == 'E' && shift <= furnCoordinateTolerance:
			return 0
		case letter == 'A' && shift >= -furnCoordinateTolerance:
			return 0
		case letter != 'E' && letter != 'A' && absFloat(shift) > furnCoordinateTolerance:
			return 0
		}
	}
	if len(letters) < len(word.text) {
		return furnLatexMark
	}
	return furnTexMark
}
