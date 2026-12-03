package paperdoc

import "regexp"

// glyphNamePattern is a PostScript glyph name (marvosym's Tumbler, WashCotton).
var glyphNamePattern = regexp.MustCompile(`\A[A-Za-z][A-Za-z0-9._]{0,62}\z`)

// validateSpanGlyphName: a text span that holds one glyph with no Unicode character (U+FFFD) may
// carry the glyph's name from its symbol font, which the outputs speak in its place.
func validateSpanGlyphName(span *Span) {
	if _, bad := span.Extra["glyph_name"]; bad {
		fail("Invalid span glyph name")
	}
	if span.GlyphName == nil {
		return
	}
	if span.Type != "text" || !glyphNamePattern.MatchString(*span.GlyphName) || span.Text == nil || *span.Text != "\ufffd" {
		fail("Invalid span glyph name")
	}
}
