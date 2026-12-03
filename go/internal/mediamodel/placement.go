// Package mediamodel is the document model's media (decision 102): the media-1 asset descriptor
// document.json holds for an image (MediaAsset: its original and per-target representations,
// each verified against its bytes), the legacy PNG descriptor (PNGImage), the SVG safety check
// (PDFLayout.validate_svg!), the placement of an asset on the page (MediaPlacement) and the file
// extension of each media type. The core (assets, media) builds them; every reader of the model
// reads them here.
package mediamodel

import (
	"math"
	"slices"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/geometry"
)

// Extensions is MediaAsset::EXTENSIONS: the media types an export can carry.
var Extensions = map[string]string{"image/png": "png", "image/jpeg": "jpg", "application/pdf": "pdf", "image/svg+xml": "svg"}

// PlacementVersion is MediaPlacement::VERSION.
const PlacementVersion = "media-placement-1"

var placementFields = []string{"schema_version", "page", "pagebox", "source_box_bp", "viewport_bp", "clip", "matrix",
	"width_sp", "height_sp", "depth_sp", "operations", "id"}

var operationFields = map[string][]string{
	"rotate": {"kind", "cos", "sin", "origin_x", "origin_y", "width", "height", "depth", "input_width", "input_height", "input_depth"},
	"scale":  {"kind", "x", "y", "input_width", "input_height", "input_depth"},
}

// Operation is one native media transform operation in a Placement.
type Operation struct {
	Kind   string
	Fields map[string]float64
}

// Placement is the typed representation of a media-placement-1 record.
type Placement struct {
	SchemaVersion string
	Page          int64
	PageBox       string
	SourceBoxBP   []float64
	ViewportBP    []float64
	Clip          bool
	Matrix        []float64
	WidthSP       int64
	HeightSP      int64
	DepthSP       int64
	DepthNonZero  bool
	Operations    []Operation
	ID            string
}

// ValidatePlacementTyped validates a typed Placement's version, geometry, bounds and operations.
func ValidatePlacementTyped(p Placement) {
	if p.SchemaVersion != PlacementVersion {
		fail("Unknown media placement version")
	}
	if p.Page <= 0 {
		fail("Invalid selected PDF page")
	}
	if !slices.Contains([]string{"mediabox", "cropbox", "bleedbox", "trimbox", "artbox"}, p.PageBox) {
		fail("Unknown PDF page box")
	}
	geometry.Inverse(geometry.Numbers(floatSliceAny(p.Matrix), 6))
	geometry.Box(floatSliceAny(p.SourceBoxBP))
	geometry.Box(floatSliceAny(p.ViewportBP))
	if p.WidthSP < 1 || p.WidthSP > 1_073_741_823 || p.HeightSP < 1 || p.HeightSP > 1_073_741_823 {
		fail("Invalid media canvas dimensions")
	}
	validateTypedOperations(p.Operations)
}

func validateTypedOperations(operations []Operation) {
	if len(operations) > 32 {
		fail("Excessive or invalid media operations")
	}
	for _, operation := range operations {
		fields, known := operationFields[operation.Kind]
		if !known {
			fail("Unknown media operation")
		}
		if len(operation.Fields) != len(fields)-1 {
			fail("Unexpected native media operation fields")
		}
		for _, key := range fields[1:] {
			number, ok := operation.Fields[key]
			if !ok {
				fail("Unexpected native media operation fields")
			}
			if math.IsInf(number, 0) || math.IsNaN(number) || math.Abs(number) > 1_073_741_823 {
				fail("Invalid native media operation coordinate")
			}
		}
	}
}

func placementsEqual(a, b Placement) bool {
	if a.SchemaVersion != b.SchemaVersion || a.Page != b.Page || a.PageBox != b.PageBox ||
		a.Clip != b.Clip || a.WidthSP != b.WidthSP || a.HeightSP != b.HeightSP ||
		a.DepthSP != b.DepthSP || a.ID != b.ID ||
		!slices.Equal(a.SourceBoxBP, b.SourceBoxBP) ||
		!slices.Equal(a.ViewportBP, b.ViewportBP) ||
		!slices.Equal(a.Matrix, b.Matrix) ||
		len(a.Operations) != len(b.Operations) {
		return false
	}
	for i := range a.Operations {
		if a.Operations[i].Kind != b.Operations[i].Kind || len(a.Operations[i].Fields) != len(b.Operations[i].Fields) {
			return false
		}
		for k, v := range a.Operations[i].Fields {
			if other, ok := b.Operations[i].Fields[k]; !ok || other != v {
				return false
			}
		}
	}
	return true
}

func floatSliceAny(values []float64) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

func digest(value any) string {
	text, err := canonjson.Digest(value)
	if err != nil {
		fail("%v", err)
	}
	return text
}
