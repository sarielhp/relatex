package media

import (
	"regexp"

	"github.com/sarielhp/relatex/internal/mediamodel"
)

type mediaError string

func (e mediaError) Error() string { return string(e) }

const pixelLimit = 268_435_456 // PNGImage::PIXEL_LIMIT

var sha256Pattern = regexp.MustCompile(`\A[0-9a-f]{64}\z`)

var legacyFields = map[string][]string{
	"graphic_source": {"seq", "kind", "code", "source", "filename", "sha256", "bytes", "pixel_width", "pixel_height",
		"resource", "index", "natural_width", "natural_height", "natural_depth"},
	"graphic_use": {"seq", "kind", "code", "source", "use", "resource", "width", "height"},
}

var mediaFields = map[string][]string{
	"graphic_source": {"seq", "kind", "code", "source", "filename", "sha256", "bytes", "mime_type", "resource", "index",
		"natural_width", "natural_height", "natural_depth", "page", "pagebox"},
	"graphic_use":       {"seq", "kind", "code", "source", "use", "resource", "width", "height", "clip", "viewport"},
	"graphic_placement": {"seq", "kind", "code", "source", "use", "transforms"},
}

// LegacySourceSpec is the typed validated fields of a graphics-0.1 graphic_source record.
type LegacySourceSpec struct {
	Filename      any
	SHA256        string
	IsStringSHA   bool
	Bytes         int64
	PixelWidth    int64
	PixelHeight   int64
	NaturalDepth0 bool
	AllPositive   bool
}

// ValidateLegacySource validates PNG geometry, digest, and safe source path.
func ValidateLegacySource(spec LegacySourceSpec) error {
	if !spec.AllPositive || !spec.NaturalDepth0 || spec.Bytes < 33 || spec.Bytes > 67_108_864 ||
		spec.PixelWidth*spec.PixelHeight > pixelLimit || !spec.IsStringSHA || !sha256Pattern.MatchString(spec.SHA256) {
		return mediaError("Invalid PNG source geometry or digest")
	}
	if !mediamodel.SafeSourcePath(spec.Filename) {
		return mediaError("Unsafe graphic source path")
	}
	return nil
}

// SourceSpec is the typed validated fields of a graphics-0.2 graphic_source record.
type SourceSpec struct {
	Filename      any
	SHA256        string
	IsStringSHA   bool
	MimeType      string
	Bytes         int64
	NaturalDepth0 bool
	AllPositive   bool
}

// ValidateMediaSource validates media source path, geometry, digest, and MIME type.
func ValidateMediaSource(spec SourceSpec) error {
	if !mediamodel.SafeSourcePath(spec.Filename) {
		return mediaError("Unsafe media source path")
	}
	_, known := mediamodel.Extensions[spec.MimeType]
	if !spec.AllPositive || !spec.NaturalDepth0 || spec.Bytes > 67_108_864 ||
		!spec.IsStringSHA || !sha256Pattern.MatchString(spec.SHA256) || !known {
		return mediaError("Invalid media source geometry or identity")
	}
	return nil
}
