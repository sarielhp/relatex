package extlinks

import "testing"

func TestValidateWithoutLinks(t *testing.T) {
	if err := CheckRecord("../../..", map[string]any{"block_order": []any{}, "nodes": map[string]any{}}); err != nil {
		t.Fatal(err)
	}
}

func TestProjectWithoutCollection(t *testing.T) {
	if graph, err := ProjectRecord("../../..", map[string]any{"diagnostics": []any{}}, map[string]any{}, nil); graph != nil || err != nil {
		t.Error("a paper without external links projects no graph")
	}
}

func TestMathText(t *testing.T) {
	if got := MathText(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi><mo>&lt;</mo><mn>1</mn></math>`); got != "x<1" {
		t.Errorf("math text %q", got)
	}
	// A square root prints its radical sign, as PaperFrontmatter.math_text reads it.
	if got := MathText(`<math><mfrac><msup><mi>z</mi><mi>k</mi></msup><msqrt><mi>k</mi><mo>!</mo></msqrt></mfrac></math>`); got != "zk√k!" {
		t.Errorf("square root math text %q", got)
	}
}
