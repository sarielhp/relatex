package pageverify

import "testing"

func TestALetterMovedInItsBox(t *testing.T) {
	for _, one := range []struct {
		font string
		char int
		want float64
	}{{"zplmi", 'f', 0.2}, {"zplmi1", 'f', 0.2}, {"ntxbmi7", 'j', 0.211}, {"zplmi", 'x', 0}, {"zplmia", 'f', 0}, {"cmmi10", 'f', 0}} {
		if got := movedRight(one.font, one.char); got != one.want {
			t.Errorf("%c of %s: %v, not %v", one.char, one.font, got, one.want)
		}
	}
}
