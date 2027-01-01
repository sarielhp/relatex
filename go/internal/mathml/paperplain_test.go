package mathml

import "testing"

func TestPaperAllowsPlainMark(t *testing.T) {
	const source = `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi mathvariant="normal" data-relatex-plain="true">X</mi></math>`
	if failure := mathFailure(func() { ParsePaper(source) }); failure != "" {
		t.Fatalf("ParsePaper rejected plain mark: %s", failure)
	}
	const marked = `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi data-relatex-plain="true">X</mi></math>`
	const want = "Unsupported MathML attribute: data-relatex-plain"
	if failure := mathFailure(func() { Parse(marked) }); failure != want {
		t.Fatalf("Parse failure = %q, want %q", failure, want)
	}
}
