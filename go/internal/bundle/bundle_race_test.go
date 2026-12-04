package bundle

import (
	"bytes"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/zgzip"
)

// envelopeBytes is a valid bundle envelope for a document-only payload.
func envelopeBytes(t *testing.T) []byte {
	t.Helper()
	return append(wireEnvelope(t, Version, Payload(object{"document": bundleDocument(t)})), '\n')
}

func TestReadRejectsMalformedBundles(t *testing.T) {
	valid := envelopeBytes(t)
	compressed, err := zgzip.Compress(valid)
	if err != nil {
		t.Fatal(err)
	}
	truncated := compressed[:len(compressed)/2]
	badChecksum := bytes.Clone(compressed)
	badChecksum[len(badChecksum)-8] ^= 0xff
	missingField := Payload(object{"document": bundleDocument(t)})
	delete(missingField, "capabilities")
	escape := Payload(object{"document": bundleDocument(t), "layout": object{
		"storage": storedVersion, "page_count": int64(1),
		"parts": []any{object{"file": "../pages-0001-0001.json.gz", "first_page": int64(1), "last_page": int64(1),
			"sha256": strings.Repeat("a", 64), "bytes": int64(1), "expanded_bytes": int64(1)}},
	}})
	cases := []struct {
		name, path string
		data       []byte
		want       string
	}{
		{"not gzip", "bad.json.gz", []byte{0x1f, 0x8b, 8, 0}, "Invalid document bundle:"},
		{"truncated gzip", "truncated.json.gz", truncated, "Invalid document bundle:"},
		{"bad checksum", "checksum.json.gz", badChecksum, "Invalid document bundle:"},
		{"truncated json", "truncated.json", []byte(`{"payload":`), "Invalid document bundle: decode json:"},
		{"missing payload field", "missing.json", wireEnvelope(t, Version, missingField), "Bundle payload fields differ"},
		{"unsupported version", "version.json", []byte(`{"schema_version":"bundle-9.9","payload":{},"sha256":{}}`), "Unsupported bundle schema version"},
		{"document not object", "document.json", wireEnvelope(t, Version, Payload(object{"document": []any{}})), "expected an object"},
		{"path traversal part", "escape.json", wireEnvelope(t, Version, escape), "Layout parts do not cover the pages in order"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), test.path)
			writeFixture(t, path, test.data)
			expectBundleFailure(t, test.want, func() { Read("../../..", path) })
		})
	}
}

func TestBundleConcurrentReadAndValidate(t *testing.T) {
	payload := Payload(object{"document": bundleDocument(t)})
	want := canonical(t, payload)
	path := filepath.Join(t.TempDir(), "document.json")
	writeFixture(t, path, append(wireEnvelope(t, Version, payload), '\n'))
	var group sync.WaitGroup
	for worker := range 8 {
		group.Go(func() {
			for range 10 {
				read := Read("../../..", path)
				got, err := canonjson.Marshal(read)
				if err != nil || !bytes.Equal(got, want) {
					t.Errorf("worker %d read changed the payload: %v", worker, err)
					return
				}
				if receipt := Validate("../../..", read); receipt["status"] != "verified" {
					t.Errorf("worker %d read receipt %v", worker, receipt)
					return
				}
				if receipt := Validate("../../..", payload); receipt["nodes"] != int64(1) {
					t.Errorf("worker %d shared receipt %v", worker, receipt)
					return
				}
			}
		})
	}
	group.Wait()
}
