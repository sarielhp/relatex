package pdffonts

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/sarielhp/relatex/internal/glyphnames"
)

// Characters a text needs that TeX does not print (decision 105, "Spaces and hyphens in the text"): a space between two
// words, which TeX leaves blank, and the soft hyphen, which it prints as a hyphen where it breaks a word. A font that
// shows text gets a code for each: a glyph without ink or width for the space, and for the soft hyphen the outline of
// the hyphen itself, so a page looks the same with the codes in it.

const (
	spaceValue = "0020" // ToUnicode values
	softValue  = "00AD"
)

// Reading is what AddReading gave a font.
type Reading struct {
	Space []byte         // the code of the blank glyph
	Soft  map[int][]byte // the soft hyphen's code for each hyphen's
}

var errReading = errors.New("no room for a space")

// AddReading adds a blank glyph to the font at ref and, for each code of hyphens, a soft hyphen that looks the same.
// used are the codes the PDF shows with the font. An error leaves the font as it was.
func (x *Fixer) AddReading(ref string, used map[int]bool, hyphens []int) (Reading, error) {
	dict, _ := x.store.Resolve(ref).(map[string]any)
	switch dict["/Subtype"] {
	case "/Type0":
		return x.compositeReading(ref, maps.Clone(dict), used, hyphens)
	case "/Type1":
		return x.simpleReading(ref, maps.Clone(dict), used, hyphens)
	}
	return Reading{}, fmt.Errorf("a font of type %v", dict["/Subtype"])
}

// simpleReading is AddReading for a Type 1 font with a Type 1 program: the program gets the blank glyph, the font's
// encoding a code for it and a second code for each hyphen's glyph.
func (x *Fixer) simpleReading(ref string, dict Dictionary, used map[int]bool, hyphens []int) (Reading, error) {
	f := &font{ref: ref, dict: dict}
	x.readProgram(f)
	descriptor, _ := x.store.Resolve(dict["/FontDescriptor"]).(map[string]any)
	f.symbolic = int(Number(descriptor["/Flags"]))&4 != 0
	widths, _ := x.store.Resolve(dict["/Widths"]).([]any)
	if f.program == nil || len(widths) == 0 || !f.symbolic && dict["/Encoding"] == nil {
		return Reading{}, errors.New("no Type 1 program with its own encoding")
	}
	mapped, err := x.simpleMap(f, used)
	if err != nil {
		return Reading{}, err
	}
	names := x.names(f)
	table := &codeTable{first: int(Number(dict["/FirstChar"])), widths: slices.Clone(widths), taken: func(code int) bool { return used[code] || names[code] != "" }}
	reading := Reading{Soft: map[int][]byte{}}
	added := map[int]string{}
	for _, hyphen := range hyphens {
		code, ok := table.add(0xAD, table.width(hyphen))
		if !ok || names[hyphen] == "" {
			return Reading{}, errReading
		}
		names[code], added[code], mapped[code] = names[hyphen], names[hyphen], softValue
		reading.Soft[hyphen] = []byte{byte(code)}
	}
	code, ok := table.add(' ', 0)
	if !ok {
		return Reading{}, errReading
	}
	name, err := x.blankGlyph(descriptor)
	if err != nil {
		return Reading{}, err
	}
	if at, ok := dict["/FontDescriptor"].(string); ok && descriptor["/CharSet"] != nil {
		x.store.Set(at, dropCharSet(descriptor))
	}
	added[code], mapped[code] = name, spaceValue
	reading.Space = []byte{byte(code)}
	dict["/Encoding"] = x.extendedEncoding(dict["/Encoding"], added)
	dict["/FirstChar"], dict["/LastChar"], dict["/Widths"] = table.first, table.first+len(table.widths)-1, table.widths
	dict["/ToUnicode"] = x.store.AddStream(Dictionary{}, []byte(WriteCMap(mapped, 1)))
	x.store.Set(ref, dict)
	return reading, nil
}

// simpleMap is a simple font's ToUnicode map; a font without one gets the values of its glyph names.
func (x *Fixer) simpleMap(f *font, used map[int]bool) (map[int]string, error) {
	if toUnicode, ok := f.dict["/ToUnicode"].(string); ok {
		data, err := x.store.StreamData(toUnicode)
		if err != nil {
			return nil, err
		}
		mapped, width := ReadCMap(string(data))
		if width != 1 {
			return nil, errors.New("a ToUnicode map of two-byte codes")
		}
		return mapped, nil
	}
	mapped, names := map[int]string{}, x.names(f)
	for code := range used {
		mapped[code] = replacement
		if spelled := x.table.SpellIn(baseName(f.dict["/BaseFont"]), names[code]); spelled != "" {
			mapped[code] = glyphnames.UTF16Hex(spelled)
		}
	}
	return mapped, nil
}

// codeTable finds free codes of a simple font and keeps its Widths.
type codeTable struct {
	first  int
	widths []any
	taken  func(code int) bool
	own    []int
}

func (t *codeTable) width(code int) any {
	if code < t.first || code-t.first >= len(t.widths) {
		return 0
	}
	return t.widths[code-t.first]
}

// add takes the wanted code when it is free and within the font's range, else the first free one of the range, else
// the free one nearest to it, and gives it its width.
func (t *codeTable) add(wanted int, width any) (int, bool) {
	free := func(code int) bool { return code > 0 && code < 256 && !t.taken(code) && !slices.Contains(t.own, code) }
	last := t.first + len(t.widths) - 1
	code := 0
	if wanted >= t.first && wanted <= last && free(wanted) {
		code = wanted
	}
	for try := t.first; code == 0 && try <= last; try++ {
		if free(try) {
			code = try
		}
	}
	for away := 1; code == 0 && away < 256; away++ {
		if free(t.first - away) {
			code = t.first - away
		} else if free(last + away) {
			code = last + away
		}
	}
	if code == 0 {
		return 0, false
	}
	for ; t.first > code; t.first-- {
		t.widths = append([]any{0}, t.widths...)
	}
	for t.first+len(t.widths) <= code {
		t.widths = append(t.widths, 0)
	}
	t.widths[code-t.first] = width
	t.own = append(t.own, code)
	return code, true
}

// extendedEncoding is a simple font's encoding with the names of further codes.
func (x *Fixer) extendedEncoding(encoding any, added map[int]string) Dictionary {
	extended := Dictionary{"/Type": "/Encoding"}
	var differences []any
	switch value := x.store.Resolve(encoding).(type) {
	case string:
		extended["/BaseEncoding"] = value
	case map[string]any:
		extended = maps.Clone(value)
		old, _ := x.store.Resolve(value["/Differences"]).([]any)
		differences = slices.Clone(old)
	}
	for _, code := range slices.Sorted(maps.Keys(added)) {
		differences = append(differences, code, "/"+added[code])
	}
	extended["/Differences"] = differences
	return extended
}

// blankGlyph gives the Type 1 program of a descriptor a glyph without ink or width, once, and returns its name.
func (x *Fixer) blankGlyph(descriptor map[string]any) (string, error) {
	ref, _ := descriptor["/FontFile"].(string)
	if name, done := x.blanks[ref]; done {
		return name, nil
	}
	data, err := x.store.StreamData(ref)
	if err != nil {
		return "", err
	}
	stream, _ := x.store.Resolve(ref).(map[string]any)
	program, err := ParseType1(data, int(Number(stream["/Length1"])), int(Number(stream["/Length2"])))
	if err != nil {
		return "", err
	}
	name := "space"
	if _, taken := program.Widths[name]; taken {
		name = "uni0020"
	}
	if err := program.addBlank(name); err != nil {
		return "", err
	}
	fields, content := fontFileStream(program)
	x.store.SetStream(ref, fields, content)
	if x.blanks == nil {
		x.blanks = map[string]string{}
	}
	x.blanks[ref] = name
	return name, nil
}

// dropCharSet: a descriptor's list of the glyphs of its program (CharSet, CIDSet) is optional, and must name them all.
func dropCharSet(descriptor map[string]any) Dictionary {
	changed := maps.Clone(descriptor)
	delete(changed, "/CharSet")
	delete(changed, "/CIDSet")
	return changed
}

// compositeReading is AddReading for a composite font with the codes of its glyphs (Identity-H) and a CFF or a TrueType
// program.
func (x *Fixer) compositeReading(ref string, dict Dictionary, used map[int]bool, hyphens []int) (Reading, error) {
	descendants, _ := x.store.Resolve(dict["/DescendantFonts"]).([]any)
	toUnicode, mappable := dict["/ToUnicode"].(string)
	if len(descendants) != 1 || !mappable || dict["/Encoding"] != "/Identity-H" {
		return Reading{}, errors.New("no Identity-H font with a ToUnicode map")
	}
	cid, _ := x.store.Resolve(descendants[0]).(map[string]any)
	cidRef, isRef := descendants[0].(string)
	if !isRef {
		return Reading{}, errReading
	}
	data, err := x.store.StreamData(toUnicode)
	if err != nil {
		return Reading{}, err
	}
	mapped, width := ReadCMap(string(data))
	if width != 2 {
		return Reading{}, errReading
	}
	descriptor, _ := x.store.Resolve(cid["/FontDescriptor"]).(map[string]any)
	cids, save, err := x.extendDescendant(cid, descriptor, hyphens, func(cid int) bool { return used[cid] || mapped[cid] != "" })
	if err != nil {
		return Reading{}, err
	}
	reading := Reading{Space: twoBytes(cids[0]), Soft: map[int][]byte{}}
	mapped[cids[0]] = spaceValue
	widths, _ := x.store.Resolve(cid["/W"]).([]any)
	added := append(slices.Clone(widths), cids[0], []any{0})
	for index, hyphen := range hyphens {
		soft := cids[index+1]
		reading.Soft[hyphen], mapped[soft] = twoBytes(soft), softValue
		added = append(added, soft, []any{x.cidWidth(cid, widths, hyphen)})
	}
	changed := maps.Clone(cid)
	changed["/W"] = added
	if descriptor["/CIDSet"] != nil {
		if at, ok := cid["/FontDescriptor"].(string); ok {
			x.store.Set(at, dropCharSet(descriptor))
		}
	}
	save(changed)
	x.store.Set(cidRef, changed)
	dict["/ToUnicode"] = x.store.AddStream(Dictionary{}, []byte(WriteCMap(mapped, 2)))
	x.store.Set(ref, dict)
	return reading, nil
}

// extendDescendant finds the CIDs of a blank glyph and of a second one for each hyphen's glyph in a composite font's
// descendant; save writes them, into the program or into the descendant's changed dictionary.
func (x *Fixer) extendDescendant(cid, descriptor map[string]any, hyphens []int, taken func(cid int) bool) (cids []int, save func(changed Dictionary), err error) {
	if file, ok := descriptor["/FontFile2"].(string); ok && cid["/Subtype"] == "/CIDFontType2" {
		return x.extendGlyphMap(cid, file, hyphens, taken)
	}
	file, _ := descriptor["/FontFile3"].(string)
	stream, _ := x.store.Resolve(file).(map[string]any)
	if stream["/Subtype"] != "/CIDFontType0C" {
		return nil, nil, fmt.Errorf("a program of type %v%v", cid["/Subtype"], stream["/Subtype"])
	}
	program, err := x.store.StreamData(file)
	if err != nil {
		return nil, nil, err
	}
	extended, cids, err := extendCFF(program, hyphens, taken)
	return cids, func(Dictionary) { x.store.SetStream(file, Dictionary{"/Subtype": "/CIDFontType0C"}, extended) }, err
}

// extendGlyphMap is extendDescendant for a TrueType program: a glyph map (CIDToGIDMap) can lead any CID to any glyph, so
// the new CIDs lead to a blank glyph without width, which a subset keeps in the place of each glyph it leaves out, and to
// the hyphens' own glyphs. The program stays as it is.
func (x *Fixer) extendGlyphMap(cid map[string]any, file string, hyphens []int, taken func(cid int) bool) (cids []int, save func(changed Dictionary), err error) {
	program, err := x.store.StreamData(file)
	if err != nil {
		return nil, nil, err
	}
	outlines, err := parseOutlines(program)
	if err != nil {
		return nil, nil, err
	}
	glyphs, err := x.glyphMap(cid, outlines.glyphs)
	if err != nil {
		return nil, nil, err
	}
	blank, ok := outlines.blank()
	if !ok {
		return nil, nil, errReading
	}
	add := func(glyph int) {
		for taken(len(glyphs) / 2) {
			glyphs = append(glyphs, 0, 0)
		}
		cids = append(cids, len(glyphs)/2)
		glyphs = append(glyphs, twoBytes(glyph)...)
	}
	add(blank)
	for _, hyphen := range hyphens {
		if 2*hyphen+1 >= len(glyphs) {
			return nil, nil, errReading
		}
		add(int(glyphs[2*hyphen])<<8 | int(glyphs[2*hyphen+1]))
	}
	if len(glyphs) > maxGlyphMap {
		return nil, nil, errReading
	}
	return cids, func(changed Dictionary) { changed["/CIDToGIDMap"] = x.store.AddStream(Dictionary{}, glyphs) }, nil
}

// maxGlyphMap is the size of a glyph map of all 65536 CIDs, two bytes each.
const maxGlyphMap = 2 << 16

// glyphMap is a TrueType descendant's map from CIDs to glyphs, two bytes each; the identity is written out for the
// program's glyphs.
func (x *Fixer) glyphMap(cid map[string]any, glyphs int) ([]byte, error) {
	if at, ok := cid["/CIDToGIDMap"].(string); ok && at != "/Identity" {
		data, err := x.store.StreamData(at)
		return slices.Clone(data), err
	}
	identity := make([]byte, 0, 2*glyphs)
	for glyph := range glyphs {
		identity = append(identity, twoBytes(glyph)...)
	}
	return identity, nil
}

func twoBytes(code int) []byte { return []byte{byte(code >> 8), byte(code)} }

// cidWidth is a CID's width as its font's W array gives it, else the default.
func (x *Fixer) cidWidth(font map[string]any, widths []any, cid int) any {
	for at := 0; at+1 < len(widths); {
		start := int(Number(widths[at]))
		if list, ok := x.store.Resolve(widths[at+1]).([]any); ok {
			if cid >= start && cid-start < len(list) {
				return list[cid-start]
			}
			at += 2
			continue
		}
		if at+2 < len(widths) && cid >= start && cid <= int(Number(widths[at+1])) {
			return widths[at+2]
		}
		at += 3
	}
	if font["/DW"] != nil {
		return font["/DW"]
	}
	return 1000
}
