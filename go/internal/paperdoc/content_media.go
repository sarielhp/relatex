package paperdoc

import (
	"fmt"
	"path"
	"strings"

	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/sourcealt"
)

// describe gives an image the fields of its source description directly on the typed Span.
func describe(image *Span, description sourcealt.Description) *Span {
	prov := "source"
	if description.Macro {
		prov = "source_macro"
	}
	if description.Inferred {
		prov = Inferred
	}
	image.AltProvenance = new(prov)
	if description.Decorative {
		image.Decorative = new(true)
		return image
	}
	image.Alt = new(description.Alt)
	if description.Long != "" {
		image.LongDescription = new(description.Long)
		if description.Details != "" {
			image.DescriptionDetails = new(description.Details)
		}
	}
	return image
}

func (b *builder) buildImage(span *spanIn) *Span {
	asset, ok := b.assets.Items[span.sha256]
	if !ok {
		lookupFail(fmt.Sprintf("key not found: %q", span.sha256))
	}
	image := &Span{Type: "image", ID: new(b.uid("image", span.id)), Asset: new(span.sha256)}
	image.setSize("width_sp", span.widthSP)
	image.setSize("height_sp", span.heightSP)
	if asset["schema_version"] != mediaVersion && span.placement != nil {
		if !simplePlacementMap(span.placement) {
			fail("Legacy PNG adapter cannot erase media transforms")
		}
	} else {
		image.Placement = cloneRecord(span.placement)
		if span.hasDepth {
			image.setSize("depth_sp", span.depthSP)
		}
	}
	if span.filename != nil {
		image.Source = clonePtr(span.filename)
		place, ok := b.alternatives.OriginOf(span.graphicUse)
		if span.isRendered && !ok {
			place, ok = b.alternatives.DrawingOrigin(span.rendered)
		}
		if ok && mediamodel.SafeSourcePath(place.File) && strings.Contains(path.Base(place.File), ".") {
			image.SourceFile, image.SourceLine = new(place.File), new(place.Line)
		}
	}
	if description, ok := b.alternatives.For(span.graphicUse); ok {
		image = describe(image, description)
	} else if span.isRendered {
		if description, ok := b.alternatives.ForPicture(span.rendered); ok {
			image = describe(image, description)
		}
	}
	return image
}

// setSize sets a size field: an integer typed, any other value as it is.
func (s *Span) setSize(key string, value any) {
	number, ok := value.(int64)
	if !ok {
		keepField(&s.Extra, key, value)
		return
	}
	switch key {
	case "width_sp":
		s.WidthSP = &number
	case "height_sp":
		s.HeightSP = &number
	default:
		s.DepthSP = &number
	}
}

// EndOfProof is the name of a QED mark: the symbol span's aria-label and the alt text of an image mark.
const EndOfProof = "End of proof"

func (b *builder) buildSymbol(span *spanIn) *Span {
	symbol := &Span{Type: "symbol", Name: clonePtr(span.name)}
	if span.text != nil {
		symbol.Text = new(normalizedText(*span.text))
	}
	if span.image != nil {
		image := b.buildImage(span.image)
		image.LongDescription, image.DescriptionDetails = nil, nil
		image.Alt, image.AltProvenance = new(EndOfProof), new(Inferred)
		symbol.Image = image
	}
	return symbol
}
