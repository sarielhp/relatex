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
func ReadCrops(reading map[string]any, pdf string, diags *diagnostics.Diagnostics) (_ Crops, err error) {
	defer stagefail.Recover(&err)
	files, pictures := CropRendered(reading, pdf, diags)
	return Crops{Files: files, Pictures: pictures}, nil
}

// AddPictureText replaces outlined labels in the document's cropped pictures when possible.
func AddPictureText(root string, document map[string]any, crops map[string][]byte, diags *diagnostics.Diagnostics) (err error) {
	defer stagefail.Recover(&err)
	TextPictures(root, document, crops, diags)
	return nil
}
