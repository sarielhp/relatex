package sourcefonts

import (
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/fontbinding"
)

func glueRow(size, space, shrink float64) any {
	return map[string]any{"size_sp": size, "parameters": map[string]any{"space": space, "space_shrink": shrink, "quad": size}}
}

// A face's glue differs by where TeX set it (ragged2e's fixed space at its first selection, the font's own shrinkable
// glue after \justifying, papers3/0523; a space factor's): its minimum is the least glue TeX set, per size and overall.
func TestWordSpacingIsTheLeastGlueTeXSet(t *testing.T) {
	out, err := exec.Command("kpsewhich", "lmroman12-regular.otf").Output()
	path := strings.TrimSpace(string(out))
	if err != nil || path == "" {
		t.Skip("lmroman12-regular.otf not found")
	}
	font := OpenFont(path, "")
	fixed := glueRow(786432, 256377, 0)
	own := glueRow(786432, 256377, 85459)
	larger := glueRow(943718, 307652, 0) // only the fixed space at this size
	spacing := wordSpacing(font, []any{fixed, own, larger})
	if spacing == nil {
		t.Fatal("no spacing for observations that differ")
	}
	minimum := spacing["minimum_word_space_em"].(float64)
	if math.Abs(minimum-(256377.0-85459.0)/786432.0) > 1e-9 {
		t.Errorf("minimum = %v, want the shrinkable glue's", minimum)
	}
	bySize, ok := spacing["minimum_word_space_by_size_em"].(map[string]any)
	if !ok || len(bySize) != 2 || bySize["786432"] != minimum {
		t.Errorf("by size = %v", spacing["minimum_word_space_by_size_em"])
	}
	one := wordSpacing(font, []any{own})
	if _, has := one["minimum_word_space_by_size_em"]; has {
		t.Errorf("one glue has no per-size minima: %v", one)
	}
	if wordSpacing(font, []any{}) != nil {
		t.Error("no observation, no spacing")
	}
}

func TestTeXBindingRecordsObservedFontParameters(t *testing.T) {
	out, err := exec.Command("kpsewhich", "cmr10.tfm").Output()
	if err != nil || strings.TrimSpace(string(out)) == "" {
		t.Skip("cmr10.tfm not found")
	}
	dir := t.TempDir()
	obs := []map[string]any{{
		"font":       int64(18),
		"font_name":  "cmr10",
		"size_sp":    int64(655360),
		"parameters": map[string]any{"space": int64(327680), "space_shrink": int64(109450), "quad": int64(655360)},
	}}
	resolver := fontbinding.New([]map[string]any{})
	observations := make(SourceRecords, len(obs))
	for i, row := range obs {
		observations[i] = sourceObservationOf(row)
	}
	binding := recordTeXBinding(resolver, "cmr10", dir, observations)
	if binding == nil {
		t.Fatal("expected cmr10 binding")
	}
	data, err := os.ReadFile(filepath.Join(dir, "binding.json"))
	if err != nil {
		t.Fatalf("read binding.json: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal binding.json: %v", err)
	}
	rows, ok := parsed["observations"].([]any)
	if !ok || len(rows) != 1 {
		t.Fatalf("observations = %v, want 1 row", parsed["observations"])
	}
	if _, has := parsed["tfm_path"]; !has {
		t.Fatal("expected tfm_path on TeX binding")
	}
}
