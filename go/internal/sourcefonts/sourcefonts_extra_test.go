package sourcefonts

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"github.com/sarielhp/relatex/internal/fontmodel"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"unicode/utf16"
)

func be16(v int) []byte { b := make([]byte, 2); binary.BigEndian.PutUint16(b, uint16(v)); return b }
func be32(v int) []byte { b := make([]byte, 4); binary.BigEndian.PutUint32(b, uint32(v)); return b }
func cat(parts ...[]byte) []byte {
	out := []byte{}
	for _, part := range parts {
		out = append(out, part...)
	}
	return out
}
func utf16be(text string) []byte {
	out := []byte{}
	for _, unit := range utf16.Encode([]rune(text)) {
		out = append(out, be16(int(unit))...)
	}
	return out
}

type nameRec struct {
	platform, encoding, language, nameID int
	text                                 []byte
}

func nameTable(recs ...nameRec) []byte {
	out, data := cat(be16(0), be16(len(recs)), be16(6+12*len(recs))), []byte{}
	for _, rec := range recs {
		out = cat(out, be16(rec.platform), be16(rec.encoding), be16(rec.language), be16(rec.nameID), be16(len(rec.text)), be16(len(data)))
		data = append(data, rec.text...)
	}
	return append(out, data...)
}

// buildFont lays the tables out after a single sfnt directory.
func buildFont(sig string, tables map[string][]byte) []byte {
	tags := make([]string, 0, len(tables))
	for tag := range tables {
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	out, data := cat([]byte(sig), be16(len(tags)), make([]byte, 6)), []byte{}
	for _, tag := range tags {
		out = cat(out, []byte(tag), make([]byte, 4), be32(12+16*len(tags)+len(data)), be32(len(tables[tag])))
		data = append(data, tables[tag]...)
		for len(data)%4 != 0 {
			data = append(data, 0)
		}
	}
	return append(out, data...)
}
func headTable() []byte {
	out := make([]byte, 54)
	binary.BigEndian.PutUint16(out[18:], uint16(1000))
	return out
}
func os2Table(flags int) []byte {
	out := make([]byte, 16)
	binary.BigEndian.PutUint16(out[8:], uint16(flags))
	return out
}
func writeTempFont(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
func fontWith(t *testing.T, name string, tables map[string][]byte) *Font {
	t.Helper()
	if tables == nil {
		tables = map[string][]byte{}
	}
	if _, ok := tables["head"]; !ok {
		tables["head"] = headTable()
	}
	return OpenFont(writeTempFont(t, name, buildFont("OTTO", tables)), "")
}

// gposTable wraps subtables in one lookup; kind 9 is an extension lookup.
func gposTable(kind int, subtables ...[]byte) []byte {
	lookup := cat(be16(kind), be16(0), be16(len(subtables)))
	at := 6 + 2*len(subtables)
	for _, sub := range subtables {
		lookup = cat(lookup, be16(at))
		at += len(sub)
	}
	for _, sub := range subtables {
		lookup = append(lookup, sub...)
	}
	return cat(be16(1), be16(0), be16(0), be16(0), be16(10), be16(1), be16(4), lookup)
}
func kernTable(pairs ...int) []byte {
	sub := cat(be16(0), be16(14+6*len(pairs)), be16(0), be16(len(pairs)), make([]byte, 6))
	for index, value := range pairs {
		sub = cat(sub, be16(0), be16(index), be16(value))
	}
	return cat(be16(0), be16(1), sub)
}
func TestOpenFontReadsIdentity(t *testing.T) {
	data := buildFont("OTTO", map[string][]byte{
		"name": nameTable(nameRec{3, 1, 0x409, 1, utf16be("Legacy")}, nameRec{3, 1, 0x409, 6, utf16be("Face-Regular")},
			nameRec{3, 1, 0x409, 16, utf16be("Typographic")}),
		"head": headTable(), "OS/2": os2Table(0)})
	font := OpenFont(writeTempFont(t, "face.otf", data), "")
	sum := sha256.Sum256(data)
	if font.Format != "opentype" || font.Collection() || font.Family() != "Typographic" {
		t.Fatalf("format %q collection %v family %q", font.Format, font.Collection(), font.Family())
	}
	if name, ok := font.PostScriptName(); !ok || name != "Face-Regular" {
		t.Errorf("postscript %q, %v", name, ok)
	}
	if font.UnitsPerEm() != 1000 || !font.Shippable() || font.SHA256() != hex.EncodeToString(sum[:]) || font.Size() != int64(len(data)) {
		t.Error("identity fields wrong")
	}
}
func TestOpenFontRefusals(t *testing.T) {
	for label, data := range map[string][]byte{
		"unsupported": buildFont("junk", map[string][]byte{"head": headTable()}),
		"truncated":   buildFont("OTTO", map[string][]byte{"name": make([]byte, 100)})[:20],
	} {
		if failure(func() { OpenFont(writeTempFont(t, label+".otf", data), "") }) == "" {
			t.Errorf("%s: accepted", label)
		}
	}
	if failure(func() { OpenFont(filepath.Join(t.TempDir(), "absent.otf"), "") }) == "" {
		t.Error("absent file accepted")
	}
	nameless := OpenFont(writeTempFont(t, "nameless.otf", buildFont("OTTO", map[string][]byte{"head": headTable()})), "")
	if failure(func() { nameless.Family() }) == "" || failure(func() { nameless.UnitsPerEm() }) != "" {
		t.Error("nameless font or missing head mishandled")
	}
}
func TestShippableReadsEmbeddingFlags(t *testing.T) {
	for flags, want := range map[int]bool{restricted: false, bitmapOnly: false, 0x0008: true} {
		if got := fontWith(t, "flags.otf", map[string][]byte{"OS/2": os2Table(flags)}).Shippable(); got != want {
			t.Errorf("flags %#x shippable = %v", flags, got)
		}
	}
	if !fontWith(t, "none.otf", nil).Shippable() {
		t.Error("font without OS/2 refused")
	}
}
func TestDecodeName(t *testing.T) {
	if text, ok := decodeName(utf16be("Hi"), true); !ok || text != "Hi" {
		t.Errorf("windows %q, %v", text, ok)
	}
	if text, ok := decodeName([]byte{0xD8, 0x3D, 0xDE, 0x00}, true); !ok || text != "\U0001F600" {
		t.Errorf("surrogate pair %q, %v", text, ok)
	}
	if text, ok := decodeName([]byte{'A', 0x80}, false); !ok || text != "A\u00c4" {
		t.Errorf("mac roman %q, %v", text, ok)
	}
	for _, raw := range [][]byte{{0xD8, 0x3D}, {0xDE, 0x00}, {0x00}} {
		if _, ok := decodeName(raw, true); ok {
			t.Errorf("invalid windows name %v accepted", raw)
		}
	}
	if _, ok := decodeName([]byte{0xF0}, false); ok {
		t.Error("undefined mac roman byte accepted")
	}
}
func TestPositivePositioningBound(t *testing.T) {
	single := gposTable(1, cat(be16(1), be16(0), be16(0b0101), be16(3), be16(5)))
	pair := gposTable(2, cat(be16(1), be16(0), be16(0b0101), be16(0b0101), be16(1), be16(12), be16(2),
		be16(1), be16(-4), be16(2), be16(0), be16(0), be16(3), be16(1), be16(-6), be16(0), be16(0)))
	extension := gposTable(9, cat(be16(1), be16(1), be32(8), be16(2), be16(0), be16(0b0101), be16(2),
		be16(0), be16(7), be16(-2), be16(0)))
	for label, c := range map[string]struct {
		gpos []byte
		want int
	}{"single": {single, 11}, "pair": {pair, 10}, "extension": {extension, 11}} {
		if got := fontWith(t, label+".otf", map[string][]byte{"GPOS": c.gpos}).PositivePositioningBound(); got != c.want {
			t.Errorf("%s bound %d, want %d", label, got, c.want)
		}
	}
}
func TestKernBound(t *testing.T) {
	if got := fontWith(t, "kern.otf", map[string][]byte{"kern": kernTable(30, -10, 20)}).PositivePositioningBound(); got != 30 {
		t.Errorf("kern bound %d, want 30", got)
	}
}
func writeProfile(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "profiles"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"generic":{"serif":"Chosen Serif"},"families":{"cmr":["CMU Serif"],"cmr-b":["Bold Serif"]},"ship":{"maximum_bytes":1000000,"collections":false}}`
	if err := os.WriteFile(filepath.Join(root, "profiles", "font-families.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}
func TestTypedProfileReadsTheRootItIsGiven(t *testing.T) {
	write := func(generic string) string {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "profiles"), 0o755); err != nil {
			t.Fatal(err)
		}
		body := `{"generic":{"serif":"` + generic + `"},"families":{},"ship":{"maximum_bytes":1,"collections":false}}`
		if err := os.WriteFile(filepath.Join(root, "profiles", "font-families.json"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return root
	}
	first, second := write("First"), write("Second")
	if got := typedProfile(first).Generic["serif"]; got != "First" {
		t.Errorf("first root = %q", got)
	}
	if got := typedProfile(second).Generic["serif"]; got != "Second" {
		t.Errorf("second root = %q", got)
	}
}
func TestTypedProfileAndFamilies(t *testing.T) {
	root := writeProfile(t)
	prof := typedProfile(root)
	if prof.Generic["serif"] != "Chosen Serif" || len(prof.Families) != 2 || prof.Ship.MaximumBytes != 1000000 || prof.Ship.Collections {
		t.Fatalf("profile = %+v", prof)
	}
	names := TeXFamilyNames("cmr-bx", prof)
	if len(names) != 1 || names[0] != "Bold Serif" {
		t.Errorf("longest prefix = %v", names)
	}
	names[0] = "changed"
	if prof.Families["cmr-b"][0] != "Bold Serif" || len(TeXFamilyNames("nonesuch", prof)) != 0 {
		t.Error("families aliased or unknown family matched")
	}
	if got := TeXFamilies("cmr", root); len(got) != 1 || got[0] != "CMU Serif" {
		t.Errorf("TeXFamilies = %v", got)
	}
}
func linkedFontFile(t *testing.T) string {
	t.Helper()
	return writeTempFont(t, "linked.otf", buildFont("OTTO", map[string][]byte{
		"name": nameTable(nameRec{3, 1, 0x409, 1, utf16be("Linked Family")}, nameRec{3, 1, 0x409, 6, utf16be("LinkedPS")}),
		"head": headTable()}))
}
func TestFileFontLinksAndRefuses(t *testing.T) {
	path := linkedFontFile(t)
	prof := Profile{Ship: ShipLimits{MaximumBytes: 1e9, Collections: true}}
	observed := SourceRecords{{Name: "style", HasName: true, Filename: path, PostScript: observedValue{value: "ObservedPS", present: true},
		Size:       observedValue{value: int64(1000), present: true},
		Parameters: observedValue{value: map[string]any{"quad": int64(1000), "space": int64(300)}, present: true}}}
	evidence := t.TempDir()
	item := fileFont("style", "serif", observed, "", evidence, prof)
	if item.origin != "file" || item.families[0] != "Linked Family" || item.postScript.value != "LinkedPS" || item.file == nil || item.cssFamily == "" {
		t.Fatalf("linked item = %+v", item)
	}
	for _, name := range []string{"binding.json", "font.json"} {
		if _, err := os.Stat(filepath.Join(evidence, name)); err != nil {
			t.Errorf("%s not written: %v", name, err)
		}
	}
	if fileFont("style", "serif", observed, "", t.TempDir(), Profile{}).file != nil {
		t.Error("unshippable font linked")
	}
	relative := SourceRecords{{Filename: filepath.Base(path)}}
	if fileFont("style", "serif", relative, filepath.Dir(path), t.TempDir(), prof).file == nil {
		t.Error("relative path not resolved through working")
	}
	if failure(func() {
		fileFont("style", "serif", SourceRecords{{Filename: path}, {Filename: linkedFontFile(t)}}, "", t.TempDir(), prof)
	}) == "" {
		t.Error("two observed paths accepted")
	}
	if failure(func() {
		fileFont("style", "serif", SourceRecords{{Filename: path, PostScript: observedValue{value: "One", present: true}},
			{Filename: path, PostScript: observedValue{value: "Two", present: true}}}, "", t.TempDir(), prof)
	}) == "" {
		t.Error("two observed postscript names accepted")
	}
	plain := writeTempFont(t, "plain.otf", buildFont("OTTO", map[string][]byte{
		"name": nameTable(nameRec{3, 1, 0x409, 1, utf16be("Plain")}), "head": headTable()}))
	if got := fileFont("style", "serif", SourceRecords{{Filename: plain}}, "", t.TempDir(), prof); got.postScript.value != "style" {
		t.Errorf("postscript %v, want the style name", got.postScript.value)
	}
}
func TestDescribePrefersObservedFileFont(t *testing.T) {
	root := writeProfile(t)
	path := linkedFontFile(t)
	item := describe(fontmodel.FontStyle{Name: "body", Family: "cmr", Generic: "serif"}, nil,
		SourceRecords{{Name: "body", HasName: true, Filename: path}}, "", t.TempDir(), root)
	if item.origin != "file" || item.generic != "Chosen Serif" || item.file == nil {
		t.Fatalf("observed item = %+v", item)
	}
	unknown := describe(fontmodel.FontStyle{Name: "body", Generic: "elsewhere"}, nil,
		SourceRecords{{Name: "body", Filename: path}}, "", t.TempDir(), root)
	if unknown.generic != "serif" {
		t.Errorf("unmapped generic %q, want serif", unknown.generic)
	}
}

func TestCaptureWithoutStyledText(t *testing.T) {
	root := writeProfile(t)
	document := map[string]any{"nodes": map[string]any{}, "block_order": []any{}}
	if fonts, directory := Capture("x.pdf", document, nil, "", root); fonts != nil || directory != "" {
		t.Errorf("capture = %v, %q", fonts, directory)
	}
	evidence, err := CaptureSources("x.pdf", document, nil, "", root)
	if err != nil || evidence.Fonts != nil || evidence.Directory != "" {
		t.Errorf("sources = %+v, %v", evidence, err)
	}
}
