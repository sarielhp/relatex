package typstsource

import "testing"

// Every mathematical italic Greek character decomposes to the Greek character it styles, including the block's
// tail after omega (∂ϵϑϰϕϱϖ), nabla and capital theta symbol (papers6/0519, papers5/1407, papers/0182).
func TestMathItalicGreekDecomposesToItsGreekCharacter(t *testing.T) {
	want := "ΑΒΓΔΕΖΗΘΙΚΛΜΝΞΟΠΡϴΣΤΥΦΧΨΩ∇αβγδεζηθικλμνξοπρςστυφχψω∂ϵϑϰϕϱϖ"
	index := 0
	for _, char := range want {
		code := rune(greekItalic + index)
		if got := decompose(string(code)); got != [2]string{"", string(char)} {
			t.Errorf("decompose(U+%X) = %q, want %q", code, got, string(char))
		}
		index++
	}
	if index != 58 {
		t.Fatalf("the block has 58 characters, the test %d", index)
	}
}

// The writer prints these symbols, not the accented small letters that follow omega in the Greek block.
func TestMathItalicPhiEpsilonPartialConvert(t *testing.T) {
	cases := map[string]string{
		`<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝜙</mi></math>`: "ϕ",
		`<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝜖</mi></math>`: "ϵ",
		`<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝜕</mi></math>`: "∂",
		`<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝜗</mi></math>`: "ϑ",
	}
	for mathml, want := range cases {
		got := (&mathWriter{}).convert(mathml)
		if got != want && got != mathNames[want] {
			t.Errorf("convert(%s) = %q, want %q or its name", mathml, got, want)
		}
	}
}
