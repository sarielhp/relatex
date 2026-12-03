// Package media is the Go port of Relatex::MediaPlacement and the graphics evidence that
// binds retained image slots to native resources (GraphicEvidence, GraphicEvidenceV2).
package media

import (
	"math"

	"github.com/sarielhp/relatex/internal/geometry"
)

// TransformOp is one typed graphicx transformation operation (rotate or scale).
type TransformOp struct {
	Kind   string
	Cos    float64
	Sin    float64
	X      float64
	Y      float64
	Width  float64
	Height float64
	Depth  float64
}

// PlacementInput is the typed input to ComputePlacement.
type PlacementInput struct {
	NaturalWidth  float64
	NaturalHeight float64
	Width         float64
	Height        float64
	Viewport      []float64
	Operations    []TransformOp
}

// PlacementOutput is the typed geometry computed by ComputePlacement.
type PlacementOutput struct {
	NaturalWidth  float64
	NaturalHeight float64
	Viewport      []float64
	Matrix        []any
	WidthSP       int64
	HeightSP      int64
	DepthSP       int64
}

type placement struct {
	matrix        []any
	width, height float64
	depth         float64
	naturalWidth  float64
	naturalHeight float64
	viewport      []float64
}

// ComputePlacement computes the final media placement geometry from typed inputs.
func ComputePlacement(in PlacementInput) (PlacementOutput, error) {
	p := &placement{
		width:         geometry.SPToBP(in.Width),
		height:        geometry.SPToBP(in.Height),
		naturalWidth:  geometry.SPToBP(in.NaturalWidth),
		naturalHeight: geometry.SPToBP(in.NaturalHeight),
	}
	if err := p.establishViewport(in.Viewport); err != nil {
		return PlacementOutput{}, err
	}
	for _, op := range in.Operations {
		if err := p.transform(op); err != nil {
			return PlacementOutput{}, err
		}
	}
	return PlacementOutput{
		NaturalWidth:  p.naturalWidth,
		NaturalHeight: p.naturalHeight,
		Viewport:      p.viewport,
		Matrix:        p.matrix,
		WidthSP:       geometry.BPToSP(p.width),
		HeightSP:      geometry.BPToSP(p.height + p.depth),
		DepthSP:       geometry.BPToSP(p.depth),
	}, nil
}

func (p *placement) establishViewport(box []float64) error {
	llx, lly, urx, ury := box[0], box[1], box[2], box[3]
	p.viewport = []float64{llx, p.naturalHeight - ury, urx, p.naturalHeight - lly}
	width := urx - llx
	height := ury - lly
	if !(width > 0) || !(height > 0) {
		return mediaError("Empty graphic viewport")
	}
	sx := p.width / width
	sy := p.height / height
	p.matrix = []any{sx, int64(0), int64(0), sy, -llx * sx, -p.viewport[1] * sy}
	return nil
}

func (p *placement) transform(op TransformOp) error {
	var matrix []any
	switch op.Kind {
	case "rotate":
		if math.Abs(float64(op.Cos*op.Cos)+float64(op.Sin*op.Sin)-1) >= 0.001 {
			return mediaError("Invalid native rotation")
		}
		matrix = []any{op.Cos, -op.Sin, op.Sin, op.Cos, int64(0), int64(0)}
	case "scale":
		matrix = []any{op.X, int64(0), int64(0), op.Y, int64(0), int64(0)}
	default:
		return mediaError("Unknown native graphic transformation")
	}
	own := geometry.Numbers(matrix, 6)
	bounds := geometry.TransformedBox(own, []float64{0, 0, p.width, p.height + p.depth})
	moved := geometry.Compose([]float64{1, 0, 0, 1, -bounds[0], -bounds[1]}, own)
	p.matrix = geometry.Floats(geometry.Compose(moved, geometry.Numbers(p.matrix, 6)))
	p.width = bounds[2] - bounds[0]
	total := bounds[3] - bounds[1]
	if op.Kind == "rotate" {
		p.depth = geometry.SPToBP(op.Depth)
	} else {
		p.depth = p.scaledDepth(op.Y)
	}
	p.height = total - p.depth
	if op.Kind != "rotate" {
		return nil
	}
	p.width = geometry.SPToBP(op.Width)
	p.height = geometry.SPToBP(op.Height)
	return nil
}

func (p *placement) scaledDepth(factor float64) float64 {
	if factor < 0 {
		return p.height * -factor
	}
	return p.depth * factor
}
