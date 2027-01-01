package media

import (
	"fmt"
	"maps"
	"slices"
)

var resolvedFeatures = []string{"tikz", "xy", "picture", "pgf-clip", "pictex"}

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
	places   map[pictureKey][][]int64 // where the page has the picture several times
	rendered map[pictureKey]int       // how many of its places were given out
	resolved map[any]bool             // the pictures given out somewhere
	count    int
	follows  map[any][]any
	drawing  map[pictureKey]any // a labels picture's drawing
	labels   map[pictureKey]any // a drawing's labels picture
}

// NewRenderedTyped constructs Rendered from typed PositionRecords.
func NewRenderedTyped(positions []PositionRecord) *Rendered {
	r := &Rendered{boxes: map[pictureKey][]int64{}, places: map[pictureKey][][]int64{}, rendered: map[pictureKey]int{}, resolved: map[any]bool{}}
	for _, pos := range positions {
		name := pictureKey{pos.Context, pos.Page}
		r.places[name] = append(r.places[name], positionBoxTyped(pos))
		r.boxes[name] = union(r.boxes[name], positionBoxTyped(pos))
	}
	maps.DeleteFunc(r.places, func(_ pictureKey, places [][]int64) bool { return !repeated(places) })
	return r
}

// repeated tells whether the boxes of a picture on one page are the same picture several times, a saved box printed again (\usebox): all of
// one size, none over another. Those of a picture that TeX printed in parts are of different sizes or overlap.
func repeated(places [][]int64) bool {
	for index, place := range places {
		for _, other := range places[:index] {
			apart := place[0] >= other[2] || other[0] >= place[2] || place[1] >= other[3] || other[1] >= place[3]
			if !apart || place[2]-place[0] != other[2]-other[0] || place[3]-place[1] != other[3]-other[1] {
				return false
			}
		}
	}
	return len(places) > 1
}

// left tells whether a place of the picture on the page was not given out yet.
func (r *Rendered) left(name pictureKey) bool {
	return r.rendered[name] < max(len(r.places[name]), 1)
}

// SpanTyped returns the typed RenderedSpan for a picture on a page: one for all its boxes there, or one for each place it is printed at.
func (r *Rendered) SpanTyped(context, page, depth any) (span *RenderedSpan, inside bool) {
	name := pictureKey{context, page}
	region, ok := r.boxes[name]
	if !ok {
		return nil, r.resolved[context]
	}
	if !r.left(name) {
		return nil, true
	}
	if places := r.places[name]; places != nil {
		region = places[r.rendered[name]]
	}
	r.rendered[name]++
	r.resolved[context] = true
	if r.underLabels(context, page) {
		return nil, true
	}
	if labels, ok := r.labels[pictureKey{context, page}]; ok {
		region = union(region, r.boxes[pictureKey{labels, page}])
	}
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
	name := pictureKey{context, page}
	_, ok := r.boxes[name]
	return ok && r.left(name) && !r.underLabels(context, page)
}

// ResolvedTyped reports whether an unsupported_graphic_source diagnostic is resolved by a rendered picture.
func (r *Rendered) ResolvedTyped(code, feature string, context any) bool {
	if code != "unsupported_graphic_source" || !slices.Contains(resolvedFeatures, feature) {
		return false
	}
	return r.resolved[context]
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
