package fontbinding

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// writeTemp writes content to name inside dir and returns its path.
func writeTemp(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// encodingVector256 is a PostScript encoding vector of exactly 256 glyph names.
func encodingVector256(prefix string) string {
	names := make([]string, 256)
	for code := range names {
		names[code] = "/" + prefix + strconv.Itoa(code)
	}
	return "[" + strings.Join(names, " ") + "]"
}

// fakeBinding is a Binding whose kpse lookups are already answered by found: no process runs.
func fakeBinding(t *testing.T, entries ...string) (*Binding, string) {
	t.Helper()
	dir := t.TempDir()
	mapPath := filepath.Join(dir, "pdftex.map")
	if err := os.WriteFile(mapPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return &Binding{kpse: "unused", mapPath: mapPath, entries: entries, found: map[string]string{}}, dir
}

// parseEntry reads the map entry's encoding and Type 1 file, recording both and the TFM.
func TestParseEntryReadsEncodingAndSource(t *testing.T) {
	dir := t.TempDir()
	tfm := writeTemp(t, dir, "zz.tfm", "tfm")
	enc := writeTemp(t, dir, "zz.enc", encodingVector256("g"))
	pfb := writeTemp(t, dir, "zz.pfb", "pfb")
	binding, _ := fakeBinding(t)
	binding.found["zz.enc"], binding.found["zz.pfb"] = enc, pfb
	entry := `zz ZzFace " TeXBase1Encoding ReEncodeFont " <zz.enc <zz.pfb`
	got := binding.parseEntry(entry, "zz", tfm, []string{binding.mapPath, tfm})
	if got["postscript_name"] != "ZzFace" || got["tfm_path"] != filepath.ToSlash(tfm) {
		t.Fatalf("binding %v", got)
	}
	slots, _ := got["source_encoding"].(map[string]any)
	if len(slots) != 256 || slots["0"] != "g0" {
		t.Errorf("encoding slots = %d, first %v", len(slots), slots["0"])
	}
	deps, _ := got["dependencies"].(map[string]any)
	if len(deps) != 4 || deps[filepath.ToSlash(enc)] == nil || deps[filepath.ToSlash(pfb)] == nil {
		t.Errorf("dependencies = %v", deps)
	}
}

// builtinBinding reads a Type 1 font's own encoding, with .notdef where it names no glyph.
func TestBuiltinBindingReadsFontEncoding(t *testing.T) {
	dir := t.TempDir()
	tfm := writeTemp(t, dir, "zz.tfm", "tfm")
	pfb := writeTemp(t, dir, "zz.pfb", "/Encoding 256 array\ndup 65 /A put\ndup 66 /B put\n")
	binding, _ := fakeBinding(t)
	binding.found["zz.pfb"] = pfb
	got := binding.builtinBinding("zz ZzFace <zz.pfb", "zz", tfm, []string{tfm})
	slots, _ := got["source_encoding"].(map[string]any)
	if got["format"] != "type1-builtin" || got["postscript_name"] != "ZzFace" || len(slots) != 256 {
		t.Fatalf("binding %v", got)
	}
	if slots["65"] != "A" || slots["66"] != "B" || slots["0"] != ".notdef" {
		t.Errorf("slots 65=%v 66=%v 0=%v", slots["65"], slots["66"], slots["0"])
	}
}

// BuiltinEncoding declines every font that names no encoding, a truncated one, an encoding the
// eexec section owns, and a font whose codes exceed one byte.
func TestBuiltinEncodingDeclinesUnsupportedFonts(t *testing.T) {
	dir := t.TempDir()
	plain := writeTemp(t, dir, "plain.pfb", "%!PS-AdobeFont\n")
	if got := BuiltinEncoding(plain); len(got) != 0 {
		t.Errorf("no encoding: %v", got)
	}
	truncated := writeTemp(t, dir, "truncated.pfb", strings.Repeat("x", 70_000)+"/Encoding 256 array\ndup 65 /A put\n")
	if got := BuiltinEncoding(truncated); len(got) != 0 {
		t.Errorf("truncated: %v", got)
	}
	eexec := writeTemp(t, dir, "eexec.pfb", "/Encoding 256 array\neexec\ndup 65 /A put\n")
	if got := BuiltinEncoding(eexec); len(got) != 0 {
		t.Errorf("eexec: %v", got)
	}
	wide := writeTemp(t, dir, "wide.pfb", "/Encoding 256 array\ndup 300 /A put\n")
	if got := BuiltinEncoding(wide); len(got) != 0 {
		t.Errorf("wide code: %v", got)
	}
	if message := failure(func() { BuiltinEncoding(filepath.Join(dir, "absent.pfb")) }); message == "" {
		t.Error("a missing font file must fail")
	}
}

// opentypeBinding names the one observed OpenType file and keeps each observation's fields.
func TestOpenTypeBindingNamesItsSource(t *testing.T) {
	dir := t.TempDir()
	source := writeTemp(t, dir, "face.otf", "otf")
	row := map[string]any{"filename": source, "font_name": "Face", "psname": "Face", "font": "f", "size_sp": 655360}
	got := opentypeBinding("Face", []map[string]any{row, {"filename": source, "font_name": "Face"}})
	observations, _ := got["observations"].([]any)
	if got["format"] != "opentype" || got["full_source_path"] != filepath.ToSlash(source) || len(observations) != 2 {
		t.Fatalf("binding %v", got)
	}
	if deps, _ := got["dependencies"].(map[string]any); len(deps) != 1 {
		t.Errorf("dependencies = %v", deps)
	}
	other := writeTemp(t, dir, "other.otf", "otf")
	conflict := failure(func() { opentypeBinding("Face", []map[string]any{{"filename": source}, {"filename": other}}) })
	if conflict != "Conflicting observed OpenType source identity" {
		t.Errorf("conflict: %q", conflict)
	}
	if name := failure(func() { opentypeBinding("Face", []map[string]any{{"filename": source, "psname": "Other"}}) }); name == "" {
		t.Error("an inconsistent PostScript name must fail")
	}
}

// mappedFiles lists the encodings and Type 1 files of the bases, from both map entry forms.
func TestMappedFilesAndSlotRecords(t *testing.T) {
	binding, _ := fakeBinding(t,
		`zz Zz " TeXBase1Encoding ReEncodeFont " <zz.enc <zz.pfb`,
		`yy Yy <yy.pfb`,
		`qq unsupported`)
	files := binding.mappedFiles([]string{"zz", "yy", "qq"})
	if strings.Join(files, ",") != "zz.enc,zz.pfb,yy.pfb" {
		t.Errorf("files = %v", files)
	}
	texts := slotRecords(map[string]string{"65": "packet"})
	ints := slotRecords(map[string]int64{"65": 66})
	if texts["65"] != "packet" || ints["65"] != int64(66) {
		t.Errorf("records = %v %v", texts, ints)
	}
}

// Prefetch answers every batch question, including the names it already knows.
func TestPrefetchRecordsBatchMisses(t *testing.T) {
	binding, _ := fakeBinding(t)
	binding.kpse = "relatex-test-absent-kpsewhich"
	binding.found["known.tfm"] = "/known.tfm"
	binding.Prefetch([]string{"zz.tfm", "known.tfm", "zz.tfm"})
	if path, ok := binding.found["zz.tfm"]; !ok || path != "" {
		t.Errorf("miss = %q, %v", path, ok)
	}
	if binding.found["known.tfm"] != "/known.tfm" {
		t.Errorf("known = %q", binding.found["known.tfm"])
	}
	binding.Prefetch(nil)
}

// PrefetchFonts reads a virtual font's bases from its fnt_def records and asks for their files.
func TestPrefetchFontsReadsVirtualFontBases(t *testing.T) {
	dir := t.TempDir()
	data := []byte{247, 202, 0}
	data = append(data, make([]byte, 8)...)
	definition := append([]byte{243, 0}, make([]byte, 12)...)
	definition = append(definition, 0, 5)
	definition = append(definition, []byte("cmr10")...)
	data = append(append(data, definition...), 248)
	vf := writeTemp(t, dir, "zz.vf", string(data))
	binding, _ := fakeBinding(t, `yy Yy <yy.pfb`)
	binding.kpse = "relatex-test-absent-kpsewhich"
	binding.found["zz.vf"] = vf
	binding.PrefetchFonts([]string{"zz", "yy"})
	if _, ok := binding.found["cmr10.tfm"]; !ok {
		t.Error("the base font's TFM was not requested")
	}
	if _, ok := binding.found["yy.pfb"]; !ok {
		t.Error("the map entry's source was not requested")
	}
}

// WriteJSON writes evidence beside the capture and refuses a path it cannot create.
func TestWriteJSONReportsFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "stage.json")
	WriteJSON(path, map[string]any{"exit": int64(0)})
	if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), "exit") {
		t.Errorf("evidence = %q, %v", data, err)
	}
	if message := failure(func() { WriteJSON(filepath.Join(dir, "absent", "stage.json"), 1) }); message == "" {
		t.Error("an unwritable path must fail")
	}
}

// ResolveSlots maps a non-virtual font's slots to themselves and keeps the binding.
func TestResolveSlotsMapsPlainFontSlots(t *testing.T) {
	binding, dir := fakeBinding(t, `zz ZzFace " TeXBase1Encoding ReEncodeFont " <zz.enc <zz.pfb`)
	binding.found["zz.tfm"] = writeTemp(t, dir, "zz.tfm", "tfm")
	binding.found["zz.enc"] = writeTemp(t, dir, "zz.enc", encodingVector256("g"))
	binding.found["zz.pfb"] = writeTemp(t, dir, "zz.pfb", "pfb")
	got := binding.ResolveSlots("zz", []int64{65, 66}, dir)
	slots, _ := got["slot_map"].(map[string]any)
	packets, _ := got["virtual_packets"].(map[string]any)
	if len(slots) != 2 || slots["65"] != int64(65) || len(packets) != 0 {
		t.Fatalf("slots = %v, packets = %v", slots, packets)
	}
	if message := failure(func() { binding.ResolveSlots("zz/bad", []int64{65}, dir) }); message != "Unsafe observed font name" {
		t.Errorf("unsafe font name: %q", message)
	}
}
