package pipeline

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/sarielhp/relatex/internal/split"
	"github.com/sarielhp/relatex/internal/stepfold"
)

// htmlDelivery adds what belongs beside the reading page: a split book's contents page and chapter
// files over the whole page, and the accessibility report.
func (c *conversion) htmlDelivery(product, staged string) {
	if contents := filepath.Join(product, SplitDirectory, split.ContentsName); isFile(contents) {
		publishSplit(filepath.Join(product, SplitDirectory), staged)
	}
	if report := filepath.Join(product, "accessibility.html"); isFile(report) {
		copyFile(report, filepath.Join(staged, "accessibility.html"), 0o644)
	}
	c.pageOptions(staged)
}

// pageOptions folds the long derivations of the delivered pages (decision 296) and prepares their long formulas to open on lines of
// their own (decision 297), as the user asks. The product keeps the page that was checked; a page that cannot be changed and given
// back is delivered as it is.
func (c *conversion) pageOptions(staged string) {
	if !c.options.FoldSteps && !c.options.OpenFormulas {
		return
	}
	pages, err := filepath.Glob(filepath.Join(staged, "*.html"))
	if err != nil {
		fail("%v", err)
	}
	opened := 0
	for _, path := range pages {
		if filepath.Base(path) == "accessibility.html" {
			continue
		}
		if c.options.FoldSteps {
			changePage(path, "derivations", stepfold.Fold)
		}
		if c.options.OpenFormulas {
			opened += changePage(path, "formulas", stepfold.Open)
		}
	}
	if opened == 0 {
		return
	}
	if err := os.WriteFile(filepath.Join(staged, stepfold.OpenScript), stepfold.OpenScriptText, 0o644); err != nil {
		fail("%v", err)
	}
}

// changePage writes what change makes of a page, and gives the number of places it changed.
func changePage(path, what string, change func(string) (string, int, error)) int {
	page, err := os.ReadFile(path)
	if err != nil {
		fail("%v", err)
	}
	changed, count, err := change(string(page))
	if err != nil {
		fmt.Fprintf(os.Stderr, "The %s of %s stay as they are: %v\n", what, filepath.Base(path), err)
	}
	if count == 0 {
		return 0
	}
	if err := os.WriteFile(path, []byte(changed), 0o644); err != nil {
		fail("%v", err)
	}
	return count
}
