package drawings

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/mathexport"
)

// saying puts pieces into words that can be read aloud, with no mark-up and no sign a voice would skip.
type saying struct {
	alphabets bool // a script letter is said to be one
	out       strings.Builder
	err       error
}

// say puts the words of an object or a label into plain text. A sign that is not known is an error.
func say(pieces []Piece, alphabets bool) (string, error) {
	voice := saying{alphabets: alphabets}
	voice.pieces(pieces)
	if voice.err != nil {
		return "", voice.err
	}
	text := strings.Join(strings.Fields(voice.out.String()), " ")
	if strings.Contains(text, "??") || strings.Contains(text, "[?]") {
		return "", errors.New("a reference in it has no number yet")
	}
	for _, pair := range [][2]string{{" )", ")"}, {" ,", ","}, {" ;", ";"}, {"( ", "("}, {" .", "."}, {" ]", "]"}, {"[ ", "["}, {" :", ":"}} {
		text = strings.ReplaceAll(text, pair[0], pair[1])
	}
	return strings.TrimSpace(strings.TrimRight(text, ",.;")), nil
}

func blank(pieces []Piece) bool {
	for _, piece := range pieces {
		if strings.TrimSpace(piece.Text) != "" || piece.Text == "" {
			return false
		}
	}
	return true
}

func (s *saying) fail(format string, values ...any) {
	if s.err == nil {
		s.err = fmt.Errorf(format, values...)
	}
}

func (s *saying) word(word string) { s.out.WriteString(" " + word + " ") }

func (s *saying) pieces(pieces []Piece) {
	for _, piece := range pieces {
		s.piece(&piece)
	}
}

func (s *saying) piece(piece *Piece) {
	switch {
	case piece.Unknown != "":
		s.fail("the sign %s has no known character", piece.Unknown)
	case piece.Sub != nil:
		s.script("sub", piece.Sub)
	case piece.Sup != nil:
		s.above(piece.Sup)
	case piece.Top != nil || piece.Bottom != nil:
		s.fraction(piece)
	case piece.Root != nil:
		if len(piece.Degree) > 0 {
			s.fail("a root with a degree")
		}
		s.word("the square root of")
		s.pieces(piece.Root)
	case piece.On != nil:
		s.accent(piece)
	case piece.Rows != nil:
		s.rows(piece.Rows)
	case piece.Over != nil:
		s.marked(piece.Over, "bar")
	case piece.Under != nil:
		s.marked(piece.Under, "underlined")
	default:
		s.letters(piece.Text)
	}
}

// above says what stands as an exponent: a star and a prime have words of their own.
func (s *saying) above(pieces []Piece) {
	if len(pieces) == 1 {
		switch strings.TrimSpace(pieces[0].Text) {
		case "∗", "*":
			s.word("star")
			return
		case "′", "'":
			s.word("prime")
			return
		case "′′", "″":
			s.word("double prime")
			return
		case "−1", "-1":
			s.word("inverse")
			return
		}
	}
	s.script("super", pieces)
}

func (s *saying) script(kind string, pieces []Piece) {
	inner, err := say(pieces, s.alphabets)
	if err != nil {
		s.fail("%w", err)
		return
	}
	s.word(kind)
	s.word(inner)
	if strings.Contains(inner, " ") {
		s.word("end " + kind)
	}
}

func (s *saying) fraction(piece *Piece) {
	top, err := say(piece.Top, s.alphabets)
	if err != nil {
		s.fail("%w", err)
	}
	bottom, err := say(piece.Bottom, s.alphabets)
	if err != nil {
		s.fail("%w", err)
	}
	s.word(top + " over " + bottom)
}

var accentWords = map[string]string{"˜": "tilde", "~": "tilde", "̃": "tilde", "ˆ": "hat", "^": "hat", "̂": "hat", "¯": "bar", "‾": "bar", "̄": "bar",
	"˙": "dot", "̇": "dot", "¨": "double dot", "̈": "double dot", "ˇ": "check", "̌": "check", "⃗": "vector", "→": "vector", "˘": "breve", "̆": "breve", "˚": "ring", "̊": "ring"}

func (s *saying) accent(piece *Piece) {
	if len(piece.Accent) != 1 || len(piece.Below) > 0 {
		s.fail("an accent of more than one sign")
		return
	}
	word, known := accentWords[strings.TrimSpace(piece.Accent[0].Text)]
	if !known {
		s.fail("the accent %q has no word", piece.Accent[0].Text+piece.Accent[0].Unknown)
		return
	}
	s.marked(piece.On, word)
}

// rows says the rows of a matrix one above the other.
func (s *saying) rows(rows [][]Piece) {
	said := make([]string, len(rows))
	for index, row := range rows {
		text, err := say(row, s.alphabets)
		if err != nil {
			s.fail("%w", err)
			return
		}
		said[index] = text
	}
	s.word(strings.Join(said, " above "))
}

// marked says a mark that stands over or under something: "X bar", and for more than one sign where the mark begins and ends.
func (s *saying) marked(pieces []Piece, mark string) {
	inner, err := say(pieces, s.alphabets)
	if err != nil {
		s.fail("%w", err)
		return
	}
	if !strings.Contains(inner, " ") {
		s.word(inner)
		s.word(mark)
		return
	}
	s.word("begin " + mark)
	s.word(inner)
	s.word("end " + mark)
}

// signWords are the signs of diagrams that have no name in formulas yet; the others are read by mathexport's names.
var signWords = map[rune]string{
	'⊠': "box times", '◦': "ring", '⊃': "superset of", '⊇': "superset of or equal to", '⊔': "disjoint union", '∐': "coproduct", '⨿': "disjoint union",
	'\\': "set minus", '↦': "maps to", '⇒': "implies", '≅': "isomorphic to", '≃': "equivalent to", '≡': "identical to", '⋈': "bowtie", '≀': "upright tilde",
	'⋊': "semidirect product", '⋉': "semidirect product", '!': "shriek", '□': "box", '△': "triangle", '▷': "triangle", '◁': "triangle", '≔': "defined as",
	'↪': "hooked arrow", '↠': "two-headed arrow", '⨁': "direct sum", '⨂': "tensor product", '⋃': "union", '⋂': "intersection", '∷': "double colon",
}

func signWord(sign rune) (string, bool) {
	if word, known := signWords[sign]; known {
		return word, true
	}
	return mathexport.SignWord(string(sign))
}

// plainMarks may stand in the text as they are: a voice pauses there or reads them.
const plainMarks = " ,.;:()[]/-–’'?&%"

// built are signs that fonts put together from parts, as they stand in the recorded words, and three dots.
var built = strings.NewReplacer("µ", "μ", "▷◁", "⋈", "∼=", "≅", "...", "…", "⋅⋅⋅", "…", "···", "…", "′′", "″", "::", "∷", ":=", "≔")

func (s *saying) letters(text string) {
	for _, sign := range built.Replace(text) {
		if s.alphabets {
			s.alphabet(sign)
		}
		sign = plainLetter(sign)
		switch {
		case unicode.IsLetter(sign) || unicode.IsDigit(sign) || strings.ContainsRune(plainMarks, sign):
			s.out.WriteRune(sign)
		case sign == '\u00a0':
			s.out.WriteByte(' ')
		case sign == '\u2061' || sign == '\u200b':
		default:
			word, known := signWord(sign)
			if !known {
				s.fail("the sign %q has no word", string(sign))
				return
			}
			s.word(word)
		}
	}
}

// alphabet says which alphabet a letter is of, where that tells two names apart.
func (s *saying) alphabet(sign rune) {
	switch {
	case sign >= 0x1D49C && sign <= 0x1D503 || strings.ContainsRune("ℬℰℱℋℐℒℳℛ", sign):
		s.out.WriteString(" script ")
	case sign >= 0x1D504 && sign <= 0x1D537 || sign >= 0x1D56C && sign <= 0x1D59F || strings.ContainsRune("ℭℌℑℜℨ", sign):
		s.out.WriteString(" Fraktur ")
	case sign >= 0x1D538 && sign <= 0x1D56B || strings.ContainsRune("ℂℍℕℙℚℝℤ", sign):
		s.out.WriteString(" blackboard ")
	case sign >= 0x1D400 && sign <= 0x1D433:
		s.out.WriteString(" bold ")
	}
}

// plainLetter is the letter behind a mathematical alphabet's (bold, italic, script), a blackboard letter's own included.
func plainLetter(sign rune) rune {
	switch {
	case sign >= 0x1D400 && sign <= 0x1D6A3:
		at := (sign - 0x1D400) % 52
		if at < 26 {
			return 'A' + at
		}
		return 'a' + at - 26
	case sign >= 0x1D6A8 && sign <= 0x1D7CB:
		return greekLetters[(sign-0x1D6A8)%58]
	case sign >= 0x1D7CE && sign <= 0x1D7FF:
		return '0' + (sign-0x1D7CE)%10
	}
	if letter, known := scriptLetters[sign]; known {
		return letter
	}
	return sign
}

// greekLetters are the 58 signs of one mathematical Greek alphabet, in Unicode's order.
var greekLetters = []rune("ΑΒΓΔΕΖΗΘΙΚΛΜΝΞΟΠΡϴΣΤΥΦΧΨΩ∇αβγδεζηθικλμνξοπρςστυφχψω∂ϵϑϰϕϱϖ")

var scriptLetters = map[rune]rune{'ℬ': 'B', 'ℰ': 'E', 'ℱ': 'F', 'ℋ': 'H', 'ℐ': 'I', 'ℒ': 'L', 'ℳ': 'M', 'ℛ': 'R', 'ℯ': 'e', 'ℊ': 'g', 'ℴ': 'o', 'ℭ': 'C', 'ℌ': 'H', 'ℑ': 'I',
	'ℜ': 'R', 'ℨ': 'Z', 'ℎ': 'h', 'ℓ': 'l', 'ℂ': 'C', 'ℍ': 'H', 'ℕ': 'N', 'ℙ': 'P', 'ℚ': 'Q', 'ℝ': 'R', 'ℤ': 'Z'}
