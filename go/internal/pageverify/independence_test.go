package pageverify_test

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// A verifier must not repeat the converter's mistakes: it shares no code with what makes the document or an
// output, neither directly nor through another package.
func TestSharesNoCodeWithTheConverter(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "github.com/sarielhp/relatex/internal/pageverify",
		"github.com/sarielhp/relatex/internal/pageverify/pagetext").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	deps := strings.Fields(string(out))
	banned := []string{"mathexport", "mathml", "html", "htmlkit", "paperdoc", "papersource", "formulatex", "tablemodel", "typstsource", "epub", "pdftag"}
	for _, dep := range deps {
		name, ok := strings.CutPrefix(dep, "github.com/sarielhp/relatex/internal/")
		if !ok {
			continue
		}
		if first, _, _ := strings.Cut(name, "/"); slices.Contains(banned, first) {
			t.Errorf("pageverify depends on %s", dep)
		}
	}
	if !slices.Contains(deps, "github.com/sarielhp/relatex/internal/pageverify") {
		t.Error("go list did not list the package")
	}
}
