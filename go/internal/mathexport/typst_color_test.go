package mathexport

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
)

func TestTypstCurrentColor(t *testing.T) {
	const strut = `<mspace width="0.000pt" height="0.8em" depth="0.199pt" mathbackground="currentColor"/>`
	const space = `#context l2d-space((0, "pt", false), height: (0.8, "em", false), depth: (0.199, "pt", false), fill: text.fill)`
	for _, tc := range []struct{ name, body, want string }{
		{"AMS limit strut", `<mrow>` + strut + `<mi>x</mi></mrow>`, space + `/**/x`},
		{"rule under a colored parent", `<mstyle mathcolor="red">` + strut + `</mstyle>`,
			`#text(fill: rgb("#ff0000"), $inline(` + space + `)$)`},
		{"background takes local foreground", `<mi mathcolor="blue" mathbackground="currentColor">x</mi>`,
			`#box(fill: rgb("#0000ff"), $inline(#text(fill: rgb("#0000ff"), $inline(x)$))$)`},
		{"background takes surrounding text fill", `<mi mathbackground="currentColor">x</mi>`,
			`#context box(fill: text.fill, $inline(x)$)`},
		{"foreground inherits", `<mi mathcolor="currentColor">x</mi>`, `#context text(fill: text.fill, $inline(x)$)`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := NewTypst().Convert(`<math xmlns="http://www.w3.org/1998/Math/MathML">` + tc.body + `</math>`); got != tc.want {
				t.Errorf("Convert = %q, want %q", got, tc.want)
			}
		})
	}
}

// A nonzero-width version of the book strut makes the inherited ink visible in the SVG.
func TestTypstCurrentColorRuleCompiles(t *testing.T) {
	typst, err := exec.LookPath("typst")
	if err != nil {
		t.Skip("typst is unavailable")
	}
	layout, err := os.ReadFile("../../../lib/relatex/math_layout.typ")
	if err != nil {
		t.Fatal(err)
	}
	formula := NewTypst().Convert(`<math xmlns="http://www.w3.org/1998/Math/MathML">` +
		`<mspace width="0.4em" height="0.8em" depth="0.199pt" mathbackground="currentColor"/></math>`)
	cmd := exec.Command(typst, "compile", "--jobs", "1", "--ignore-system-fonts", "--format", "svg", "-", "-")
	cmd.Stdin = strings.NewReader(string(layout) + "\n#set text(fill: rgb(\"#917caf\"), size: 10pt)\n$" + formula + "$")
	svg, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("typst compile: %v\n%s", err, svg)
	}
	if !bytes.Contains(svg, []byte(`fill="#917caf"`)) {
		t.Error("the rule did not paint with the surrounding text fill")
	}
}

func TestTypstUnknownRuleColorIsRefused(t *testing.T) {
	defer func() {
		failure, ok := recover().(stagefail.Failure)
		if !ok || !strings.Contains(failure.Message, "Unsupported mathematical color") {
			t.Errorf("expected unsupported color failure, got %v", failure)
		}
	}()
	NewTypst().Convert(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mspace mathbackground="currentColour"/></math>`)
}
