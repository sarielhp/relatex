package pdffonts

import (
	"os"
	"path/filepath"
	"testing"
)

// A collection value the installed original's outline match contradicts is not written: the font only
// claims the collection (GB1 CID 1 is a space and 3 a quote, the original draws "A" and a space there).
func TestCollectionValueContradictedByTheOriginalIsDropped(t *testing.T) {
	store, fixer := figureFixture("Fake")
	store.objects["2 0 R"].(map[string]any)["/CIDSystemInfo"] = map[string]any{"/Registry": "(Adobe)", "/Ordering": "(GB1)"}
	fixer.Locator = fakeFonts{"Fake", installedOriginal()}
	fixer.Fix("1 0 R", Use{Codes: map[int]bool{1: true, 3: true}})
	got := toUnicodeOf(store)
	if got[1] != replacement || got[3] != replacement {
		t.Errorf("values %v", got)
	}
}

// A figure's weight-less family name finds the one installed face the foundry's alias names.
func TestOriginalAliasFindsTheInstalledFace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Fake.ttf")
	if err := os.WriteFile(path, installedOriginal(), 0o644); err != nil {
		t.Fatal(err)
	}
	originalAliases["fakestd"] = "FakeStd-Light"
	defer delete(originalAliases, "fakestd")
	locator := &fontconfig{listed: true, entries: []fcEntry{{file: path, postscript: "FakeStd-Light", families: []string{"Fake Std"}, styles: []string{"L", "Regular"}}}}
	if found := locator.Locate("FakeStd"); found == nil || found.File != path {
		t.Fatalf("alias not found: %+v", found)
	}
	if locator.Locate("OtherStd") != nil {
		t.Fatal("a name without alias found a font")
	}
}

// A figure font of an Adobe collection read through Identity-H is identified by the collection's public
// CID -> Unicode map: no installed font, nothing left U+FFFD and nothing alerted.
func TestCollectionFontIsIdentifiedByItsCIDMap(t *testing.T) {
	store, fixer := figureFixture("AdobeSongStd-Light")
	store.objects["2 0 R"].(map[string]any)["/CIDSystemInfo"] = map[string]any{"/Registry": "(Adobe)", "/Ordering": "(GB1)", "/Supplement": 5}
	if !fixer.Fix("1 0 R", Use{Codes: map[int]bool{1: true, 3: true, 34: true, 4000: true}}) {
		t.Fatal("no map written")
	}
	got := toUnicodeOf(store)
	// GB1 CIDs 1..95 are the ASCII row (CID 1 the space, CID 34 "A"); CID 4000 is a Han character.
	if got[1] != "0020" || got[34] != "0041" || got[4000] == replacement || got[4000] == "" {
		t.Errorf("collection values %v", got)
	}
	if len(fixer.Report.Unidentified) != 0 || len(fixer.Report.Alerts()) != 0 {
		t.Errorf("unidentified %+v", fixer.Report.Unidentified)
	}
}

// A font of another registry, or read through another CMap (its codes are not CIDs), gets no collection map.
func TestCollectionMapNeedsAdobeRegistryAndIdentityEncoding(t *testing.T) {
	if collectionUnicode("(Adobe)", "(Identity)") != nil || collectionUnicode("(Other)", "(GB1)") != nil {
		t.Error("collection map for a foreign collection")
	}
	store, fixer := figureFixture("AdobeSongStd-Light")
	store.objects["1 0 R"].(map[string]any)["/Encoding"] = "/GBpc-EUC-H"
	store.objects["2 0 R"].(map[string]any)["/CIDSystemInfo"] = map[string]any{"/Registry": "(Adobe)", "/Ordering": "(GB1)"}
	if fixer.collectionOf(store.objects["1 0 R"].(map[string]any), store.objects["2 0 R"].(map[string]any)) != nil {
		t.Error("collection map for a font read through GBpc-EUC-H")
	}
}
