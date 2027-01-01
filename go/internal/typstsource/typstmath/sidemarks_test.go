package typstmath

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMarksOfRelationsStandBesideThem(t *testing.T) {
	for _, test := range []struct{ mathml, want string }{
		{`<math display="block"><msub><mo>=</mo><mi>A</mi></msub></math>`, "scripts(=)_A"},
		{`<math><msubsup><mo>≡</mo><mi>x</mi><mi>y</mi></msubsup></math>`, "scripts(equiv)_x^y"},
		{`<math display="block"><msub><mo>∪</mo><mi>A</mi></msub></math>`, "union_A"},
		{`<math display="block"><msub><mi>x</mi><mi>A</mi></msub></math>`, "x_A"},
	} {
		if got := strings.TrimSpace((&MathWriter{}).Convert(test.mathml)); got != test.want {
			t.Errorf("%s = %q, want %q", test.mathml, got, test.want)
		}
	}
}

// overUnder is Typst's own list: measured by the width a sign and its long mark take, over or under it and beside it.
func TestOverUnderSigns(t *testing.T) {
	typst, err := exec.LookPath("typst")
	if err != nil {
		t.Skip("typst is not installed")
	}
	inTable := func(sign rune) bool {
		for _, run := range overUnder {
			if run[0] <= sign && sign <= run[1] {
				return true
			}
		}
		return false
	}
	source := &strings.Builder{}
	source.WriteString("#let probe(s, code) = context { let a = measure($ #s _(a b c d e f) $).width; let b = measure($ scripts(#s)_(a b c d e f) $).width\n" +
		"[#metadata(str(code) + if a < b - 1pt { \"+\" } else { \"-\" }) <p>] }\n")
	signs := []rune{}
	for _, run := range [][2]rune{{0x3a, 0x3e}, {0x2190, 0x22ff}, {0x27c0, 0x27ff}, {0x2900, 0x2aff}} {
		for sign := run[0]; sign <= run[1]; sign++ {
			if sign == ';' {
				continue
			}
			signs = append(signs, sign)
			fmt.Fprintf(source, "#probe(symbol(\"\\u{%x}\"), %d)\n", sign, sign)
		}
	}
	file := filepath.Join(t.TempDir(), "signs.typ")
	if err = os.WriteFile(file, []byte(source.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(typst, "query", file, "<p>", "--field", "value").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, sign := range signs {
		mark := map[bool]string{true: "+", false: "-"}[inTable(sign)]
		if !strings.Contains(string(output), fmt.Sprintf("\"%d%s\"", sign, mark)) {
			t.Errorf("Typst does not agree on U+%04X %c (table: %v)", sign, sign, inTable(sign))
		}
	}
}
