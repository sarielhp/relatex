package pageverify

import "regexp"

// The mathematical italics of newpx and newtx are virtual fonts. Their tables move a letter that hangs to the left out of its box to the
// right, in em (vftovp, MOVERIGHT), and the records of the build have the place of the letter so moved: the f of newpx stands 0.2 em behind
// the beginning of TeX's box (books/0006, "= f(x)").
var movedLetters = []struct {
	font  *regexp.Regexp
	moves map[int]float64
}{
	{regexp.MustCompile(`^zplmi\d*$`), map[int]float64{'f': 0.2}},
	{regexp.MustCompile(`^zplbmi\d*$`), map[int]float64{'f': 0.13}},
	{regexp.MustCompile(`^ntxmi\d*$`), map[int]float64{'f': 0.174, 'j': 0.131}},
	{regexp.MustCompile(`^ntxbmi\d*$`), map[int]float64{'f': 0.194, 'j': 0.211, 'p': 0.153}},
}

// movedRight is by how much, in em, a font sets a letter behind the beginning of its box.
func movedRight(font string, char int) float64 {
	for _, own := range movedLetters {
		if own.font.MatchString(font) {
			return own.moves[char]
		}
	}
	return 0
}
