package mediamodel

import (
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/geometry"
)

func checkAssetInventoryKeys[V any](items map[string]V, imageAssets []string) []string {
	expected := map[string]bool{}
	for _, digest := range imageAssets {
		expected[digest] = true
	}
	if len(expected) != len(items) {
		fail("Paper asset inventory differs from retained images")
	}
	keys := make([]string, 0, len(items))
	for digest := range items {
		if !expected[digest] {
			fail("Paper asset inventory differs from retained images")
		}
		keys = append(keys, digest)
	}
	slices.Sort(keys)
	return keys
}

// ValidateAssetsTyped checks that items holds exactly the verified assets for imageAssets.
func ValidateAssetsTyped(status string, items map[string]Asset, imageAssets []string) {
	if len(imageAssets) == 0 && len(items) == 0 && status == "unverified" {
		return
	}
	if status != "source_verified" || items == nil {
		fail("Paper images require verified source assets")
	}
	keys := checkAssetInventoryKeys(items, imageAssets)
	for _, digest := range keys {
		asset := items[digest]
		if asset.SHA256 != digest {
			fail("Paper asset digest key mismatch")
		}
		NewMediaAssetTyped(asset)
	}
}

// SimplePlacementTyped reports whether a typed placement is a whole first page, unclipped,
// untransformed, on the baseline.
func SimplePlacementTyped(p Placement) bool {
	ValidatePlacementTyped(p)
	if len(p.Operations) > 0 || p.Clip || p.Page != 1 || p.DepthSP != 0 || p.DepthNonZero {
		return false
	}
	tolerance := geometry.SPToBP(2)
	for index, a := range p.SourceBoxBP {
		if index >= len(p.ViewportBP) {
			return true
		}
		if math.Abs(a-p.ViewportBP[index]) > tolerance {
			return false
		}
	}
	return true
}

var unsafeSourcePath = regexp.MustCompile(`[\\\x00-\x1f]`)

// SafeSourcePath is MediaAsset.safe_source_path?: a figure's source as the author included
// it, relative and inside the paper.
func SafeSourcePath(value any) bool {
	path, ok := value.(string)
	if !ok || path == "" || strings.HasPrefix(path, "/") || unsafeSourcePath.MatchString(path) {
		return false
	}
	// A doubled slash ("figures//a.pdf", as an author wrote it) names the same file; only a
	// trailing slash, "." and ".." are unsafe.
	parts := strings.Split(path, "/")
	for i, part := range parts {
		if (part == "" && i == len(parts)-1) || part == "." || part == ".." {
			return false
		}
	}
	return true
}
