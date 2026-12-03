package paintmodel

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/omap"
)

// TableFontsVersion is the portable evidence of PDFTableFonts, connecting native slots to PDF
// text. Several PDF subsets can share a PostScript name while assigning different meanings to
// a byte.
const TableFontsVersion = "pdf-table-fonts-1"

var (
	glyphNamePattern = regexp.MustCompile(`\A[A-Za-z0-9_.-]+\z`)
	faceFields       = []string{"reference", "postscript_name", "cmap", "encoding"}
	bindingFields    = []string{"native_font", "pdf_font", "source", "faces", "slots"}
)

// Requirement is one native font of the table glyphs: its name and the eight-bit slots used.
type Requirement struct {
	Font  string
	Slots []int64
}

// FontRequirements computes per-normalized-native-font slot requirements.
func FontRequirements(glyphs []NativeGlyphInput) (*omap.Map[string, Requirement], error) {
	type nativeFont struct {
		name    string
		invalid bool
	}
	groups := omap.New[nativeFont, []int64]()
	for _, glyph := range glyphs {
		if !glyph.HasSlot {
			continue
		}
		if glyph.missingFont {
			return nil, missingKey("font")
		}
		key := nativeFont{name: glyph.Font, invalid: glyph.InvalidFont}
		slots, _ := groups.Get(key)
		slot := glyph.Slot
		if glyph.InvalidSlot {
			slot = -1
		}
		groups.Set(key, append(slots, slot))
	}
	result := omap.New[string, Requirement]()
	for _, font := range groups.Keys() {
		if font.invalid || font.name == "" {
			return nil, refusal("Invalid native font name")
		}
		slots, _ := groups.Get(font)
		for _, slot := range slots {
			if slot < 0 || slot > 255 {
				return nil, refusal("Invalid native font slots")
			}
		}
		slices.Sort(slots)
		result.Set(FontName(font.name), Requirement{Font: font.name, Slots: slices.Compact(slots)})
	}
	if result.Len() != groups.Len() {
		return nil, refusal("Conflicting normalized native font names")
	}
	return result, nil
}

type namedSlot struct {
	code string
	name string
}

type parsedFace struct {
	unicode map[string]string
	names   []namedSlot
}

func parseDifferencesVector(differences []any) ([]namedSlot, error) {
	vector := []namedSlot{}
	index := int64(-1)
	for _, entry := range differences {
		if code, isInt := entry.(int64); isInt {
			if code < 0 || code > 255 {
				return nil, refusal("Invalid PDF encoding byte")
			}
			index = code
			continue
		}
		name, isString := entry.(string)
		if index < 0 || index > 255 || !isString || !strings.HasPrefix(name, "/") ||
			!glyphNamePattern.MatchString(strings.TrimPrefix(name, "/")) {
			return nil, refusal("Invalid PDF encoding glyph")
		}
		key := strconv.FormatInt(index, 10)
		for _, slot := range vector {
			if slot.code == key {
				return nil, refusal("Repeated PDF encoding byte")
			}
		}
		vector = append(vector, namedSlot{code: key, name: strings.TrimPrefix(name, "/")})
		index++
	}
	return vector, nil
}

func resolveSlotValues(nativeFont string, slots []string, faces []parsedFace, hasSource bool,
	sourceSlotMap, sourceEncoding map[string]string) (map[string]string, error) {
	result := map[string]string{}
	for _, slot := range slots {
		values := []string{}
		hasMissing := false
		for _, current := range faces {
			cands, missing, err := slotCandidates(slot, hasSource, sourceSlotMap, sourceEncoding, current.unicode, current.names)
			if err != nil {
				return nil, err
			}
			if missing {
				hasMissing = true
			}
			for _, value := range cands {
				if !slices.Contains(values, value) {
					values = append(values, value)
				}
			}
		}
		if hasMissing || len(values) != 1 {
			return nil, refusal("Missing or ambiguous PDF Unicode for %s:%s", nativeFont, slot)
		}
		result[slot] = values[0]
	}
	return result, nil
}

func slotCandidates(slot string, hasSource bool, sourceSlotMap, sourceEncoding, unicode map[string]string,
	names []namedSlot) ([]string, bool, error) {
	if !hasSource {
		if value, ok := unicode[slot]; ok {
			return []string{value}, false, nil
		}
		return nil, false, nil
	}
	physical, ok := sourceSlotMap[slot]
	if !ok {
		return nil, false, refusal("key not found: %q", slot)
	}
	glyph, ok := sourceEncoding[physical]
	if !ok {
		return nil, false, refusal("key not found: %q", physical)
	}
	if glyph == ".notdef" {
		return nil, false, refusal("Unmapped source font glyph name")
	}
	result := []string{}
	missing := false
	for _, entry := range names {
		if entry.name == glyph {
			val, present := unicode[entry.code]
			if !present {
				missing = true
				continue
			}
			result = append(result, val)
		}
	}
	return result, missing, nil
}

func validateVector(vector map[string]string) error {
	valid := len(vector) == 256
	for code := 0; valid && code < 256; code++ {
		name, ok := vector[strconv.Itoa(code)]
		valid = ok && glyphNamePattern.MatchString(name)
	}
	if !valid {
		return refusal("Invalid source font encoding vector")
	}
	return nil
}

var subsetPrefix = regexp.MustCompile(`\A[A-Z]{6}\+`)

var nameNoise = regexp.MustCompile(`[\s_-]`)

// FontName is PDFPaintInventory.font_name: a font name without its subset prefix,
// separators or case.
func FontName(name string) string {
	return strings.ToLower(nameNoise.ReplaceAllString(subsetPrefix.ReplaceAllString(name, ""), ""))
}
