package pdffonts

// outlineSource is the glyph shapes of an installed original: a TrueType program's glyf outlines or an
// OpenType program's CFF charstrings (an Adobe Song Std or Source Han face).
type outlineSource interface {
	shape(gid int) (glyphShape, bool)
	count() int // the number of glyphs
}

func (o *outlineFont) count() int { return o.glyphs }

func (o *cffOutlines) count() int { return len(o.charStrings) }

// readableOutlines reports whether an installed sfnt's outlines can be matched (a name-keyed CFF program cannot).
func readableOutlines(data []byte) bool {
	_, err := parseOriginalOutlines(data, tableDirectory(data))
	return err == nil
}

// parseOriginalOutlines reads the outlines of an installed sfnt: its CFF table when it is an OpenType
// "OTTO" program (CID-keyed CFF only, as a figure subset's), else its glyf outlines.
func parseOriginalOutlines(data []byte, tables map[string][]byte) (outlineSource, error) {
	if len(data) >= 4 && string(data[:4]) == "OTTO" {
		return parseCFFOutlines(tables["CFF "])
	}
	return parseOutlines(data)
}
