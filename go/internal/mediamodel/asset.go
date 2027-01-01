package mediamodel

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/sarielhp/relatex/internal/command"
)

// MediaVersion is MediaAsset::VERSION.
const MediaVersion = "media-1"

// Representation is one encoded representation of a media asset.
type Representation struct {
	MIMEType     string
	SHA256       string
	Bytes        int64
	DataURI      string
	Placement    string
	HasPlacement bool
}

// PrintedCut is the asset metadata's name for the SHA-256 of a drawn picture's cut of the page as printed, where the
// text around the picture was taken out of the original.
const PrintedCut = "printed_sha256"

// Asset is the typed representation of a media-1 asset descriptor.
type Asset struct {
	SchemaVersion   string
	SHA256          string
	Metadata        map[string]any
	Placements      map[string]Placement
	Representations map[string]Representation
	raw             map[string]any
}

// MediaAsset is MediaAsset: portable original bytes and explicit target derivatives share
// one identity. A placement belongs to the document; it is never the identity of its source.
type MediaAsset struct {
	Data  map[string]any
	Typed *Asset
}

var (
	verifiedMedia     = map[[sha256.Size]byte]bool{} // by the digest of what was checked, not by the data itself
	verifiedMediaLock sync.Mutex
)

// NewMediaAssetTyped validates and wraps a typed media-1 Asset.
func NewMediaAssetTyped(asset Asset) *MediaAsset {
	copyAsset := asset
	copyAsset.validate()
	return &MediaAsset{Typed: &copyAsset}
}

// EncodedTyped builds a typed Representation from raw bytes and MIME type.
func EncodedTyped(data []byte, mime string) Representation {
	if _, ok := Extensions[mime]; !ok {
		fail("Unknown media type")
	}
	return Representation{
		MIMEType: mime,
		SHA256:   hexDigest(data),
		Bytes:    int64(len(data)),
		DataURI:  "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data),
	}
}

// RepresentationTyped returns the asset's representation for format and optional placement.
func (a *MediaAsset) RepresentationTyped(format string, placement *Placement) Representation {
	return a.Typed.representation(format, placement)
}

func (a *Asset) representation(format string, placement *Placement) Representation {
	if placement != nil {
		ValidatePlacementTyped(*placement)
		retained, ok := a.Placements[placement.ID]
		if !ok {
			lookupFail(fmt.Sprintf("key not found: %q", placement.ID))
		}
		if !placementsEqual(retained, *placement) {
			fail("Media placement differs from its derivative")
		}
		if item, found := a.Representations[format+":"+placement.ID]; found {
			return item
		}
		item, ok := a.Representations["display:"+placement.ID]
		if !ok {
			lookupFail(fmt.Sprintf("key not found: %q", "display:"+placement.ID))
		}
		return item
	}
	if item, ok := a.Representations[format]; ok {
		return item
	}
	original, ok := a.Representations["original"]
	if !ok {
		lookupFail(`key not found: "original"`)
	}
	if format != "original" && original.MIMEType == "application/pdf" {
		fail("Media %s has no %s representation", a.SHA256, format)
	}
	return original
}

// BytesTyped returns the verified bytes of a typed representation.
func (a *MediaAsset) BytesTyped(item Representation) []byte { return decodeMedia(item) }

// MaterializeTyped writes the asset's representation to directory under name (or content name).
func (a *MediaAsset) MaterializeTyped(directory, format string, placement *Placement, name string) string {
	return materializeRepresentation(directory, a.RepresentationTyped(format, placement), name)
}

func materializeRepresentation(directory string, item Representation, name string) string {
	data := decodeMedia(item)
	if name == "" {
		name = item.SHA256 + "." + Extensions[item.MIMEType]
	}
	path := filepath.Join(directory, name)
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			fail("Materialized media path is not an owned file")
		}
		if command.FileDigest(path) != item.SHA256 {
			fail("Materialized media differs from requested content")
		}
		return name
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		fail("%v", err)
	}
	return name
}

func (a *Asset) validate() {
	if a.SchemaVersion != MediaVersion {
		fail("Unknown media schema")
	}
	if len(a.Representations) == 0 {
		fail("Media has no representations")
	}
	original, ok := a.Representations["original"]
	if !ok {
		lookupFail(`key not found: "original"`)
	}
	if a.SHA256 != original.SHA256 {
		fail("Media source identity differs from original representation")
	}
	for _, item := range a.Representations {
		verifyMedia(item)
	}
	for id, placement := range a.Placements {
		ValidatePlacementTyped(placement)
		if placement.ID != id {
			fail("Media placement inventory differs")
		}
		for _, format := range []string{"html", "markdown", "typst"} {
			rep := a.representation(format, &placement)
			if !rep.HasPlacement {
				lookupFail(`key not found: "placement"`)
			}
			if rep.Placement != id {
				fail("Media representation belongs to another placement")
			}
		}
	}
}

// verifyMedia decodes and checks each exact representation once per process.
func verifyMedia(item Representation) {
	key := sha256.Sum256(fmt.Appendf(nil, "%s\x00%s\x00%d\x00%s", item.MIMEType, item.SHA256, item.Bytes, item.DataURI))
	verifiedMediaLock.Lock()
	seen := verifiedMedia[key]
	verifiedMediaLock.Unlock()
	if seen {
		return
	}
	decodeMedia(item)
	verifiedMediaLock.Lock()
	verifiedMedia[key] = true
	verifiedMediaLock.Unlock()
}

func decodeMedia(item Representation) []byte {
	if _, ok := Extensions[item.MIMEType]; !ok {
		fail("Unknown media representation type")
	}
	prefix := "data:" + item.MIMEType + ";base64,"
	if !strings.HasPrefix(item.DataURI, prefix) {
		fail("Media MIME and data URI differ")
	}
	if item.Bytes < 1 || item.Bytes > MaxBytes {
		fail("Media representation exceeds limit")
	}
	data, err := strictDecode(item.DataURI[len(prefix):])
	if err != nil {
		fail("Invalid embedded media encoding: %s", err.Error())
	}
	if int64(len(data)) != item.Bytes || hexDigest(data) != item.SHA256 {
		fail("Embedded media bytes differ from identity")
	}
	if item.MIMEType == "image/svg+xml" {
		ValidateSVG(data)
	}
	return data
}

// DataURIBytes is the strictly decoded data of a base64 data URI (what follows its comma).
func DataURIBytes(uri string) []byte {
	_, data, _ := strings.Cut(uri, ",")
	decoded, err := strictDecode(data)
	if err != nil {
		fail("Invalid embedded media encoding: %s", err.Error())
	}
	return decoded
}
