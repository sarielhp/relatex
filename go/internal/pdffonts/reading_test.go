package pdffonts

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"
)

// TestBlankGlyphIsAddedToAType1Program: the program with the blank glyph reads as before, but for that glyph.
func TestBlankGlyphIsAddedToAType1Program(t *testing.T) {
	program := loadStandard(t, "Times-Roman")
	store := newMemoryStore()
	fields, data := fontFileStream(program)
	file := store.AddStream(fields, data)
	descriptor := store.Add(map[string]any{"/Type": "/FontDescriptor", "/Flags": 4.0, "/FontFile": file, "/CharSet": "u:/A/hyphen"})
	ref := store.Add(map[string]any{"/Type": "/Font", "/Subtype": "/Type1", "/BaseFont": "/ABCDEF+Nimbus", "/FontDescriptor": descriptor,
		"/FirstChar": 45.0, "/Widths": []any{333.0, 250.0, 278.0},
		"/Encoding": map[string]any{"/Type": "/Encoding", "/Differences": []any{45.0, "/hyphen", "/period", "/slash"}}})
	fixer := NewFixer(store, testTable())
	reading, err := fixer.AddReading(ref, map[int]bool{45: true, 46: true}, []int{45})
	if err != nil {
		t.Fatal(err)
	}
	// The program's own encoding names 32 to 126, so the nearest free codes are below.
	if !bytes.Equal(reading.Soft[45], []byte{31}) || len(reading.Space) != 1 || len(reading.Soft) != 1 {
		t.Fatalf("reading %+v", reading)
	}
	space := int(reading.Space[0])
	dict, _ := store.Resolve(ref).(map[string]any)
	first, widths := dict["/FirstChar"].(int), dict["/Widths"].([]any)
	if widths[31-first] != 333.0 || widths[space-first] != 0 || widths[46-first] != 250.0 || dict["/LastChar"] != first+len(widths)-1 {
		t.Errorf("first %d, widths %v", first, widths)
	}
	names := fixer.names(&font{dict: dict})
	if names[31] != "hyphen" || names[45] != "hyphen" || names[space] != "uni0020" {
		t.Errorf("names %q %q %q", names[31], names[45], names[space])
	}
	mapped, _ := ReadCMap(string(store.data[dict["/ToUnicode"].(string)]))
	if mapped[31] != softValue || mapped[space] != spaceValue || mapped[45] == softValue {
		t.Errorf("map %v", mapped)
	}
	stream, _ := store.Resolve(file).(map[string]any)
	again, err := ParseType1(store.data[file], stream["/Length1"].(int), stream["/Length2"].(int))
	if err != nil {
		t.Fatal(err)
	}
	if width, ok := again.Widths["uni0020"]; !ok || width != 0 || len(again.Widths) != len(program.Widths)+1 || again.Widths["A"] != program.Widths["A"] {
		t.Errorf("blank %v %v among %d glyphs of %d", width, ok, len(again.Widths), len(program.Widths))
	}
	if changed, _ := store.Resolve(descriptor).(map[string]any); changed["/CharSet"] != nil {
		t.Error("the list of the program's glyphs is out of date")
	}
	if name, err := fixer.blankGlyph(map[string]any{"/FontFile": file}); err != nil || name != "uni0020" {
		t.Errorf("a program shared by two fonts: %q %v", name, err)
	}
}

// smallCFF is a CID-keyed program of three glyphs in two font dictionaries: CIDs 0, 5 and 9.
func smallCFF(t *testing.T) []byte {
	t.Helper()
	const topSize = 34
	offset := func(value int) []byte { return binary.BigEndian.AppendUint32([]byte{29}, uint32(value)) } //nolint:gosec // small
	header := []byte{1, 0, 4, 4}
	name, empty := writeIndex([][]byte{[]byte("ABCDEF+Small")}), []byte{0, 0}
	glyphs := writeIndex([][]byte{{14}, {139, 21, 14}, {150, 139, 21, 14}})
	private := []byte{139 + 50, 20, 139 + 60, 21} // defaultWidthX 50, nominalWidthX 60
	var program []byte
	for range 2 { // the offsets are known the second time
		start := len(header) + len(name) + 2 + 1 + 2 + topSize + 2*len(empty)
		charset, selector := start, start+5
		charStrings := selector + 4
		privateAt := charStrings + len(glyphs)
		dicts := writeIndex([][]byte{
			slices.Concat([]byte{139 + byte(len(private))}, offset(privateAt), []byte{18}),
			slices.Concat([]byte{139}, offset(privateAt), []byte{18})})
		top := slices.Concat([]byte{139, 139, 139, 12, 30}, offset(charset), []byte{15}, offset(selector), []byte{12, 37},
			offset(charStrings), []byte{17}, offset(privateAt+len(private)), []byte{12, 36}, []byte{139 + 100, 12, 34})
		if len(top) != topSize {
			t.Fatalf("top DICT of %d bytes, not %d", len(top), topSize)
		}
		program = slices.Concat(header, name, writeIndex([][]byte{top}), empty, empty, []byte{0, 0, 5, 0, 9}, []byte{0, 0, 1, 0}, glyphs, private, dicts)
	}
	return program
}

func TestGlyphsAreAddedToACFFProgram(t *testing.T) {
	program := smallCFF(t)
	old, err := parseCFFOutlines(program)
	if err != nil || old.cidGlyph[9] != 2 || old.selectFD(1) != 1 {
		t.Fatalf("the program: %v %+v", err, old)
	}
	extended, cids, err := extendCFF(program, []int{5}, func(cid int) bool { return cid == 10 })
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cids, []int{11, 12}) {
		t.Errorf("CIDs %v", cids)
	}
	again, err := parseCFFOutlines(extended)
	if err != nil {
		t.Fatal(err)
	}
	if blank := again.charStrings[3]; !bytes.Equal(blank, []byte{255, 0xFF, 0xC4, 0, 0, 14}) {
		t.Errorf("the blank glyph is %v: its width less the nominal 60 must be -60", blank)
	}
	if !bytes.Equal(again.charStrings[4], old.charStrings[1]) || again.selectFD(4) != 1 || again.selectFD(3) != 0 {
		t.Error("the copy is not the glyph of CID 5 in its dictionary")
	}
	if _, _, err := extendCFF(program, []int{7}, func(int) bool { return false }); err == nil {
		t.Error("a CID the program does not have was copied")
	}
	if cids := freeCIDs(map[int]int{0: 0, 99: 1, 98: 2}, func(cid int) bool { return cid == 97 }, 2, 100); !slices.Equal(cids, []int{96, 95}) {
		t.Errorf("CIDs below the CIDCount: %v", cids)
	}
}

func TestCompositeFontGetsASpaceAndASoftHyphen(t *testing.T) {
	store := newMemoryStore()
	file := store.AddStream(map[string]any{"/Subtype": "/CIDFontType0C"}, smallCFF(t))
	descriptor := store.Add(map[string]any{"/FontFile3": file, "/CIDSet": "9 0 R"})
	cid := store.Add(map[string]any{"/Subtype": "/CIDFontType0", "/FontDescriptor": descriptor, "/DW": 1000.0, "/W": []any{5.0, []any{333.0}}})
	font := store.Add(map[string]any{"/Subtype": "/Type0", "/Encoding": "/Identity-H", "/DescendantFonts": []any{cid},
		"/ToUnicode": store.AddStream(map[string]any{}, []byte(WriteCMap(map[int]string{5: "002D", 9: "0041"}, 2)))})
	reading, err := NewFixer(store, testTable()).AddReading(font, map[int]bool{5: true, 9: true}, []int{5})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(reading.Space, []byte{0, 10}) || !bytes.Equal(reading.Soft[5], []byte{0, 11}) {
		t.Errorf("reading %+v", reading)
	}
	dict, _ := store.Resolve(font).(map[string]any)
	mapped, width := ReadCMap(string(store.data[dict["/ToUnicode"].(string)]))
	if width != 2 || mapped[10] != spaceValue || mapped[11] != softValue || mapped[5] != "002D" {
		t.Errorf("map %v", mapped)
	}
	descendant, _ := store.Resolve(cid).(map[string]any)
	fixer := NewFixer(store, testTable())
	if widths := descendant["/W"].([]any); fixer.cidWidth(descendant, widths, 10) != 0 || fixer.cidWidth(descendant, widths, 11) != 333.0 {
		t.Errorf("W %v", descendant["/W"])
	}
	if changed, _ := store.Resolve(descriptor).(map[string]any); changed["/CIDSet"] != nil {
		t.Error("the list of the program's glyphs is out of date")
	}
}

// smallTrueType is a program of four glyphs: the missing one, a hyphen and a letter with outlines, and in the place of a
// glyph left out an empty one without width.
func smallTrueType() []byte {
	head, hhea := make([]byte, 54), make([]byte, 36)
	head[18], head[19] = 1000>>8, 1000&0xFF
	hhea[35] = 4
	return sfnt(map[string][]byte{"head": head, "hhea": hhea, "maxp": maxp(4), "glyf": make([]byte, 12),
		"hmtx": {1, 0, 0, 0, 1, 77, 0, 0, 2, 0, 0, 0, 0, 0, 0, 0}, "loca": {0, 0, 0, 2, 0, 4, 0, 6, 0, 6}})
}

// The program stays as it is: the glyph map leads the new CIDs to the empty glyph and to the hyphen's.
func TestTrueTypeFontGetsASpaceAndASoftHyphen(t *testing.T) {
	store := newMemoryStore()
	program := smallTrueType()
	file := store.AddStream(map[string]any{}, program)
	descriptor := store.Add(map[string]any{"/FontFile2": file})
	cid := store.Add(map[string]any{"/Subtype": "/CIDFontType2", "/FontDescriptor": descriptor, "/CIDToGIDMap": "/Identity", "/W": []any{1.0, []any{333.0, 512.0}}})
	font := store.Add(map[string]any{"/Subtype": "/Type0", "/Encoding": "/Identity-H", "/DescendantFonts": []any{cid},
		"/ToUnicode": store.AddStream(map[string]any{}, []byte(WriteCMap(map[int]string{1: "002D", 2: "0041"}, 2)))})
	reading, err := NewFixer(store, testTable()).AddReading(font, map[int]bool{1: true, 2: true, 4: true}, []int{1})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(reading.Space, []byte{0, 5}) || !bytes.Equal(reading.Soft[1], []byte{0, 6}) {
		t.Errorf("reading %+v: CID 4 is shown already", reading)
	}
	descendant, _ := store.Resolve(cid).(map[string]any)
	if got := store.data[descendant["/CIDToGIDMap"].(string)]; !bytes.Equal(got, []byte{0, 0, 0, 1, 0, 2, 0, 3, 0, 0, 0, 3, 0, 1}) {
		t.Errorf("glyph map % x", got)
	}
	fixer := NewFixer(store, testTable())
	if widths := descendant["/W"].([]any); fixer.cidWidth(descendant, widths, 5) != 0 || fixer.cidWidth(descendant, widths, 6) != 333.0 {
		t.Errorf("W %v", widths)
	}
	if !bytes.Equal(store.data[file], program) {
		t.Error("the program was changed")
	}
}

// A program whose empty glyphs all have a width has none for a space that moves nothing.
func TestTrueTypeFontWithoutAnEmptyGlyphIsLeft(t *testing.T) {
	outlines, err := parseOutlines(smallTrueType())
	if err != nil {
		t.Fatal(err)
	}
	outlines.tables["hmtx"][13] = 9
	if glyph, ok := outlines.blank(); ok {
		t.Errorf("glyph %d has a width", glyph)
	}
}
