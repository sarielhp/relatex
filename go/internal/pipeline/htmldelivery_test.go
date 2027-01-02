package pipeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/stepfold"
)

// TestFoldedDelivery: the setting folds the delivered page alone, the product keeps the one that was checked, and the folded page is
// relatex's own, so that the next conversion replaces it and the setting can be taken back.
func TestFoldedDelivery(t *testing.T) {
	const page = `<html><head></head><body><main><div id="n-1" class="display_math"><math><mi>A</mi><mo>≤</mo><mi>cccccccccccccccccccccccccccccc</mi><mo>=</mo><mi>d</mi><mo>&lt;</mo><mi>B</mi></math></div></main></body></html>`
	paper := t.TempDir()
	c := rootRun(t, paper, paper, "html")
	putFile(t, c.product, "html/index.html", page)
	putFile(t, c.product, "html/chapter-1.html", page)
	putFile(t, c.product, "accessibility.html", page)
	for _, folded := range []bool{true, true, false, true} {
		c.options.FoldSteps = folded
		c.deliver()
		for _, name := range []string{"index.html", "chapter-1.html", "accessibility.html"} {
			data, err := os.ReadFile(filepath.Join(paper, "html", name))
			if err != nil {
				t.Fatal(err)
			}
			want := folded && name != "accessibility.html"
			if got := strings.Contains(string(data), "<div data-steps="); got != want || stepfold.Unfold(string(data)) != page {
				t.Errorf("setting %v, %s: folded %v, its content kept %v", folded, name, got, stepfold.Unfold(string(data)) == page)
			}
		}
	}
	if kept, _ := os.ReadFile(filepath.Join(c.product, "html/index.html")); string(kept) != page {
		t.Error("the product's page was folded")
	}
}

// TestOpenedDelivery: the setting prepares the formulas of the delivered page and puts the script beside it; both go when it is off.
func TestOpenedDelivery(t *testing.T) {
	const page = `<html><head></head><body><main><p><math id="m-1"><mi>A</mi><mo>≤</mo><mi>cccccccccccccccccccccccccccccc</mi><mo>=</mo><mi>d</mi></math>.</p></main></body></html>`
	paper := t.TempDir()
	c := rootRun(t, paper, paper, "html")
	putFile(t, c.product, "html/index.html", page)
	for _, opened := range []bool{true, true, false, true} {
		c.options.OpenFormulas = opened
		c.deliver()
		data, err := os.ReadFile(filepath.Join(paper, "html", "index.html"))
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(string(data), "data-lines-button"); got != opened || stepfold.Close(string(data)) != page {
			t.Errorf("setting %v: prepared %v, its content kept %v", opened, got, stepfold.Close(string(data)) == page)
		}
		if script := isFile(filepath.Join(paper, "html", stepfold.OpenScript)); script != opened {
			t.Errorf("setting %v: the script is there: %v", opened, script)
		}
	}
}
