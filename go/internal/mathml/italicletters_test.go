package mathml

import "testing"

func TestItalicLettersOfAnUnknownFont(t *testing.T) {
	const plain = ` mathvariant="normal" data-relatex-plain="true"`
	italic, upright := LetterStyle{Italic: true}, LetterStyle{}
	bold := LetterStyle{Italic: true, Bold: true}
	letters := func(text string, styles ...LetterStyle) []PrintedLetter {
		found := []PrintedLetter{}
		for index, letter := range []rune(text) {
			found = append(found, PrintedLetter{Text: string(letter), Style: styles[min(index, len(styles)-1)]})
		}
		return found
	}
	for _, test := range []struct {
		name, source, want string
		printed            []PrintedLetter
	}{
		{"a variable", `<mi` + plain + `>p</mi><mo>&gt;</mo><mn>3</mn>`, `<mi>p</mi><mo>&gt;</mo><mn>3</mn>`, letters("p>3", italic, upright)},
		{"a variable and an upright letter", `<mi` + plain + `>b</mi><mi mathvariant="normal">b</mi>`, `<mi>b</mi><mi mathvariant="normal">b</mi>`, letters("bb", italic, upright)},
		{"the letters of an upright font", `<mi` + plain + `>p</mi>`, "", letters("p", upright)},
		{"a bold letter is another style", `<mi` + plain + `>p</mi>`, "", letters("p", bold)},
		{"a name", `<mi mathvariant="normal">best</mi>`, `<mi>𝑏𝑒𝑠𝑡</mi>`, letters("best", italic)},
		{"a name of an upright font", `<mi mathvariant="normal">best</mi>`, "", letters("best", upright)},
		{"a name half upright", `<mi mathvariant="normal">best</mi>`, "", letters("best", italic, upright)},
		{"a name beside a letter that is not printed", `<mi mathvariant="normal">best</mi><mi>x</mi>`, `<mi>𝑏𝑒𝑠𝑡</mi><mi>x</mi>`, letters("best", italic)},
		{"a name printed in both", `<mi mathvariant="normal">if</mi><mi>x</mi>`, "", letters("ifif", italic, italic, upright)},
		{"other letters in print, all prints italic", `<mi` + plain + `>p</mi><mi>x</mi>`, `<mi>p</mi><mi>x</mi>`, letters("pxyp", italic)},
		{"other letters in print, one upright", `<mi` + plain + `>p</mi><mi>x</mi>`, "", letters("pxyp", italic, italic, italic, upright)},
		{"more letters than prints", `<mi` + plain + `>p</mi><mi` + plain + `>p</mi>`, "", letters("p", italic)},
	} {
		root := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML">` + test.source + `</math>`)
		changed := ItalicLetters(root, test.printed)
		want := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML">` + cmpOr(test.want, test.source) + `</math>`)
		if changed != (test.want != "") || !sameTree(root, want) {
			t.Errorf("%s: changed %v", test.name, changed)
		}
	}
}

func cmpOr(text, other string) string {
	if text == "" {
		return other
	}
	return text
}

func sameTree(a, b *Node) bool {
	if a.Name != b.Name || a.string() != b.string() || a.Attr("mathvariant") != b.Attr("mathvariant") || a.Attr("data-relatex-plain") != b.Attr("data-relatex-plain") || len(a.Elements()) != len(b.Elements()) {
		return false
	}
	for index, child := range a.Elements() {
		if !sameTree(child, b.Elements()[index]) {
			return false
		}
	}
	return true
}
