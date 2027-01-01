package assets

import (
	_ "embed"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/links"
)

// orcidLogo is the ORCID iD icon as a 16 bp vector PDF, written by tools/orcid_logo from the
// logo's path data in orcidlink.sty.
//
// Credit: the ORCID iD icon is a trademark of ORCID, Inc.; ORCID's brand guidelines permit the iD icon
// beside ORCID identifiers (https://info.orcid.org/brand-guidelines/).
//
//go:embed orcid.pdf
var orcidLogo []byte

// orcidSizeBP is the logo PDF's page side.
const orcidSizeBP = 16

// applyOrcid replaces each rendered picture that is the logo of an ORCID link (the reading
// kept that link on the span) with the shared ORCID logo, at the size and baseline the
// picture had on the page; the link stays. It returns the pictures still to crop.
func applyOrcid(spans []renderedSpan, files map[string][]byte) []renderedSpan {
	crops := []renderedSpan{}
	for _, span := range spans {
		if !span.hasExternalLink {
			crops = append(crops, span)
			continue
		}
		region, depth := span.requireRegionAndDepth()
		width := region[2] - region[0]
		height := region[3] - region[1]
		placement := orcidPlacement(width, height, depth)
		span.replaceWithOrcid(hexDigest(orcidLogo), int64(len(orcidLogo)), placement)
		files[links.OrcidSource] = orcidLogo
	}
	return crops
}

// orcidPlacement shows the whole logo page at the picture's size; the logo is square, so the
// larger side of the picture's box (height counting the depth) sets it, centred on that box.
func orcidPlacement(width, height, depth int64) map[string]any {
	side := max(width, height, 1)
	scale := geometry.SPToBP(float64(side)) / orcidSizeBP
	return makePlacement(orcidSizeBP, orcidSizeBP, side, side, depth+(side-height)/2, []any{scale, 0.0, 0.0, scale, 0.0, 0.0})
}
