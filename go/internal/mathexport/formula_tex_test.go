package mathexport

import (
	"strings"
	"testing"
)

func TestAnnotationOfAgreesWithTheRecordForm(t *testing.T) {
	for _, status := range []string{"", "verified", "failed"} {
		for _, environment := range []string{"", "align*"} {
			node := map[string]any{"formula_tex": map[string]any{"text": "x & =1", "environment": environment}}
			authorText := ""
			if status != "" {
				authorText = "\\myx=1"
				node["tex"] = map[string]any{"status": status, "text": authorText}
			}
			if got, want := AnnotationOf(status, authorText, "x & =1", environment), AnnotationTeX(node); got != want {
				t.Errorf("AnnotationOf(%q, %q) = %q, the record form %q", status, environment, got, want)
			}
		}
	}
}

func TestAnnotationTeXPrefersTheAuthor(t *testing.T) {
	formula := map[string]any{"text": "x & =1", "environment": "align*"}
	node := map[string]any{"formula_tex": formula}
	if got := AnnotationTeX(node); got != "\\begin{align*}\nx & =1\n\\end{align*}" {
		t.Errorf("AnnotationTeX = %q", got)
	}
	node["tex"] = map[string]any{"status": "verified", "text": "\\myx=1"}
	if got := AnnotationTeX(node); got != "\\myx=1" {
		t.Errorf("AnnotationTeX with author TeX = %q", got)
	}
	node["tex"] = map[string]any{"status": "failed", "text": "\\myx=1"}
	if got := AnnotationTeX(node); !strings.HasPrefix(got, "\\begin{align*}") {
		t.Errorf("AnnotationTeX with failed author TeX = %q", got)
	}
	if got := AnnotationTeX(map[string]any{}); got != "" {
		t.Errorf("AnnotationTeX without TeX = %q", got)
	}
}

func TestProjectFormulaAnnotatesFormulaTeX(t *testing.T) {
	root := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝑥</mi></math>`)
	html := ProjectFormula(root, map[string]any{"formula_tex": map[string]any{"text": "x"}}, nil)
	if !strings.Contains(html, `<annotation encoding='application/x-tex'>x</annotation>`) {
		t.Errorf("ProjectFormula = %s", html)
	}
}
