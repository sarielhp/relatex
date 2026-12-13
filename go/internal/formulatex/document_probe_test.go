package formulatex

import (
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

// TestRoundTripDocument runs the round trip on the formulas of RELATEX_FORMULA_DOC (a
// document.json or an export bundle, gzipped or not) and prints the share verified and a few
// formulas of each failure class (a development aid). RELATEX_FORMULA_SAMPLES sets how many.
func TestRoundTripDocument(t *testing.T) {
	path := os.Getenv("RELATEX_FORMULA_DOC")
	if path == "" {
		t.Skip("RELATEX_FORMULA_DOC not set")
	}
	root, _ := filepath.Abs("../../..")
	nodes := documentMath(t, path)
	project := t.TempDir()
	summary := Check(nodes, root, t.TempDir(), command.TeXLiveBin("lualatex"), project)
	fmt.Printf("formulas %d verified %d (%.1f%%) typeset %d in %.1f s\n", summary.Formulas, summary.Verified,
		100*float64(summary.Verified)/float64(max(summary.Formulas, 1)), summary.Typeset, summary.Seconds)
	samples := 2
	if text := os.Getenv("RELATEX_FORMULA_SAMPLES"); text != "" {
		_, _ = fmt.Sscan(text, &samples)
	}
	prefix := keyPrefix(texsandbox.Current(command.TeXLiveBin("lualatex")), root)
	shown := map[string]int{}
	for _, class := range summary.Classes() {
		fmt.Printf("%6d  %s\n", summary.Failures[class], class)
	}
	for _, node := range nodes {
		mathml, _ := node["mathml"].(string)
		probeCache, _ := loadOutcomeCache(project, prefix)
		outcome, _ := probeCache.lookup(mathmlDigest(mathml))
		if outcome.Status != "failed" || shown[outcome.Class] >= samples {
			continue
		}
		shown[outcome.Class]++
		formula, _ := Write(mathml)
		fmt.Printf("\n== %s\n%s\nTeX: %s\nback: %s\n", outcome.Class, mathml, formula.Standalone(), summary.typeset[mathml])
	}
}

func documentMath(t *testing.T, path string) []map[string]any {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	var reader io.Reader = file
	if strings.HasSuffix(path, ".gz") {
		if reader, err = gzip.NewReader(file); err != nil {
			t.Fatal(err)
		}
	}
	value, err := canonjson.Decode(reader)
	if err != nil {
		t.Fatal(err)
	}
	document := value.(map[string]any)
	if payload, ok := document["payload"].(map[string]any); ok {
		document = payload["document"].(map[string]any)
	}
	nodes := []map[string]any{}
	for _, node := range document["nodes"].(map[string]any) {
		if math, ok := node.(map[string]any); ok && math["type"] == "math" {
			nodes = append(nodes, math)
		}
	}
	return nodes
}
