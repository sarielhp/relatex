package assets

import (
	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// Crops is the cropped PDF evidence keyed by reading filename.
type Crops struct {
	Files    map[string][]byte
	Pictures map[string][]DrawnPicture
}

// ReadCrops replaces rendered graphics with verified image references in the reading.
func ReadCrops(reading map[string]any, pdf string, glyphs PageGlyphs, diags *diagnostics.Diagnostics) (_ Crops, err error) {
	defer stagefail.Recover(&err)
	files, pictures := CropRendered(reading, pdf, glyphs, diags)
	return Crops{Files: files, Pictures: pictures}, nil
}

// AddPictureText replaces outlined labels in the document's cropped pictures when possible,
// then carries citations TeX set inside such a picture (an Inkscape pdf_tex label) into the
// picture's display SVGs as <a> elements, read from the ordinary PDF's annotations (pdf; ""
// means the caller already declared the PDF unreadable). Unplaceable links degrade to a
// warning diagnostic; they never fail the conversion.
func AddPictureText(root string, document map[string]any, crops map[string][]byte, pictures map[string][]DrawnPicture, pdf string, diags *diagnostics.Diagnostics) (err error) {
	defer stagefail.Recover(&err)
	recordPrintedCuts(document, crops, pictures)
	TextPictures(root, document, crops, diags)
	addPictureLinks(pdf, document, crops, pictures, diags)
	return nil
}
