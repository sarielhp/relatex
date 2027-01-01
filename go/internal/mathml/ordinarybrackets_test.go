// suite: unit
package mathml

import "testing"

func TestBracketsThatAreLettersHaveNoRoom(t *testing.T) {
	source := `<math><mi>X</mi><mo>(</mo><mi>a</mi><mo stretchy="false">)</mo></math>`
	want := `<math><mi>X</mi><mo lspace="0" rspace="0" stretchy="false">(</mo><mi>a</mi><mo stretchy="false">)</mo></math>`
	if got := Rewrite(source); got != want {
		t.Errorf("got %s", got)
	}
}
