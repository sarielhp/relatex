package sourcefonts

import (
	"math"
	"os"
	stdpath "path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
)

// Version is SourceFonts::VERSION.
const Version = "document-fonts-1"

var (
	loaderPrefix = regexp.MustCompile(`\A[a-z]+loaded:`)
	unsafeChars  = regexp.MustCompile(`[^A-Za-z0-9_.-]`)
	texFontName  = regexp.MustCompile(`\A[A-Za-z0-9_.-]+\z`)
)

// ShipLimits holds the profile's shipping thresholds for linked font files.
type ShipLimits struct {
	MaximumBytes float64
	Collections  bool
}

// Profile is the typed form of profiles/font-families.json.
type Profile struct {
	Generic  map[string]string
	Families map[string][]string
	Ship     ShipLimits
}

// SpacingObs is one font size observation used to compute minimum interword glue.
type SpacingObs struct {
	SizeSP      float64
	Quad        float64
	Space       float64
	SpaceShrink float64
}

// WordSpacing is the narrowest observed interword glue against widest positive letter kerning.
type WordSpacing struct {
	MaximumLetterKernEm  float64
	MinimumWordSpaceEm   float64
	Source               string
	MinimumWordSpaceByEm map[string]float64
}

// LinkedFontSpec is a linked font file descriptor.
type LinkedFontSpec struct {
	Name   string
	SHA256 string
	Format string
	Bytes  int64
	Source string
}

// TeXFamilyNames returns the CSS families for an NFSS family from a typed Profile.
func TeXFamilyNames(family string, prof Profile) []string {
	best := ""
	found := false
	keys := make([]string, 0, len(prof.Families))
	for key := range prof.Families {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		if strings.HasPrefix(family, key) && (!found || len(key) > len(best)) {
			best, found = key, true
		}
	}
	if !found {
		return []string{}
	}
	return slices.Clone(prof.Families[best])
}

// ShipAllowed reports whether font meets the profile's shipping limits.
func ShipAllowed(font *Font, limits ShipLimits) bool {
	return font.Shippable() && float64(font.Size()) <= limits.MaximumBytes && (limits.Collections || !font.Collection())
}

// ComputeWordSpacing computes the typed WordSpacing from font metrics and observations; nil without valid observations.
func ComputeWordSpacing(font *Font, observations []SpacingObs) *WordSpacing {
	bySize := map[string]float64{}
	for _, obs := range observations {
		if !(obs.SizeSP > 0) || !(obs.Quad > 0) {
			continue
		}
		bound := (obs.Space - obs.SpaceShrink) / obs.SizeSP
		key := strconv.FormatInt(int64(math.Round(obs.SizeSP)), 10)
		if current, ok := bySize[key]; !ok || bound < current {
			bySize[key] = bound
		}
	}
	if len(bySize) == 0 {
		return nil
	}
	bounds := make([]float64, 0, len(bySize))
	for _, bound := range bySize {
		bounds = append(bounds, bound)
	}
	minimum := slices.Min(bounds)
	if math.IsNaN(minimum) {
		return nil
	}
	maximum := float64(font.PositivePositioningBound()) / float64(font.UnitsPerEm())
	ws := &WordSpacing{
		MaximumLetterKernEm: maximum,
		MinimumWordSpaceEm:  minimum,
		Source:              "opentype-positioning-and-observed-glue-parameters",
	}
	if slices.Max(bounds)-minimum > 0.00001 {
		ws.MinimumWordSpaceByEm = bySize
	}
	return ws
}

func makeLinkedFontSpec(path, sha, format string, size int64, slash func(string) string) LinkedFontSpec {
	slashed := slash(path)
	return LinkedFontSpec{
		Name:   sha[:16] + "-" + unsafeChars.ReplaceAllString(stdpath.Base(slashed), "_"),
		SHA256: sha,
		Format: format,
		Bytes:  size,
		Source: slashed,
	}
}

func mkdir(path string) {
	if err := os.MkdirAll(path, 0o755); err != nil {
		fail("%v", err)
	}
}

func writeJSON(path string, value any) {
	if err := canonjson.WriteFile(path, value); err != nil {
		fail("%v", err)
	}
}
