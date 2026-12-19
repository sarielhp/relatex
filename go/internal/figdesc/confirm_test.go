package figdesc

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mediamodel"
)

func confirmationFixture(t *testing.T, provenance string) (*Figure, *Sidecar, string) {
	t.Helper()
	dir := t.TempDir()
	picture := []byte("rendered picture")
	if err := os.WriteFile(filepath.Join(dir, "plot.png"), picture, 0o644); err != nil {
		t.Fatal(err)
	}
	display := mediamodel.Encoded(picture, "image/png")
	figure := &Figure{Key: "plot", File: "plot.png", SHA256: "original", DisplaySHA256: display["sha256"].(string), IDs: []string{"span"}}
	sidecar, err := Parse(strings.ReplaceAll(fmt.Sprintf(`# Keep this comment
[figs.plot]
alt = "An upward trend."
long = "Sales rise."
details = "Sales double."
provenance = %q
sha256 = "original"
# Keep the next entry
[figs.other]
alt = "Unrelated."
`, provenance), "\n", "\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	return figure, sidecar, dir
}

func TestConfirmLegacyDraftForWholeView(t *testing.T) {
	figure, sidecar, product := confirmationFixture(t, Model)
	figures := []*Figure{figure}
	if before, _ := ComputeApplications(figures, sidecar); before.Applied != 0 || len(before.Stale) != 1 {
		t.Fatalf("legacy draft was not withheld: %+v", before)
	}
	token := figure.ViewConfirmation(sidecar.Entries["plot"])
	key, err := sidecar.ConfirmView(figures, product, token, "2026-12-19")
	if err != nil || key != "plot" {
		t.Fatalf("confirmation returned %q, %v", key, err)
	}
	entry := sidecar.Entries[key]
	if entry.View != "whole" || entry.Provenance != Reviewed || entry.Reviewed != "2026-12-19" || !entry.Matches(figure.Identity()) {
		t.Fatalf("wrong confirmed entry %+v", entry)
	}
	if after, fields := ComputeApplications(figures, sidecar); after.Reviewed != 1 || fields["span"].Details != "Sales double." {
		t.Fatalf("missing description: %+v %+v", after, fields)
	}
	written := string(sidecar.Bytes())
	if !strings.HasPrefix(written, "# Keep this comment\r\n") ||
		!strings.HasSuffix(written, "# Keep the next entry\r\n[figs.other]\r\nalt = \"Unrelated.\"\r\n") {
		t.Fatalf("comments or unrelated text changed: %q", written)
	}
	if _, err := sidecar.ConfirmView(figures, product, token, "2026-12-20"); err == nil {
		t.Fatal("accepted the same confirmation twice")
	}
}

func TestConfirmCropKeepsHumanWordsAndProvenance(t *testing.T) {
	for _, origin := range []string{Author, Reviewed} {
		figure, sidecar, product := confirmationFixture(t, origin)
		if err := sidecar.setField(sidecar.table(figuresTable, "plot"), "view", "whole"); err != nil {
			t.Fatal(err)
		}
		figure.Box = []float64{0, 0, 99.995, 100}
		token := figure.ViewConfirmation(sidecar.Entries["plot"])
		if _, err := sidecar.ConfirmView([]*Figure{figure}, product, token, "2026-12-19"); err != nil {
			t.Fatal(err)
		}
		entry := sidecar.Entries["plot"]
		if !entry.Matches(figure.Identity()) || entry.View != "" || entry.Provenance != origin || entry.Alt != "An upward trend." {
			t.Fatalf("wrong crop update %+v", entry)
		}
		figure.Page = 2
		if entry.Matches(figure.Identity()) {
			t.Fatal("the confirmation also covered another page")
		}
	}
}

func TestViewConfirmationChecksEveryPart(t *testing.T) {
	figure, sidecar, product := confirmationFixture(t, Model)
	entry := sidecar.Entries["plot"]
	token := figure.ViewConfirmation(entry)
	if token == "" {
		t.Fatal("no confirmation available for legacy draft")
	}
	for _, change := range []func(*Entry, *Figure){
		func(e *Entry, _ *Figure) { e.Alt += " More." },
		func(e *Entry, _ *Figure) { e.Long = "New." },
		func(e *Entry, _ *Figure) { e.Details = "Other." },
		func(e *Entry, _ *Figure) { e.Provenance = Reviewed },
		func(e *Entry, _ *Figure) { e.SHA256 = "older" },
		func(e *Entry, f *Figure) { e.Key, f.Key = "other", "other" },
		func(_ *Entry, f *Figure) { f.Page = 2 },
		func(_ *Entry, f *Figure) { f.IDs = []string{"span", "another"} },
		func(_ *Entry, f *Figure) { f.Box = []float64{0, 0, 50, 50} },
		func(_ *Entry, f *Figure) { f.DisplaySHA256 = "different" },
		func(_ *Entry, f *Figure) { f.Caption = "Updated caption" },
	} {
		e, f := *entry, *figure
		change(&e, &f)
		if f.ViewConfirmation(&e) == token {
			t.Errorf("accepted changed evidence: %+v %+v", e, f)
		}
	}
	before := string(sidecar.Bytes())
	if err := os.WriteFile(filepath.Join(product, figure.File), []byte("different"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := sidecar.ConfirmView([]*Figure{figure}, product, token, "2026-12-19"); err == nil || before != string(sidecar.Bytes()) {
		t.Fatal("a changed display file should block confirmation without editing the sidecar")
	}
}

func TestChangedPanelInvalidatesViewConfirmation(t *testing.T) {
	figure, sidecar, dir := confirmationFixture(t, Model)
	figure.Panel = Panel{InFigure: true, Count: 2, Index: 1, Subcaption: "(a) Before"}
	token := figure.ViewConfirmation(sidecar.Entries[figure.Key])
	figure.Panel.Subcaption = "(a) After"
	if _, err := sidecar.ConfirmView([]*Figure{figure}, dir, token, "2026-12-19"); token == "" || err == nil {
		t.Fatal("confirmation must bind the original panel context")
	}
}
