package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/alttext"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/mediamodel"
)

func reviewProductFixture(t *testing.T) (*altReviewProduct, *figdesc.Sidecar) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "image.svg")
	if err := os.WriteFile(path, []byte("current image"), 0o600); err != nil {
		t.Fatal(err)
	}
	doc := &altReviewProduct{output: dir, figures: map[string]*figdesc.Figure{}}
	for _, key := range []string{"whole", "old", "legacy", "new"} {
		doc.figures[key] = &figdesc.Figure{Key: key, File: "image.svg", DisplaySHA256: command.FileDigest(path), SHA256: "src"}
	}
	sidecar, err := figdesc.Parse(`[figs.whole]
alt = "Current."
provenance = "model"
sha256 = "src"
view = "whole"

[figs.old]
alt = "Page two."
provenance = "model"
sha256 = "src#p2"

[figs.legacy]
alt = "Unknown view."
provenance = "model"
sha256 = "src"
`)
	if err != nil {
		t.Fatal(err)
	}
	return doc, sidecar
}

func TestAltReviewRequiresTheDisplayedView(t *testing.T) {
	product, sidecar := reviewProductFixture(t)
	for _, key := range []string{"old", "legacy", "missing"} {
		if product.refusal(key, sidecar.Entries[key], &figdesc.Decision{SHA256: "src"}) == "" {
			t.Errorf("accepted %s", key)
		}
	}
	entry := sidecar.Entries["whole"]
	if reason := product.refusal("whole", entry, nil); reason != "" {
		t.Fatal(reason)
	}
	figure := product.figures["whole"]
	figure.Page = 2
	if product.refusal("whole", entry, nil) == "" {
		t.Fatal("accepted a different page")
	}
	figure.Page = 1
	figure.Box = []float64{0, 0, 10, 10}
	entry.SHA256 = figure.Identity()
	figure.Box[2] += 0.005
	if product.refusal("whole", entry, nil) == "" {
		t.Fatal("accepted a different crop")
	}
	entry.SHA256 = figure.Identity()
	if product.refusal("whole", entry, &figdesc.Decision{}) == "" {
		t.Fatal("an empty review identity bypassed the recorded view")
	}
	if err := os.WriteFile(filepath.Join(product.output, figure.File), []byte("other image"), 0o600); err != nil {
		t.Fatal(err)
	}
	if product.refusal("whole", entry, nil) == "" {
		t.Fatal("accepted a changed derivative")
	}
}

func TestAltReviewRefusesStaleSavedDecisionsAndKeepsUnrelatedOnes(t *testing.T) {
	product, sidecar := reviewProductFixture(t)
	decisions := []figdesc.Decision{
		{Key: "legacy", SHA256: "src", Shown: "Unknown view.", Alt: "Unknown view."},
		{Key: "old", SHA256: "src#p2", Shown: "Page two.", Alt: "An edit about page two."},
		{Key: "new", SHA256: "other", Alt: "A different picture."},
		{Key: "whole", SHA256: "src", Shown: "Current.", Alt: "Current."},
	}
	outcome, err := product.importDecisions(sidecar, decisions)
	if err != nil || !slices.Equal(outcome.Accepted, []string{"whole"}) || len(outcome.Refused) != 3 || len(outcome.Edited) != 0 {
		t.Fatalf("import %+v, %v", outcome, err)
	}
	if sidecar.Entries["old"].Alt != "Page two." || sidecar.Entries["new"] != nil || sidecar.Entries["legacy"].Provenance != figdesc.Model {
		t.Fatal("refused text changed")
	}
	summary, _ := figdesc.ComputeApplications([]*figdesc.Figure{product.figures["old"], product.figures["legacy"]}, sidecar)
	if summary.Applied != 0 || len(summary.Stale) != 2 {
		t.Fatalf("withheld drafts reached the reader: %+v", summary)
	}
}

func TestAltReviewRefusesAReplacedCaption(t *testing.T) {
	product, sidecar := reviewProductFixture(t)
	f := product.figures["whole"]
	f.IDs, f.Caption = []string{"image"}, "Northbound traffic."
	entry := sidecar.Entries[f.Key]
	d := figdesc.Decision{Key: f.Key, Alt: entry.Alt, Shown: entry.Alt, SHA256: f.Identity(), ReviewID: alttext.ReviewID(f, entry)}
	if d.ReviewID == "" || product.refusal(f.Key, entry, &d) != "" {
		t.Fatal("matching view was rejected")
	}
	f.Caption = "Southbound traffic."
	result, err := product.importDecisions(sidecar, []figdesc.Decision{d})
	if err != nil || result.Refused[f.Key] == "" || entry.Provenance != figdesc.Model {
		t.Fatalf("changed context: %+v %v", result, err)
	}
}

func TestAltAcceptMissingExplicitProductLeavesSidecarIntact(t *testing.T) {
	paper := t.TempDir()
	sidecar := filepath.Join(paper, figdesc.FileName)
	if err := os.MkdirAll(filepath.Dir(sidecar), 0o700); err != nil {
		t.Fatal(err)
	}
	data := "[figs.a]\nalt = \"Draft.\"\nprovenance = \"model\"\nsha256 = \"src#p2\"\n"
	if err := os.WriteFile(sidecar, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"--all", "a"} {
		message := failure(func() { commandResult("alt", "accept", key, paper, "--output", filepath.Join(paper, "absent")) })
		if !strings.Contains(message, "No conversion") {
			t.Fatalf("missing product: %q", message)
		}
	}
	if after, err := os.ReadFile(sidecar); err != nil || string(after) != data {
		t.Fatal("failed acceptance changed the sidecar")
	}
}

func TestAltReviewChecksEveryAffectedView(t *testing.T) {
	product, sidecar := reviewProductFixture(t)
	entry := sidecar.Entries["whole"]
	first := product.figures["whole"]
	first.IDs = []string{"first"}
	second := *first
	second.Page, second.IDs = 2, []string{"second"}
	group := figdesc.GroupFigures([]*figdesc.Figure{first, &second})[0]
	product.figures["whole"] = group
	if product.refusal("whole", entry, nil) == "" {
		t.Error("approved a withheld draft by reviewing only its first use")
	}
	state := alttext.States([]*figdesc.Figure{group}, sidecar)[0]
	if state.Class != "stale" {
		t.Errorf("mixed views offered one checkbox: %+v", state)
	}
	second.Page = 1
	if reason := product.refusal("whole", entry, nil); reason != "" {
		t.Errorf("equivalent placements refused: %s", reason)
	}
}

// A macro, direct source description or inferred description can conceal a
// current draft. Keep named decisions separate from bulk acceptance.
func TestBulkAcceptanceRequiresVisibleDraft(t *testing.T) {
	product, sidecar := reviewProductFixture(t)
	entry := sidecar.Entries["whole"]
	data := []byte("current image")
	original := mediamodel.Encoded(data, "image/png")
	sha := original["sha256"].(string)
	asset := map[string]any{"schema_version": mediamodel.MediaVersion, "sha256": sha,
		"representations": map[string]any{"original": original}}
	image := func(id, provenance string) map[string]any {
		return map[string]any{"type": "image", "id": id, "asset": sha, "source": "whole.png",
			"width_sp": int64(10), "height_sp": int64(10), "alt": "Source.", "alt_provenance": provenance}
	}
	node := map[string]any{"id": "p", "type": "paragraph", "children": []any{}}
	doc := map[string]any{"assets": map[string]any{"items": map[string]any{sha: asset}},
		"block_order": []any{"p"}, "nodes": map[string]any{"p": node}}
	for _, source := range []string{figdesc.SourceMacro, figdesc.Inferred, figdesc.Source} {
		node["content"] = []any{image("a", source)}
		figure := figdesc.Figures("../../..", doc)[0]
		figure.File = "image.svg"
		product.figures["whole"] = figure
		entry.SHA256 = figure.Identity()
		if reason := product.acceptRefusal("whole", entry, true); !strings.Contains(reason, "hidden draft") {
			t.Errorf("%s: bulk approval of unseen draft: %q", source, reason)
		}
		if reason := product.acceptRefusal("whole", entry, false); reason != "" {
			t.Errorf("%s: named approval refused: %q", source, reason)
		}
		node["content"] = []any{image("a", source), image("b", figdesc.Model)}
		group := figdesc.Figures("../../..", doc)[0]
		group.File = figure.File
		product.figures["whole"] = group
		if reason := product.acceptRefusal("whole", entry, true); reason != "" {
			t.Errorf("%s: draft shown for another placement refused: %q", source, reason)
		}
	}
}
