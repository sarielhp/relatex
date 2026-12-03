// Package bundle is the Go port of the export stage's bundle side: DocumentBundle (the
// portable, compressed JSON envelope), BundleValidation (the cross-layer checks of a bundle's
// document, layout and source map), PDFReconstruction and LayoutHTML.
package bundle

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/zgzip"
)

// Version is the bundle schema written: bundle-1.2 keeps the layout's pages in part files beside
// the bundle (layoutparts.go, decision 087); bundle-1.1 stored the layout inside, without the glyph
// fields its page SVGs hold (layoutcodec.go); bundle-1.0 stored it whole. Both are still read.
const Version = "bundle-1.2"

// inlineVersions are the bundle schemas holding their layout inside; Read accepts them and Version.
var inlineVersions = []any{"bundle-1.0", "bundle-1.1"}

// maxBytes bounds a bundle, compressed or expanded, and each layout part file (decisions 085 and
// 087). The bundle is read whole into memory; since its layout lives in part files, it holds the
// document and the source map only (Notes on Diffy Qs, 462 pages: 61 and 77 MB).
const maxBytes = 1024 * 1024 * 1024

// expandedLimit begins the failure of a bundle beyond maxBytes expanded.
const expandedLimit = "Bundle exceeds expanded byte limit"

// Fields is DocumentBundle::FIELDS, in the order Ruby's payload holds them.
var Fields = []string{"document", "layout", "source_map", "losses", "capabilities"}

func fail(format string, args ...any) { stagefail.Fail(format, args...) }
func lookupFail(message string)       { panic(stagefail.Failure{Message: message, Lookup: true}) }
func equalValues(a, b any) bool       { return canonjson.Equal(a, b) }
func numberOf(v any) (float64, bool)  { return canonjson.AsNumber(v) }
func lookupMissing(format string, args ...any) {
	lookupFail(fmt.Sprintf(format, args...))
}

func hexSum(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func marshal(value any) []byte {
	bytes, err := canonjson.Marshal(value)
	if err != nil {
		stagefail.Fail("%v", err)
	}
	return bytes
}

// Payload is the bundle payload Ruby's write builds: document, layout, source map, losses
// and capabilities, with Ruby's defaults for the absent ones.
func Payload(payload map[string]any) map[string]any {
	return cloneObject(payloadFromRecord(payload).defaults().record())
}

// CanonicalEnvelope serializes and hashes each of the five payload parts.
func CanonicalEnvelope(payload map[string]any) []byte {
	return payloadFromRecord(payload).envelope()
}

// Write is DocumentBundle.write: the envelope, gzip-compressed when path ends in .gz, with its
// layout's part files beside it (WriteBook without chapters).
func Write(root, path string, payload map[string]any) map[string]any {
	return WriteBook(root, path, payload, nil)
}

// WriteBook is Write with the pages a book's parts and chapters begin on, where its layout is cut
// into part files (decision 087).
func WriteBook(root, path string, payload map[string]any, chapters []int64) map[string]any {
	record := payloadFromRecord(payload).defaults()
	paperdoc.Validate(record.document.required(), root)
	if _, err := os.Lstat(path); err == nil {
		stagefail.Fail("Bundle destination exists")
	}
	absolute, err := filepath.Abs(path)
	check(err)
	check(os.MkdirAll(filepath.Dir(absolute), 0o755))
	if layout, _ := record.layout.typed(); layout != nil {
		record.layout.set(storeLayout(layoutFromRecord(layout), filepath.Dir(absolute), chapters).record())
	}
	bytes := append(record.envelope(), '\n')
	if len(bytes) > maxBytes {
		stagefail.Fail("%s: %d bytes, limit %d", expandedLimit, len(bytes), maxBytes)
	}
	stored := bytes
	if strings.HasSuffix(path, ".gz") {
		stored, err = zgzip.Compress(bytes)
		check(err)
	}
	writeNew(path, stored)
	info, err := os.Stat(path)
	check(err)
	written, err := os.ReadFile(path)
	check(err)
	return storageReceipt{sha256: hexSum(written), bytes: info.Size(), expandedBytes: int64(len(bytes))}.record()
}

// systemError is an operating-system error, which Ruby raises as SystemCallError.
type systemError struct{ error }

func check(err error) {
	if err != nil {
		panic(systemError{err})
	}
}

// Read is DocumentBundle.read: the payload of a bundle, or of a bare paper document.
func Read(root, path string) map[string]any {
	defer invalidBundle()
	info, err := os.Stat(path)
	check(err)
	if info.Size() > maxBytes {
		stagefail.Fail("Bundle exceeds compressed byte limit")
	}
	bytes, err := os.ReadFile(path)
	check(err)
	if strings.HasSuffix(path, ".gz") {
		bytes, err = zgzip.Decompress(bytes, maxBytes)
		if err != nil {
			panic(bundleError{err})
		}
	}
	if len(bytes) > maxBytes {
		stagefail.Fail("Bundle exceeds expanded byte limit")
	}
	directory, err := filepath.Abs(filepath.Dir(path))
	check(err)
	return decodePayload(root, bytes, directory).record()
}

// bundleError is a JSON or zlib error, which Ruby's read rescues.
type bundleError struct{ error }

// invalidBundle is DocumentBundle.read's rescue of JSON::ParserError, Zlib::Error, KeyError
// and TypeError.
func invalidBundle() {
	recovered := recover()
	if recovered == nil {
		return
	}
	switch failure := recovered.(type) {
	case bundleError:
		panic(stagefail.Failure{Message: "Invalid document bundle: " + failure.Error()})
	case stagefail.Failure:
		if failure.Lookup {
			panic(stagefail.Failure{Message: "Invalid document bundle: " + failure.Message})
		}
	}
	panic(recovered)
}
