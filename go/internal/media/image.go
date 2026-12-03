package media

import "github.com/sarielhp/relatex/internal/stagefail"

// ImageItem carries a retained image's resource identity and native geometry.
type ImageItem struct {
	use, resource, index, form    any
	width, height, depth          any
	hasUse, hasResource, hasIndex bool
	hasWidth, hasHeight, hasDepth bool
	hasForm, hasReference         bool
}

// DecodeImageItem reads the image fields of a collector flow item.
func DecodeImageItem(raw map[string]any) ImageItem {
	var item ImageItem
	item.use, item.hasUse = raw["use"]
	item.resource, item.hasResource = raw["resource"]
	item.index, item.hasIndex = raw["index"]
	item.form, item.hasForm = raw["form"]
	item.width, item.hasWidth = raw["width"]
	item.height, item.hasHeight = raw["height"]
	item.depth, item.hasDepth = raw["depth"]
	_, item.hasReference = raw["reference"]
	return item
}

func hasField(raw map[string]any, field string) bool {
	_, present := raw[field]
	return present
}

func imageField(value any, present bool, name string) any {
	if !present {
		stagefail.LookupFail(name)
	}
	return value
}

// ImageSpan is the image and geometry published for a retained image item.
type ImageSpan struct {
	ID                                            string
	Use, Filename, SHA256, Bytes, MIMEType        any
	HasFilename, HasSHA256, HasBytes, HasMIMEType bool
	PixelWidth, PixelHeight                       any
	WidthSP, HeightSP, DepthSP                    any
	// Placement is the validated, versioned media placement payload.
	Placement map[string]any
}

// Record encodes the retained image span.
func (s *ImageSpan) Record() map[string]any {
	out := map[string]any{"type": "image", "id": s.ID, "graphic_use": s.Use, "width_sp": s.WidthSP, "height_sp": s.HeightSP}
	if s.Placement == nil {
		out["filename"], out["sha256"], out["bytes"] = s.Filename, s.SHA256, s.Bytes
		out["pixel_width"], out["pixel_height"] = s.PixelWidth, s.PixelHeight
		return out
	}
	out["placement"], out["depth_sp"] = s.Placement, s.DepthSP
	if s.HasFilename {
		out["filename"] = s.Filename
	}
	if s.HasSHA256 {
		out["sha256"] = s.SHA256
	}
	if s.HasBytes {
		out["bytes"] = s.Bytes
	}
	if s.HasMIMEType {
		out["mime_type"] = s.MIMEType
	}
	return out
}
