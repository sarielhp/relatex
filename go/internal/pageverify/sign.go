package pageverify

// Alphabet is the set of alphabets a letter is in; none is upright. The bits are in the order of the names.
type Alphabet uint8

// The alphabets.
const (
	Blackboard Alphabet = 1 << iota
	Bold
	Caps
	Fraktur
	Italic
	Mono
	Sans
	Script
)

var alphabetNames = []string{"blackboard", "bold", "caps", "fraktur", "italic", "mono", "sans", "script"}

// Sign is a sign of a formula in print or on the page. All places are in ems, the size of the formula's
// letters, y downward; Size is 1 for those letters. Set says which printed character or token it comes
// from: the signs of one stand where its font puts them. Row is the printed page, or 0.
type Sign struct {
	Char                                 string
	Alphabet                             Alphabet
	Left, Right, Top, Bottom, Line, Size float64
	// Start and End are the sides of the box of a sign of the page; a printed sign's box is Left and Right.
	Start, End float64
	Set, Row   int
	Label      bool
	// Behind: a drawing stands before the printed sign.
	Behind bool
	// Squeezed is how the printed line shows that TeX shrank its spaces.
	Squeezed squeeze
	// Font is the printed glyph's font; Drawn is the record of the page's sign.
	Font  string
	Drawn *DrawnSign
}

func (s *Sign) middle() float64 { return float64((s.Top + s.Bottom) / 2) }
func (s *Sign) centre() float64 { return float64((s.Left + s.Right) / 2) }
func (s *Sign) height() float64 { return s.Bottom - s.Top }
func (s *Sign) width() float64  { return s.Right - s.Left }
func (s *Sign) letter() bool    { return isLetter(s.Char) }
func (s *Sign) delimiter() bool { return delimiters[s.Char] }
func (s *Sign) accent() bool    { return accents[s.Char] }
func (s *Sign) arrow() bool     { return s.Char == "→" || s.Char == "←" || s.Char == "↔" }
func (s *Sign) tall() bool      { return s.height() > 1.3*s.Size }

// stand is the line a sign stands on: a letter's baseline; any other is centred a quarter of an em above it.
func (s *Sign) stand() float64 {
	if s.letter() || points[s.Char] {
		return s.Line
	}
	if s.tall() {
		return s.middle() + 0.25
	}
	return s.middle() + float64(0.25*s.Size)
}

// pair is a printed sign and the page's sign it was paired with; [0] is print.
type pair [2]*Sign
