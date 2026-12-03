package mathml

import (
	"regexp"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/mathtokens"
)

// letterOperator is one LuaMML operator token: its attributes and its text.
var letterOperator = regexp.MustCompile(`<mo(?: [^<>]*)?>([^<>]+)</mo>`)

// LetterIdentifiers writes an operator token whose text is one mathematical letter (𝑝, 𝜇, 𝔼) as
// an identifier. LuaMML writes the nucleus of a \mathop or \mathrel atom as <mo>, so
// \stackrel{\rightarrow}{p} (\mathrel{\mathop{p}\limits^{\rightarrow}}) reads
// <mover><mo lspace="0.278em" ...>𝑝</mo>...: an italic letter in an operator, which no MathML
// reader sets italic. The letter keeps its character; the atom's class spacing and movablelimits
// go with the operator (papers3/0782). Operators such as ∑, → and + are no letters and stay.
func LetterIdentifiers(source string) string {
	if !letterOperator.MatchString(source) {
		return source
	}
	return letterOperator.ReplaceAllStringFunc(source, func(token string) string {
		text := letterOperator.FindStringSubmatch(token)[1]
		character, size := utf8.DecodeRuneInString(text)
		if size != len(text) || character == utf8.RuneError {
			return token
		}
		if _, _, letter := mathtokens.DecodeAlphabet(character); !letter {
			return token
		}
		return "<mi>" + text + "</mi>"
	})
}
