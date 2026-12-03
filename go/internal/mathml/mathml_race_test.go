package mathml

import (
	"strings"
	"sync"
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
)

const raceFormula = `<math xmlns="http://www.w3.org/1998/Math/MathML" display="block">` +
	`<mtable class="align"><mtr><mtd intent=":equation-label"><mtext>(1)</mtext></mtd>` +
	`<mtd><mi>𝑥</mi><mo>=</mo><mfrac><mn>1</mn><mn>2</mn></mfrac></mtd></mtr></mtable></math>`

const raceHbar = `<math><mrow><mi mathvariant="normal">¯</mi><mspace width="-0.167em"/><mi>ℎ</mi></mrow></math>`

func mathFailure(run func()) (message string) {
	defer func() {
		recovered := recover()
		failure, ok := recovered.(stagefail.Failure)
		if recovered != nil && !ok {
			panic(recovered)
		}
		message = failure.Message
	}()
	run()
	return ""
}

func TestParseNormalizeAndProject(t *testing.T) {
	root := Parse(raceFormula)
	if root == nil || root.Name != "math" || len(root.Named("mtable")) != 1 {
		t.Fatalf("root = %+v", root)
	}
	row := root.Row(1)
	if row == nil || len(row.Elements()) != 2 {
		t.Fatalf("row = %+v", row)
	}
	if got := LabelText(row.Elements()[0]); got != "(1)" {
		t.Errorf("LabelText = %q", got)
	}
	if got := CollapseHbar(raceHbar); got != `<math><mi mathvariant="normal">ℏ</mi></math>` {
		t.Errorf("CollapseHbar = %q", got)
	}
	operator := `<math><mover><mo>𝑝</mo><mo>→</mo></mover></math>`
	if got := LetterIdentifiers(operator); got != `<math><mover><mi>𝑝</mi><mo>→</mo></mover></math>` {
		t.Errorf("LetterIdentifiers = %q", got)
	}
	if empty := Parse(`<math xmlns="http://www.w3.org/1998/Math/MathML"/>`); len(empty.Children) != 0 {
		t.Errorf("empty math children = %+v", empty.Children)
	}
}

func TestConcurrentParseAndProjection(t *testing.T) {
	const workers = 8
	var wait sync.WaitGroup
	for range workers {
		wait.Go(func() {
			root := Parse(raceFormula)
			if root == nil || root.Name != "math" || root.Row(1) == nil {
				t.Errorf("Parse = %+v", root)
				return
			}
			paper := ParsePaper(raceFormula)
			if paper == nil || len(paper.Named("mtable")) != 1 {
				t.Errorf("ParsePaper = %+v", paper)
				return
			}
			if got := CollapseHbar(raceHbar); !strings.Contains(got, "ℏ") {
				t.Errorf("CollapseHbar = %q", got)
			}
			if got := LetterIdentifiers(`<math><mo>𝜇</mo></math>`); got != `<math><mi>𝜇</mi></math>` {
				t.Errorf("LetterIdentifiers = %q", got)
			}
		})
	}
	wait.Wait()
}

func TestMalformedMathIsRefused(t *testing.T) {
	namespace := `xmlns="http://www.w3.org/1998/Math/MathML"`
	cases := map[string]string{
		"Invalid MathML":                          `<math ` + namespace + `><mi>x</mi>`,
		"Expected a MathML root":                  "",
		"Nested MathML root":                      `<math ` + namespace + `><math ` + namespace + `/></math>`,
		"Unsupported MathML element: foo":         `<math ` + namespace + `><foo/></math>`,
		"Unsupported MathML attribute: bogus":     `<math ` + namespace + ` bogus="1"/>`,
		"MathML declarations are forbidden":       `<!DOCTYPE math><math ` + namespace + `/>`,
		"MathML control characters are forbidden": `<math ` + namespace + `><mi>` + "\x00" + `</mi></math>`,
	}
	for want, source := range cases {
		if got := mathFailure(func() { Parse(source) }); !strings.Contains(got, want) {
			t.Errorf("Parse(%q) failure = %q, want %q", source, got, want)
		}
	}
	deep := `<math ` + namespace + `>` + strings.Repeat("<mrow>", MaxDepth+1) + "<mi>x</mi>" +
		strings.Repeat("</mrow>", MaxDepth+1) + "</math>"
	if got := mathFailure(func() { Parse(deep) }); got != "MathML depth limit" {
		t.Errorf("deep formula failure = %q", got)
	}
}
