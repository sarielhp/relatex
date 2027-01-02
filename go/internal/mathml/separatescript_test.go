package mathml

import "testing"

func TestSeparateScriptLetters(t *testing.T) {
	for name, test := range map[string]struct {
		source string
		want   []string
	}{
		"two script letters":   {`<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝓍𝒜</mi></math>`, []string{"𝓍", "𝒜"}},
		"the base of a script": {`<math xmlns="http://www.w3.org/1998/Math/MathML"><msub><mi>𝒜ℬ</mi><mn>1</mn></msub></math>`, []string{"𝒜", "ℬ", "1"}},
		"one letter":           {`<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝒜</mi></math>`, nil},
		"a name":               {`<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>rank</mi></math>`, nil},
		"a mixed word":         {`<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝒜x</mi></math>`, nil},
	} {
		root := ParsePaper(test.source)
		changed := SeparateScriptLetters(root)
		if changed != (test.want != nil) {
			t.Errorf("%s: changed %v", name, changed)
		}
		tokens := rowTokens(root, true)
		for index, text := range test.want {
			if len(tokens) != len(test.want) || tokens[index].string() != text {
				t.Errorf("%s: %d tokens, want %v", name, len(tokens), test.want)
				break
			}
		}
	}
}
