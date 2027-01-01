// Package glyphnames spells Type 1 glyph names as Unicode for the tagged PDF's ToUnicode maps
// (decision 104): relatex's reviewed symbol names, then TeX's glyphtounicode tables, then the
// Adobe Glyph List and its uniXXXX/uXXXX names. It is an output library, shared by both routes
// of the tagged PDF (internal/pdfua, internal/pdftag).
package glyphnames

import (
	"bufio"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Table spells glyph names.
type Table struct {
	Adobe   map[string]string            // the names a validator reads without a map (the Adobe Glyph List)
	TeX     map[string]string            // name -> characters, as a ToUnicode map spells it
	Fonts   map[string]map[string]string // the reviewed names that hold for one font (tfm:FONT/NAME), the font lower-cased
	Aliases map[string]string            // PDF font name -> the TFM whose reviewed names it takes (font:PDFFONT=TFM)
	Painted map[string]map[string]string // the fonts whose glyph names are not what they paint (WithPainted), by family
}

// Load reads the one glyph-name table (tex/relatex-glyph-names.tsv, written by tools/generate_glyph_names from the reviewed
// names and TeX Live's lists; the collector and the checks read the same file). A row is NAME, READING, TOUNICODE, FLAGS: the
// ToUnicode column is what a tagged PDF spells (as the collector's M.tounicode: the reviewed names, cmex's table before the
// kernel's, the Adobe Glyph List, TeX's extension of it; fi is "fi" here, U+FB01 in the collector's reading), the flag A
// marks the names of the Adobe Glyph List, S a name for one TFM font and F a font alias.
func Load(names string) Table {
	table := Table{Adobe: map[string]string{}, TeX: map[string]string{}, Fonts: map[string]map[string]string{},
		Aliases: map[string]string{}}
	readLines(names, table.readRow)
	return table
}

// WithPainted adds the table of the fonts that name each slot by the Cork encoding whatever it paints, mathabx's (their
// ∞ is "eight", their → "Ntilde"): for each PDF font family, a glyph name's character (profiles/mathabx-glyphs.json, joined by
// slot from mathabx's own declarations). A file that cannot be read has none.
func (t Table) WithPainted(path string) Table {
	data, err := os.ReadFile(path)
	if err != nil {
		return t
	}
	var table struct {
		Fonts map[string]map[string]string `json:"fonts"`
	}
	if json.Unmarshal(data, &table) == nil {
		t.Painted = table.Fonts
	}
	return t
}

// PaintedIn is the character a glyph of such a font paints, "" where its declared name has none; ok is false for any
// other font, whose names say what they paint.
func (t Table) PaintedIn(font, name string) (character string, ok bool) {
	family, ok := t.Painted[strings.TrimRight(font, "0123456789")]
	if character = family[name]; character == string(utf8.RuneError) {
		return "", ok
	}
	return character, ok
}

// readRow reads one row of the table (see Load); a comment, a malformed row and a name with no character add nothing.
func (t Table) readRow(line string) {
	fields := strings.Split(line, "\t")
	if len(fields) != 4 || strings.HasPrefix(line, "#") {
		return
	}
	name, reading, spelled, flags := fields[0], fields[1], SpellCodes(strings.Fields(fields[2])), fields[3]
	switch {
	case strings.Contains(flags, "F"):
		t.Aliases[strings.TrimPrefix(name, "font:")] = reading
	case strings.Contains(flags, "S"):
		t.readScoped(strings.TrimPrefix(name, "tfm:"), SpellCodes(strings.Fields(reading)))
	case spelled == "":
		return
	default:
		t.TeX[name] = spelled
		if strings.Contains(flags, "A") {
			t.Adobe[name] = spelled
		}
	}
}

// readScoped adds a reviewed name of one font, FONT/NAME; a name that paints none adds nothing.
func (t Table) readScoped(qualified, spelled string) {
	font, glyph, _ := strings.Cut(qualified, "/")
	font = strings.ToLower(font)
	if spelled == "" {
		return
	}
	if t.Fonts[font] == nil {
		t.Fonts[font] = map[string]string{}
	}
	t.Fonts[font][glyph] = spelled
}

// readLines calls each with every line of the file at path; a file that cannot be opened has none.
func readLines(path string, each func(string)) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer func() { _ = file.Close() }()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		each(scanner.Text())
	}
}

// SpellCodes is the characters of hexadecimal code points, "" when one is not a character (a
// surrogate: texglyphlist's private markers D801-D80D, the kernel's Digamma D875 DFCB, which Go
// would write as U+FFFD) or is in the private use area (which a validator reads as unmapped).
func SpellCodes(codes []string) string {
	var spelled strings.Builder
	for _, code := range codes {
		value, err := strconv.ParseUint(code, 16, 32)
		if err != nil || unprintable(value) || privateUse(rune(value)) || value > 0x10FFFF || surrogate(value) {
			return ""
		}
		spelled.WriteRune(rune(value))
	}
	return spelled.String()
}

// unprintable is a C0 control, DEL or a C1 control: the collector's printable rule (relatex-glyph-names.lua) and the
// generated table's.
func unprintable(value uint64) bool {
	return value < 0x20 || (value >= 0x7F && value < 0xA0)
}

func surrogate(value uint64) bool {
	return value >= 0xD800 && value <= 0xDFFF
}

func privateUse(r rune) bool {
	return (r >= 0xE000 && r <= 0xF8FF) || r >= 0xF0000
}

// Readable reports whether a validator maps the name without help: a name of the Adobe Glyph List
// outside the private use area. veraPDF does not read a uniXXXX name without a map (papers2 0439:
// MyriadPro's uni0394).
func (t Table) Readable(name string) bool {
	return t.Adobe[name] != ""
}

// Spell is the characters a glyph name stands for, "" when none is known: the reviewed and TeX's
// names, the Adobe Glyph List, uniXXXX and uXXXX names, then the list's rules for a suffix
// (aogonek.sc) and a ligature (f_i), as the collector reads names.
func (t Table) Spell(name string) string {
	if spelled := t.plain(name); spelled != "" {
		return spelled
	}
	return t.composed(name)
}

// SpellIn spells a glyph name of the PDF font named font (without a subset tag): the reviewed
// names that hold for that font, or for the TFM it stands for, first. The font's case does not
// matter: a PDF font names lasy10 "LASY10".
func (t Table) SpellIn(font, name string) string {
	if painted, ok := t.PaintedIn(font, name); ok {
		return painted
	}
	if alias, ok := t.Aliases[font]; ok {
		font = alias
	}
	if spelled := t.Fonts[strings.ToLower(font)][name]; spelled != "" {
		return spelled
	}
	return t.Spell(name)
}

// SpellSlot is the characters the fonts whose glyphs the table names by slot (tfm:ifsym10/40, a METAFONT font without glyph
// names) have in that slot, in the fonts' order.
func (t Table) SpellSlot(slot string) string {
	if slot == "" || strings.Trim(slot, "0123456789") != "" {
		return ""
	}
	var found strings.Builder
	for _, font := range slices.Sorted(maps.Keys(t.Fonts)) {
		found.WriteString(t.Fonts[font][slot])
	}
	return found.String()
}

func (t Table) plain(name string) string {
	if spelled := t.TeX[name]; spelled != "" {
		return spelled
	}
	if spelled := t.Adobe[name]; spelled != "" {
		return spelled
	}
	return CodeName(name)
}

// composed spells a name with a suffix that keeps the character (aogonek.sc, hyphen.alt) and a
// ligature of names joined by "_" (f_i); a superior or inferior figure is its super- or subscript,
// and another suffix that changes the character (.numerator) has none.
func (t Table) composed(name string) string {
	base, suffix, dotted := strings.Cut(name, ".")
	if dotted && (semanticSuffixes[suffix] || base == "") {
		return scriptFigure(base, suffix)
	}
	if !strings.Contains(base, "_") {
		if base == name {
			return ""
		}
		return t.plain(base)
	}
	var joined strings.Builder
	for part := range strings.SplitSeq(base, "_") {
		spelled := t.plain(part)
		if spelled == "" {
			return ""
		}
		joined.WriteString(spelled)
	}
	return joined.String()
}

// semanticSuffixes change the character: a superior figure is no plain one.
var semanticSuffixes = map[string]bool{"superior": true, "sups": true, "inferior": true, "sinf": true,
	"numerator": true, "numr": true, "denominator": true, "dnom": true}

var figureNames = map[string]int{"zero": 0, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6,
	"seven": 7, "eight": 8, "nine": 9}

// superiorFigures are the superscript digits 0-9.
var superiorFigures = []rune{0x2070, 0xB9, 0xB2, 0xB3, 0x2074, 0x2075, 0x2076, 0x2077, 0x2078, 0x2079}

// scriptFigure is a figure's superior or inferior form as its super- or subscript character, ""
// for anything else.
func scriptFigure(base, suffix string) string {
	digit, ok := figureNames[base]
	switch {
	case !ok:
		return ""
	case suffix == "superior" || suffix == "sups":
		return string(superiorFigures[digit])
	case suffix == "inferior" || suffix == "sinf":
		return string(rune(0x2080 + digit))
	}
	return ""
}

// CodeName spells the Adobe Glyph List's code-point names: uniXXXX (one or more groups of four hex
// digits) and uXXXX to uXXXXXX (math italic letters of an Ipe figure: u1D45D).
func CodeName(name string) string {
	if hex, found := strings.CutPrefix(name, "uni"); found && len(hex) >= 4 && len(hex)%4 == 0 {
		codes := []string{}
		for start := 0; start < len(hex); start += 4 {
			codes = append(codes, hex[start:start+4])
		}
		return SpellCodes(codes)
	}
	if hex, found := strings.CutPrefix(name, "u"); found && len(hex) >= 4 && len(hex) <= 6 {
		return SpellCodes([]string{hex})
	}
	return ""
}

// UTF16Hex is text as UTF-16BE hexadecimal, as a ToUnicode CMap writes it.
func UTF16Hex(text string) string {
	var out strings.Builder
	for _, r := range text {
		if r >= 0x10000 {
			r -= 0x10000
			fmt.Fprintf(&out, "%04X%04X", 0xD800+(r>>10), 0xDC00+(r&0x3FF))
			continue
		}
		fmt.Fprintf(&out, "%04X", r)
	}
	return out.String()
}
