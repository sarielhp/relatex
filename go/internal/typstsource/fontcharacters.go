package typstsource

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/stagefail"
)

// Typst has fonts of its own, and the command at the head of main.typ uses no other, so a paper looks the same on every machine. A character
// they lack, a Chinese one or marvosym's football (books/0004), was printed as an empty box by that command, and nothing said so. Such a
// paper is compiled with the fonts of the reader's system, and the export names the characters (typst.system_font).

// fontCharactersFile is the list of the characters in Typst's fonts (tools/typst_font_characters).
const fontCharactersFile = "typst-font-characters.json"

const (
	ownFontsCommand    = "//     typst compile --ignore-system-fonts main.typ\n"
	systemFontsCommand = "//     typst compile main.typ\n//\n// so that a font of your system prints "
	// namedCharacters is how many of them the export names.
	namedCharacters = 12
)

// notPrinted are the parts of a Typst source that are not printed: comments, and the text that describes a picture.
var notPrinted = regexp.MustCompile(`(?m)^\s*//.*$|\balt: "(?:[^"\\]|\\.)*"`)

// SystemCharacters are the characters of an export that Typst's own fonts lack, in their order in the text.
type SystemCharacters []rune

// String names them.
func (s SystemCharacters) String() string {
	named := []string{}
	for _, char := range s[:min(len(s), namedCharacters)] {
		named = append(named, string(char))
	}
	more := ""
	if rest := len(s) - len(named); rest > 0 {
		more = " and " + strconv.Itoa(rest) + " more"
	}
	return strings.Join(named, " ") + more
}

func (s SystemCharacters) reason() string {
	return "Typst's own fonts lack " + s.String() + ": compile main.typ without --ignore-system-fonts, so that a font of the system prints them"
}

// withSystemFonts is main.typ with the command that such characters need.
func (s SystemCharacters) withSystemFonts(main string) string {
	if len(s) == 0 {
		return main
	}
	return strings.Replace(main, ownFontsCommand, systemFontsCommand+s.String()+", which Typst's own fonts lack.\n", 1)
}

// systemCharacters looks for them in the sources of an export.
func systemCharacters(root string, sources ...string) SystemCharacters {
	var found SystemCharacters
	var fonts *unicode.RangeTable
	seen := map[rune]bool{}
	for _, source := range sources {
		for _, char := range notPrinted.ReplaceAllString(source, "") {
			if char <= unicode.MaxLatin1 || seen[char] || !unicode.IsGraphic(char) || unicode.Is(unicode.M, char) {
				continue // a mark is set on a letter, and shows nothing where it is a choice of forms
			}
			seen[char] = true
			if fonts == nil {
				fonts = fontCharacters(root)
			}
			if !unicode.Is(fonts, char) {
				found = append(found, char)
			}
		}
	}
	return found
}

// fontCharacters reads the list.
func fontCharacters(root string) *unicode.RangeTable {
	var list struct {
		Ranges []string `json:"ranges"`
	}
	raw, err := os.ReadFile(filepath.Join(root, "profiles", fontCharactersFile)) //nolint:gosec // G304: a file of the program's own
	if err == nil {
		err = json.Unmarshal(raw, &list)
	}
	if err != nil {
		stagefail.Fail("the characters of Typst's fonts: %v", err)
	}
	table := &unicode.RangeTable{}
	for part := range strings.FieldsSeq(strings.Join(list.Ranges, " ")) {
		from, to, isRange := strings.Cut(part, "-")
		if !isRange {
			to = from
		}
		first, firstErr := strconv.ParseUint(from, 16, 32)
		last, lastErr := strconv.ParseUint(to, 16, 32)
		if firstErr != nil || lastErr != nil {
			stagefail.Fail("the characters of Typst's fonts: %q is no range", part)
		}
		table.R32 = append(table.R32, unicode.Range32{Lo: uint32(first), Hi: uint32(last), Stride: 1})
	}
	table.R32 = slices.Clip(table.R32)
	return table
}
