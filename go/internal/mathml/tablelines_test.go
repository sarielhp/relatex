package mathml

import "testing"

func TestADoubleLineIsNoLineOfAFrame(t *testing.T) {
	for _, one := range []struct {
		attribute, list string
		known           bool
	}{{"columnlines", "none double solid", true}, {"rowlines", "double", true}, {"frame", "solid", true}, {"frame", "double", false}, {"rowlines", "triple", false}} {
		if KnownLines(one.attribute, one.list) != one.known {
			t.Errorf("%s=%q: known %t", one.attribute, one.list, !one.known)
		}
	}
	if lines := TableLinesOf("", "", "double", 2, 2); lines.Any() {
		t.Errorf("a frame of double lines is drawn: %+v", lines)
	}
}
