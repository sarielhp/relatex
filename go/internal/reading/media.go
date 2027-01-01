package reading

import "github.com/sarielhp/relatex/internal/media"

type readingMedia struct {
	graphics *media.Graphics
	rendered *media.Rendered
}

func (m *readingMedia) graphicSpan(item *media.ImageItem, owner *FlowCandidate) (*Span, error) {
	var retained media.ImageItem
	if item != nil {
		retained = *item
	}
	image, err := m.graphics.Image(retained, owner.Seq, owner.HasSeq)
	if err != nil {
		return nil, err
	}
	return &Span{Type: "image", ID: image.ID, WidthSP: image.WidthSP, HeightSP: image.HeightSP, DepthSP: image.DepthSP, GraphicImage: image}, nil
}

func (m *readingMedia) renderedPending(item *FlowItem, page any) (bool, error) {
	if !item.HasGraphic {
		return false, missingField("graphic")
	}
	return m.rendered.PendingTyped(item.Graphic, page), nil
}

func (m *readingMedia) renderedSpan(item *FlowItem, page any) (*Span, error) {
	if !item.HasGraphic {
		return nil, missingField("graphic")
	}
	picture, _ := m.rendered.SpanTyped(item.Graphic, page, item.Depth)
	if picture == nil {
		return nil, nil
	}
	if !item.HasDepth {
		return nil, missingField("depth")
	}
	return &Span{Type: "rendered_graphic", ID: picture.ID, DepthSP: picture.DepthSP, RenderedGraphic: picture,
		RegionSP: []any{picture.RegionSP[0], picture.RegionSP[1], picture.RegionSP[2], picture.RegionSP[3]}}, nil
}

func (m *readingMedia) DiagnosticResolved(d *Diagnostic) bool {
	return m.rendered.ResolvedTyped(d.Code, d.feature, d.context)
}

// Pictures are the pictures TeX drew that the export keeps as drawings; nil before the catalogs are read.
func (in *StreamInput) Pictures() *media.Rendered {
	if in.media == nil {
		return nil
	}
	return in.media.rendered
}
