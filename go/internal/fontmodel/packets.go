package fontmodel

import (
	"regexp"
	"strconv"
	"strings"
)

// A virtual font's property list as the font bindings record it (SourceFontBinding): each
// CHARACTER packet, the MAP operations inside it and the one SETCHAR a plain packet holds.
var (
	// CharacterHead is the head of a CHARACTER packet: its slot as a property-list number.
	CharacterHead = regexp.MustCompile(`\A\(CHARACTER ([CODH]) ([^\s()]+)`)
	mapOperations = regexp.MustCompile(`(?s)\(MAP\s+(.*?)\)\s*\)\s*\z`)
	setChar       = regexp.MustCompile(`(?s)\A(?:\(SELECTFONT D 0\)\s*)?\(SETCHAR ([CODH]) ([^\s()]+)\)\s*\z`)
)

// ParseVPLNumber parses a property-list number (C char, O octal, D decimal, H hex) that must be a slot.
func ParseVPLNumber(kind, token string) (int64, error) {
	value := int64(-1)
	var err error
	switch kind {
	case "C":
		if runes := []rune(token); len(runes) == 1 {
			value = int64(runes[0])
		}
	case "O":
		value, err = rubyInteger(token, 8)
	case "D":
		value, err = rubyInteger(token, 10)
	case "H":
		value, err = rubyInteger(token, 16)
	}
	if err != nil {
		return 0, fontError("Malformed virtual font slot")
	}
	if value < 0 || value > 255 {
		return 0, fontError("Unsupported virtual font slot")
	}
	return value, nil
}

// rubyInteger is Integer(token, base): an optional sign, digits with single underscores
// between them.
func rubyInteger(token string, base int) (int64, error) {
	text := strings.TrimSpace(token)
	if strings.Contains(text, "__") || strings.HasPrefix(strings.TrimLeft(text, "+-"), "_") || strings.HasSuffix(text, "_") {
		return 0, strconv.ErrSyntax
	}
	return strconv.ParseInt(strings.ReplaceAll(text, "_", ""), base, 64)
}

// PacketSlotsMap extracts the base-font slot each virtual packet sets, for packets that only
// select font 0 and set one character.
func PacketSlotsMap(packets map[string]string) (map[string]int64, error) {
	total := 0
	for _, text := range packets {
		total += len(text)
	}
	if total > 4_194_304 {
		return nil, fontError("Virtual packets exceed size bound")
	}
	result := make(map[string]int64, len(packets))
	for slot, packet := range packets {
		header := CharacterHead.FindStringSubmatch(packet)
		if header == nil {
			return nil, fontError("Virtual font packet identity differs")
		}
		num, err := ParseVPLNumber(header[1], header[2])
		if err != nil {
			return nil, err
		}
		if strconv.FormatInt(num, 10) != slot ||
			strings.Count(packet, "(") != strings.Count(packet, ")") || strings.Count(packet, "(CHARACTER ") != 1 {
			return nil, fontError("Virtual font packet identity differs")
		}
		operations := ""
		if match := mapOperations.FindStringSubmatch(packet); match != nil {
			operations = match[1]
		}
		match := setChar.FindStringSubmatch(operations)
		if match == nil {
			return nil, fontError("Unsupported transformed or composite virtual glyph")
		}
		mapped, err := ParseVPLNumber(match[1], match[2])
		if err != nil {
			return nil, err
		}
		result[slot] = mapped
	}
	return result, nil
}
