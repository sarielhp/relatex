package figures

import (
	"bytes"
	"testing"

	"github.com/sarielhp/relatex/internal/mediamodel"
)

func TestIdentityAndDisplayedMediaMatchMapHelpers(t *testing.T) {
	pngBytes := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15c\x89\x00\x00\x00\nIDATx\x9cc\x00\x01\x00\x00\x05\x00\x01\r\n-\xb4\x00\x00\x00\x00IEND\xaeB`\x82")
	original := mediamodel.Encoded(pngBytes, "image/png")
	sha := original["sha256"].(string)
	asset := map[string]any{
		"schema_version":  mediamodel.MediaVersion,
		"sha256":          sha,
		"metadata":        map[string]any{},
		"representations": map[string]any{"original": original},
	}
	inv := &mediamodel.Inventory{Status: "source_verified", Items: map[string]map[string]any{sha: asset}}
	doc := map[string]any{"assets": inv.Map()}
	span := map[string]any{"asset": sha}

	gotID, gotExt := IdentityMedia(inv, sha, nil)
	wantID, wantExt := Identity(doc, span)
	if gotID != wantID || gotExt != wantExt {
		t.Fatalf("IdentityMedia = (%q, %q), want (%q, %q)", gotID, gotExt, wantID, wantExt)
	}
	gotBytes, gotMIME := DisplayedMedia(inv, sha, nil)
	wantBytes, wantMIME := Displayed(doc, span)
	if !bytes.Equal(gotBytes, wantBytes) || gotMIME != wantMIME {
		t.Fatalf("DisplayedMedia = (%d bytes, %q), want (%d bytes, %q)", len(gotBytes), gotMIME, len(wantBytes), wantMIME)
	}
}
