package theorems

import "testing"

func TestTakeEndMarkTakesThePictureOfAnAuthorsMark(t *testing.T) {
	duck := `#box(image("../figs/duck.svg", width: 10.97pt, alt: "End of proof"))`
	for body, want := range map[string]string{
		"It is correct. " + duck:                       "It is correct.",
		"#enum([One.])\n\n#align(right)[" + duck + "]": "#enum([One.])",
	} {
		if rest, mark := TakeEndMark(body); rest != want || mark != duck {
			t.Errorf("TakeEndMark(%q) = %q, %q", body, rest, mark)
		}
	}
	picture := `See #box(image("../figs/duck.svg", width: 10.97pt, alt: "A duck"))`
	if rest, mark := TakeEndMark(picture); rest != picture || mark != "" {
		t.Errorf("a picture that is no end mark was taken: %q, %q", rest, mark)
	}
}
