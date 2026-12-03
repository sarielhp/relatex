package ojson

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// ToS is Ruby's to_s (string interpolation) of a JSON value: nil is empty, a string itself,
// an array or object its inspect.
func ToS(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case []any, map[string]any:
		return Inspect(value)
	}
	return scalar(value)
}

// Inspect is Ruby 3.3's inspect of a JSON value: {"a"=>1, "b"=>[nil, true]}.
func Inspect(value any) string {
	switch typed := value.(type) {
	case nil:
		return "nil"
	case string:
		return InspectString(typed)
	case []any:
		parts := make([]string, len(typed))
		for index, item := range typed {
			parts[index] = Inspect(item)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for index, key := range keys {
			parts[index] = InspectString(key) + "=>" + Inspect(typed[key])
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return scalar(value)
}

func scalar(value any) string {
	switch typed := value.(type) {
	case bool:
		return strconv.FormatBool(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case canonjson.Integer:
		return string(typed)
	}
	text, err := canonjson.Marshal(value)
	if err != nil {
		stagefail.Fail("%v", err)
	}
	return string(text)
}

// InspectString is Ruby's String#inspect for a UTF-8 string.
func InspectString(text string) string { return `"` + escaped(text, false) + `"` }

// DumpString is Ruby's String#dump: non-ASCII characters as \u escapes.
func DumpString(text string) string { return `"` + escaped(text, true) + `"` }

func escaped(text string, dump bool) string {
	var builder strings.Builder
	for index, character := range text {
		switch {
		case character == utf8.RuneError && !strings.HasPrefix(text[index:], "\uFFFD"):
			fmt.Fprintf(&builder, `\x%02X`, text[index]) // an invalid byte
		case character == '"' || character == '\\':
			builder.WriteByte('\\')
			builder.WriteRune(character)
		case character == '#' && index+1 < len(text) && strings.IndexByte("{$@", text[index+1]) >= 0:
			builder.WriteString(`\#`)
		case character < 0x20 || character == 0x7f:
			builder.WriteString(controlEscape(character, dump))
		case character >= 0x80 && (dump || !printable(character)):
			builder.WriteString(unicodeEscape(character))
		default:
			builder.WriteRune(character)
		}
	}
	return builder.String()
}

// controlEscape is how inspect writes a control character of a UTF-8 string (\u0000) and how
// dump writes it (\x00); both use the named escapes.
func controlEscape(character rune, dump bool) string {
	names := map[rune]string{'\n': `\n`, '\t': `\t`, '\r': `\r`, '\f': `\f`, '\v': `\v`, '\b': `\b`, '\a': `\a`, 0x1b: `\e`}
	if name, ok := names[character]; ok {
		return name
	}
	if dump {
		return fmt.Sprintf(`\x%02X`, character)
	}
	return fmt.Sprintf(`\u%04X`, character)
}

func unicodeEscape(character rune) string {
	if character > 0xFFFF {
		return fmt.Sprintf(`\u{%X}`, character)
	}
	return fmt.Sprintf(`\u%04X`, character)
}

// printable is Onigmo's print class as String#inspect uses it on UTF-8: everything assigned
// except the line and paragraph separators (control characters are escaped before).
func printable(character rune) bool {
	if unicode.Is(unicode.Zl, character) || unicode.Is(unicode.Zp, character) {
		return false
	}
	return unicode.In(character, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S, unicode.Zs, unicode.Cf, unicode.Co)
}
