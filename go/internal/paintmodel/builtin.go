package paintmodel

import (
	"regexp"
	"strconv"
)

// BuiltInKey marks a face's encoding evidence that is the embedded Type 1 program's own encoding: a Type 1
// font dictionary without /Encoding paints each byte as the glyph its font program's built-in Encoding names
// (PDF 32000-1, 9.6.6.1). LuaTeX embeds a TFM font mapped without an .enc file so (eurosym's feymr10,
// slides/0016). The value is the program's cleartext part (base64), whose Encoding array is read here.
const BuiltInKey = "/FontFile"

var (
	builtInHeader = regexp.MustCompile(`/Encoding\s+256\s+array\s+(?:0\s+1\s+255\s+\{\s*1\s+index\s+exch\s+/\.notdef\s+put\s*\}\s+for\s+)?`)
	builtInEntry  = regexp.MustCompile(`\Adup\s+(\d+)\s+/([A-Za-z0-9_.-]+)\s+put\s+`)
	builtInEnd    = regexp.MustCompile(`\A(?:readonly\s+)?def\b`)
)

// builtInVector is the byte-to-glyph vector of a Type 1 program's cleartext /Encoding 256 array; StandardEncoding,
// a second Encoding or anything else in the array is refused.
func builtInVector(cleartext []byte) ([]namedSlot, error) {
	text := string(cleartext)
	headers := builtInHeader.FindAllStringIndex(text, -1)
	if len(headers) != 1 {
		return nil, refusal("Built-in Type 1 encoding is not one explicit array")
	}
	rest := text[headers[0][1]:]
	vector := []namedSlot{}
	seen := map[string]bool{}
	for {
		match := builtInEntry.FindStringSubmatch(rest)
		if match == nil {
			break
		}
		code, err := strconv.Atoi(match[1])
		if err != nil || code > 255 || seen[strconv.Itoa(code)] {
			return nil, refusal("Invalid built-in Type 1 encoding entry")
		}
		seen[strconv.Itoa(code)] = true
		vector = append(vector, namedSlot{code: strconv.Itoa(code), name: match[2]})
		rest = rest[len(match[0]):]
	}
	if !builtInEnd.MatchString(rest) {
		return nil, refusal("Built-in Type 1 encoding is not one explicit array")
	}
	return vector, nil
}
