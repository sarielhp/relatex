package paintmodel

import (
	"encoding/base64"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/rubynum"
)

// The ToUnicode CMaps of PDFFontEncoding: their bfchar and bfrange blocks, the slots they map
// and the inherited or CID maps the proof rejects.
var (
	cmapHeader = regexp.MustCompile(`(\d+)\s+begin(bfchar|bfrange)`)
	cmapPair   = regexp.MustCompile(`<([0-9a-fA-F]+)>\s*<([0-9a-fA-F]+)>`)
	cmapTriple = regexp.MustCompile(`<([0-9a-fA-F]+)>\s*<([0-9a-fA-F]+)>\s*<([0-9a-fA-F]+)>`)
	// ObjectRef is a qpdf object reference ("obj:12 0 R").
	ObjectRef = regexp.MustCompile(`\Aobj:\d+ \d+ R\z`)
	slotText  = regexp.MustCompile(`\A(?:0|[1-9]\d{0,2})\z`)
	inherited = regexp.MustCompile(`(?i)usecmap|begincidchar|begincidrange`)
)

// validateStringMaps checks a typed font->slot->text encoding inventory.
func validateStringMaps(maps map[string]map[string]string) error {
	if maps == nil {
		return refusal("Invalid PDF font encoding inventory")
	}
	for name, mapping := range maps {
		if name == "" || FontName(name) != name || len(mapping) == 0 {
			return refusal("Invalid PDF font encoding face")
		}
		for slot, text := range mapping {
			valid := slotText.MatchString(slot) && toInt(slot) <= 255 && utf8.ValidString(text) && text != ""
			if !valid {
				return refusal("Invalid PDF font slot encoding")
			}
		}
	}
	return nil
}

// parseCMap is PDFFontEncoding.parse_cmap: a Type1 font's ToUnicode CMap as slot to text.
func parseCMap(data []byte) (map[string]string, error) {
	if len(data) > 1_048_576 || !ascii(data) {
		return nil, refusal("PDF CMap is too large or not ASCII")
	}
	text := string(data)
	if inherited.MatchString(text) {
		return nil, refusal("Inherited or CID CMaps are unsupported")
	}
	result := map[string]string{}
	blocks := cmapBlocks(text)
	if len(blocks) == 0 {
		return nil, refusal("Missing or unsupported PDF Unicode CMap")
	}
	for _, block := range blocks {
		pattern := cmapTriple
		if block.kind == "bfchar" {
			pattern = cmapPair
		}
		entries := pattern.FindAllStringSubmatch(block.body, -1)
		consumed := stripText(pattern.ReplaceAllString(block.body, ""))
		count, err := strconv.ParseInt(block.count, 10, 64)
		if consumed != "" || err != nil || int64(len(entries)) != count {
			return nil, refusal("Unsupported PDF Unicode CMap block")
		}
		for _, entry := range entries {
			if err := addMapping(result, block.kind, entry[1:]); err != nil {
				return nil, err
			}
		}
	}
	return result, nil
}

func ascii(data []byte) bool {
	for _, character := range data {
		if character >= 0x80 {
			return false
		}
	}
	return true
}

type cmapBlock struct{ count, kind, body string }

func rubySpace(character byte) bool {
	return character == ' ' || character == '\t' || character == '\n' || character == '\v' || character == '\f' || character == '\r'
}

// cmapBlocks is text.scan(/(\d+)\s+begin(bfchar|bfrange)\s+(.*?)\s+end\2/m), without the
// backreference RE2 lacks.
func cmapBlocks(text string) []cmapBlock {
	result := []cmapBlock{}
	at := 0
	for at < len(text) {
		match := cmapHeader.FindStringSubmatchIndex(text[at:])
		if match == nil {
			break
		}
		start := at + match[0]
		block, end, ok := cmapBody(text, at+match[1], text[at+match[2]:at+match[3]], text[at+match[4]:at+match[5]])
		if !ok {
			at = start + 1
			continue
		}
		result = append(result, block)
		at = end
	}
	return result
}

// cmapBody reads \s+(.*?)\s+endKIND after the header ending at from: the body ends at the
// first whitespace run followed by endKIND; with a single whitespace run the body is empty.
func cmapBody(text string, from int, count, kind string) (cmapBlock, int, bool) {
	after := from
	for after < len(text) && rubySpace(text[after]) {
		after++
	}
	if after == from {
		return cmapBlock{}, 0, false
	}
	closing := "end" + kind
	for q := after; q < len(text); q++ {
		if !rubySpace(text[q]) {
			continue
		}
		run := q
		for run < len(text) && rubySpace(text[run]) {
			run++
		}
		if strings.HasPrefix(text[run:], closing) {
			return cmapBlock{count: count, kind: kind, body: text[after:q]}, run + len(closing), true
		}
		q = run - 1
	}
	if after-from >= 2 && strings.HasPrefix(text[after:], closing) {
		return cmapBlock{count: count, kind: kind, body: ""}, after + len(closing), true
	}
	return cmapBlock{}, 0, false
}

func addMapping(result map[string]string, kind string, entry []string) error {
	first, err := hexInteger(entry[0])
	if err != nil {
		return err
	}
	last := first
	if kind != "bfchar" {
		last, err = hexInteger(entry[1])
		if err != nil {
			return err
		}
	}
	target := entry[len(entry)-1]
	if first.Sign() < 0 || first.Cmp(big.NewInt(255)) > 0 || last.Cmp(first) < 0 || last.Cmp(big.NewInt(255)) > 0 {
		return refusal("Unsupported PDF Type1 slot range")
	}
	if len(target) == 0 || len(target)%4 != 0 {
		return refusal("Invalid PDF Unicode target")
	}
	base, err := hexInteger(target)
	if err != nil {
		return err
	}
	for slot := first.Int64(); slot <= last.Int64(); slot++ {
		code := new(big.Int).Add(base, big.NewInt(slot-first.Int64())).Text(16)
		if len(code) < len(target) {
			code = strings.Repeat("0", len(target)-len(code)) + code
		}
		text, err := utf16Text(code)
		if err != nil {
			return err
		}
		key := strconv.FormatInt(slot, 10)
		if previous, ok := result[key]; ok && previous != text {
			return refusal("Conflicting PDF Unicode slot")
		}
		result[key] = text
	}
	return nil
}

func hexInteger(text string) (*big.Int, error) {
	value, ok := new(big.Int).SetString(text, 16)
	if !ok {
		return nil, refusal("Invalid PDF Unicode slot: invalid value for Integer(): %q", text)
	}
	return value, nil
}

// utf16Text is [code].pack('H*') read as UTF-16BE and encoded as UTF-8.
func utf16Text(code string) (string, error) {
	if len(code)%2 == 1 {
		code += "0"
	}
	data := make([]byte, len(code)/2)
	for index := range data {
		value, _ := strconv.ParseUint(code[2*index:2*index+2], 16, 8)
		data[index] = byte(value)
	}
	if len(data)%2 == 1 {
		return "", refusal("Invalid PDF Unicode slot: incomplete \"\\x%02X\" on UTF-16BE", data[len(data)-1])
	}
	units := make([]uint16, len(data)/2)
	for index := range units {
		units[index] = uint16(data[2*index])<<8 | uint16(data[2*index+1])
	}
	for index := 0; index < len(units); index++ {
		unit := units[index]
		if utf16.IsSurrogate(rune(unit)) {
			if unit >= 0xDC00 || index+1 >= len(units) || units[index+1] < 0xDC00 || units[index+1] > 0xDFFF {
				return "", refusal("Invalid PDF Unicode slot: invalid surrogate in UTF-16BE")
			}
			index++
		}
	}
	return string(utf16.Decode(units)), nil
}

func decodeBase64(text string) ([]byte, error) {
	data, err := base64.StdEncoding.Strict().DecodeString(text)
	if err != nil || strings.ContainsAny(text, "\r\n") {
		return nil, refusal("Malformed PDF font binding: invalid base64")
	}
	return data, nil
}
func stripText(s string) string { return strings.Trim(s, " \t\n\v\f\r\x00") }

func toInt(s string) int64 { return rubynum.ToI(s) }
