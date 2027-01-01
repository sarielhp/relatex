package figdesc

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

// The entry of a whole figure can be that of any of its pictures. A review names the figure after it, so that an edit replaces its text; of two
// such entries, which earlier reviews have left, the one for the pictures as they are now counts.
func TestAWholeFigureHasOneDescription(t *testing.T) {
	listed := wall(nineKeys()...)
	sidecar, err := Parse("[figs.f]\nalt = \"Old pair.\"\ncovers = \"figure\"\n")
	if err != nil {
		t.Fatal(err)
	}
	figures := sidecar.NameWholes(withWholes(listed))
	if len(figures) != 2 || figures[0].Key != "f" || figures[1].Key != "a" {
		t.Fatalf("named %s and %s", figures[0].Key, figures[1].Key)
	}
	identity := figures[0].Identity()
	outcome, err := sidecar.Import([]Decision{{Key: "f", SHA256: identity, Alt: "New pair.", Shown: "Old pair."}}, "2026-12-30")
	if err != nil || len(outcome.Edited) != 1 || len(sidecar.Entries) != 1 {
		t.Fatalf("%+v %v, %d entries", outcome, err, len(sidecar.Entries))
	}
	if _, alts := ComputeApplications(listed, sidecar); alts["i0"].Alt != "New pair." {
		t.Errorf("published %q", alts["i0"].Alt)
	}
	two := &Sidecar{Entries: map[string]*Entry{
		"b": {Key: "b", Alt: "New pair.", Provenance: Author, Covers: true, SHA256: identity},
		"f": {Key: "f", Alt: "Old pair.", Provenance: Author, Covers: true}}}
	if _, alts := ComputeApplications(listed, two); alts["i0"].Alt != "New pair." {
		t.Errorf("of two descriptions %q was published", alts["i0"].Alt)
	}
}

// A whole figure can be reviewed when each of its pictures is there.
func TestAWholeFigureIsThereWithAllItsPictures(t *testing.T) {
	product := t.TempDir()
	if err := os.Mkdir(filepath.Join(product, "figs"), 0o755); err != nil {
		t.Fatal(err)
	}
	listed := wall(nineKeys()...)
	for _, figure := range listed {
		sum := sha256.Sum256([]byte(figure.Key))
		figure.DisplaySHA256 = hex.EncodeToString(sum[:])
		if err := os.WriteFile(filepath.Join(product, figure.File), []byte(figure.Key), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	whole := withWholes(listed)[0]
	if _, ok := whole.VerifiedDisplay(product); !ok {
		t.Error("all pictures are there")
	}
	if err := os.Remove(filepath.Join(product, "figs", "g.png")); err != nil {
		t.Fatal(err)
	}
	if _, ok := whole.VerifiedDisplay(product); ok {
		t.Error("a picture is missing")
	}
}
