package pagesetup

// Folio rows: amsart and svjour set the folio in a box of its own at the end of a head whose text
// ends close to it, so the layout reads one word where LaTeX printed two ("INTEGRALS11", papers/0204
// from page 11 on; "DISTRIBUTION3", papers6/0625). The record holds the folio as a row of its own:
// the word is cut where that row begins or ends, and the folio is known to stand apart from the text.

// furnCutFolioRows is the line with its words cut at the edges of the chosen rows (the line's text, in
// order) that are a folio alone, those folios marked. A word whose glyphs do not spell it, or record
// no place, stays whole.
func furnCutFolioRows(line []furnWord, rows []furnRow, chosen []int) []furnWord {
	type span struct{ from, to int }
	folios, at := []span{}, 0
	for _, index := range chosen {
		if _, ok := folioToken(rows[index].text); ok {
			folios = append(folios, span{at, at + len(rows[index].text)})
		}
		at += len(rows[index].text)
	}
	out := make([]furnWord, 0, len(line)+1)
	at = 0
	for _, word := range line {
		parts := []furnWord{word}
		for _, folio := range folios {
			parts = furnCutLast(parts, at, folio.from)
			parts = furnCutLast(parts, at, folio.to)
		}
		for _, part := range parts {
			from := at
			at += len(furnCompact(part.text))
			for _, folio := range folios {
				part.folioRow = part.folioRow || (from == folio.from && at == folio.to)
			}
			out = append(out, part)
		}
	}
	return out
}

// furnCutLast is a word's parts, the first starting at byte start of the line's text, with the last one
// cut at byte cut when that lies inside it.
func furnCutLast(parts []furnWord, start, cut int) []furnWord {
	last := len(parts) - 1
	for _, part := range parts[:last] {
		start += len(part.text)
	}
	left, right, ok := parts[last].cutAt(cut - start)
	if !ok {
		return parts
	}
	return append(parts[:last:last], left, right)
}

// cutAt is the word's two parts around byte at of its text, their boxes read from the glyphs' places.
func (w furnWord) cutAt(at int) (left, right furnWord, ok bool) {
	if at <= 0 || at >= len(w.text) || furnCompact(w.text) != w.text {
		return w, w, false
	}
	offset := 0
	for index, glyph := range w.glyphs {
		if offset == at {
			if !glyph.baselineOK || glyph.x <= w.x0 || glyph.x >= w.x1 {
				return w, w, false
			}
			left, right = w, w
			left.text, left.glyphs, left.x1 = w.text[:at], w.glyphs[:index], glyph.x
			right.text, right.glyphs, right.x0, right.kerned = w.text[at:], w.glyphs[index:], glyph.x, false
			return left, right, true
		}
		offset += len(furnCompact(glyph.text))
	}
	return w, w, false
}
