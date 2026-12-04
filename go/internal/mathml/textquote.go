package mathml

import "strings"

// UnescapeTextQuotes writes a &quot; entity in an element's character data as the quote
// character it denotes. LuaMML escapes every double quote it writes though character data needs
// no escaping, and a document that keeps &quot; prints the six characters where TeX printed one
// quote (papers/1176's \text{"-"}). A quote in an attribute value stays escaped: unescaped, it
// would end the value.
func UnescapeTextQuotes(source string) string {
	if !strings.Contains(source, "&quot;") {
		return source
	}
	var out strings.Builder
	out.Grow(len(source))
	inTag, quote := false, byte(0)
	for i := 0; i < len(source); {
		character := source[i]
		switch {
		case inTag && quote != 0:
			if character == quote {
				quote = 0
			}
		case inTag && (character == '"' || character == '\''):
			quote = character
		case inTag && character == '>':
			inTag = false
		case !inTag && character == '<':
			inTag = true
		case !inTag && strings.HasPrefix(source[i:], "&quot;"):
			out.WriteByte('"')
			i += len("&quot;")
			continue
		}
		out.WriteByte(character)
		i++
	}
	return out.String()
}
