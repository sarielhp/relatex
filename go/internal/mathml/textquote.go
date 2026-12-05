package mathml

import (
	"regexp"
	"strings"
)

// graveElement is the opening of a MathML token element whose text is one typed backtick (LuaMML's
// spelling of the character in a foreign roman family, books/0007's mathpazo align: the character
// reaches the math list as family 0, slot 96). The attributes may differ from one token to the
// next; the closing tag is checked against the captured name.
var graveElement = regexp.MustCompile("<(mi|mo|mtext)(?:\\s[^>]*)?>`")

// graveToken is one backtick element found in the source: where its opening tag ends, where the
// whole element ends, and the element's name.
type graveToken struct {
	start, content, end int
}

// graveTokens returns the backtick token elements of source in order. An opening tag without its
// exact closing tag, a monospace/verbatim token (TeX disables quote ligatures in typewriter fonts),
// or a math accent operator token (accent="true", stretchy="true", or an <mo> closing </mover>
// such as \Grave{\Grave{G}} in books/0002) is not collapsed.
func graveTokens(source string) []graveToken {
	matches := graveElement.FindAllStringSubmatchIndex(source, -1)
	tokens := make([]graveToken, 0, len(matches))
	for _, match := range matches {
		name := source[match[2]:match[3]]
		content := match[1] - 1 // the backtick ends the match
		openTag := source[match[0]:content]
		if strings.Contains(openTag, `mathvariant="monospace"`) ||
			strings.Contains(openTag, `accent="true"`) ||
			strings.Contains(openTag, `stretchy="true"`) {
			continue
		}
		closing := "</" + name + ">"
		if !strings.HasPrefix(source[content+1:], closing) {
			continue
		}
		end := content + 1 + len(closing)
		if name == "mo" && strings.HasPrefix(strings.TrimLeft(source[end:], " \t\n\r"), "</mover>") {
			continue
		}
		tokens = append(tokens, graveToken{start: match[0], content: content, end: end})
	}
	return tokens
}

// CollapseOpenQuotes writes a run of adjacent grave tokens with matching opening tags as the
// opening quotes TeX's ligature paints: pairs of backticks become the opening double quote and a
// remaining odd token the opening single quote (``` is “ then ‘). Only adjacent tokens with the
// same opening tag form one pair; mismatched tags or non-adjacent tokens keep their own quotes.
func CollapseOpenQuotes(source string) string {
	tokens := graveTokens(source)
	if len(tokens) == 0 {
		return source
	}
	var out strings.Builder
	out.Grow(len(source))
	last := 0
	for index := 0; index < len(tokens); {
		token := tokens[index]
		out.WriteString(source[last:token.start])
		quote := "‘"
		next := index + 1
		if next < len(tokens) && tokens[next].start == token.end &&
			source[token.start:token.content] == source[tokens[next].start:tokens[next].content] {
			quote = "“"
			next++
		}
		out.WriteString(source[token.start:token.content])
		out.WriteString(quote)
		out.WriteString(source[token.content+1 : token.end])
		last = tokens[next-1].end
		index = next
	}
	out.WriteString(source[last:])
	return out.String()
}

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
