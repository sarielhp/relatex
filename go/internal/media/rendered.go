package media

import (
	"fmt"
	"slices"
)

var resolvedFeatures = []string{"tikz", "xy", "picture", "pgf-clip"}

type pictureKey struct {
	context any
	page    any
}

// PositionRecord is one typed graphic_position collector record.
type PositionRecord struct {
	Context  any
	Page     any
	Box      string
	XSP      int64
	YSP      int64
	WidthSP  int64
	HeightSP int64
	DepthSP  int64
}

// RenderedSpan is the typed span produced for a rendered picture.
type RenderedSpan struct {
	ID       string
	Graphic  any
	Page     any
	RegionSP [4]int64
	DepthSP  any
}

// Rendered is RenderedGraphicEvidence: a graphic without an inspectable source (a TikZ
// picture) is read as the region of the reference PDF that TeX shipped for it.
type Rendered struct {
	boxes    map[pictureKey][]int64
	rendered map[any]any
	count    int
}

// NewRenderedTyped constructs Rendered from typed PositionRecords.
func NewRenderedTyped(positions []PositionRecord) *Rendered {
	r := &Rendered{boxes: map[pictureKey][]int64{}, rendered: map[any]any{}}
	for _, pos := range positions {
		name := pictureKey{pos.Context, pos.Page}
		r.boxes[name] = union(r.boxes[name], positionBoxTyped(pos))
	}
	return r
}

// SpanTyped returns the typed RenderedSpan for the first retained box of a picture.
func (r *Rendered) SpanTyped(context, page, depth any) (span *RenderedSpan, inside bool) {
	if _, ok := r.rendered[context]; ok {
		return nil, true
	}
	region, ok := r.boxes[pictureKey{context, page}]
	if !ok {
		return nil, false
	}
	r.rendered[context] = page
	r.count++
	return &RenderedSpan{
		ID:       fmt.Sprintf("r%d", r.count),
		Graphic:  context,
		Page:     page,
		RegionSP: [4]int64{region[0], region[1], region[2], region[3]},
		DepthSP:  depth,
	}, false
}

// PendingTyped reports whether SpanTyped would render the picture with graphic context on page.
func (r *Rendered) PendingTyped(context, page any) bool {
	if _, ok := r.rendered[context]; ok {
		return false
	}
	_, ok := r.boxes[pictureKey{context, page}]
	return ok
}

// ResolvedTyped reports whether an unsupported_graphic_source diagnostic is resolved by a rendered picture.
func (r *Rendered) ResolvedTyped(code, feature string, context any) bool {
	if code != "unsupported_graphic_source" || !slices.Contains(resolvedFeatures, feature) {
		return false
	}
	_, ok := r.rendered[context]
	return ok
}

func positionBoxTyped(pos PositionRecord) []int64 {
	top := pos.YSP
	if pos.Box == "hlist" {
		top = pos.YSP + pos.HeightSP
	}
	return []int64{pos.XSP, top - pos.HeightSP - pos.DepthSP, pos.XSP + pos.WidthSP, top}
}

func union(first, second []int64) []int64 {
	if first == nil {
		return second
	}
	return []int64{min(first[0], second[0]), min(first[1], second[1]), max(first[2], second[2]), max(first[3], second[3])}
}
