package alttext

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/figdesc"
)

func TestReviewOfflinePriorityTargets(t *testing.T) {
	q, figs, sidecar := qualityFixture(t, "disk", "disk")
	figs[1].IDs = []string{"panel-2"}
	figs[1].Caption = "Second placement."
	q.Model = "<local & cached>"
	q.AllowUpload = true
	q.Assess = func(_ string, _ string, f *figdesc.Figure) (string, error) {
		if f == figs[0] {
			return adequate, nil
		}
		return strings.Replace(wrongTrend, "Correct the direction.", "<em>Check direction.</em>", 1), nil
	}
	q.Rank(figs, sidecar)
	q.AllowUpload = false
	q.Assess = func(_, _ string, _ *figdesc.Figure) (string, error) {
		t.Fatal("offline review contacted the model")
		return "", nil
	}
	result := q.Rank(figs, sidecar)
	if result.Ranked != 1 || result.Cached != 2 || result.Requests != 0 {
		t.Fatalf("expected one finding and two cached assessments: %+v", result)
	}
	groups := figdesc.GroupFigures(figs)
	page, _ := ReviewWithPriorities(groups, sidecar, q.Product, q.Product, &result)
	for _, want := range []string{`href="#placement-2"`, `id="placement-2"`, `href="#finding-2"`, `id="finding-2"`,
		"check this use of the shared description", "Cached AI review", "Found in Details", "&lt;local &amp; cached&gt;", "&lt;em&gt;Check direction.&lt;/em&gt;"} {
		if strings.Count(page, want) != 1 {
			t.Errorf("expected one instance of %q", want)
		}
	}
	if strings.Contains(page, "<em>Check direction.") || strings.Contains(page, `id="finding-1"`) {
		t.Error("unsafe assessment or link to an adequate item")
	}
	plain, _ := ProductReviewPage(groups, sidecar, q.Product, q.Product)
	if strings.Contains(plain, "review-priorities") || strings.Count(plain, "<fieldset") != strings.Count(page, "<fieldset") {
		t.Error("ranking changed the available decisions")
	}
	sidecar.Entries["disk"].Alt = "An edit after the review."
	changed, _ := ReviewWithPriorities(groups, sidecar, q.Product, q.Product, &result)
	if strings.Contains(changed, `href="#placement-2"`) || !strings.Contains(changed, "check this use in the source") {
		t.Error("linked an obsolete finding to an edited description")
	}
}

func TestReviewSeparatesInconclusiveFigures(t *testing.T) {
	q, figs, sidecar := qualityFixture(t, "ok", "axis", "later", "gone", "line")
	figs[1].Caption = "Axis labels"
	figs[2].Caption = "For later"
	figs[3].File = "absent.png"
	sidecar.Entries["line"].Decorative = true
	q.AllowUpload, q.Limit = true, 2
	q.Assess = func(_, _ string, f *figdesc.Figure) (string, error) {
		if f == figs[0] {
			return adequate, nil
		}
		return `{"issue":"uncertain","reason":"<small>Axis labels</small>","quote":"","action":"Check labels."}`, nil
	}
	q.Rank(figs, sidecar)
	q.AllowUpload = false
	result := q.Rank(figs, sidecar)
	if result.Ranked != 0 || result.Cached != 2 || result.Requests != 0 {
		t.Fatalf("unexpected ranking: %+v", result)
	}
	page, _ := ReviewWithPriorities(figs, sidecar, q.Product, q.Product, &result)
	_, section, found := strings.Cut(page, `id="review-priorities"`)
	section, _, _ = strings.Cut(section, "</section>")
	if !found || strings.Contains(section, "<ol>") || strings.Contains(section, "<small>Axis") ||
		strings.Contains(section, "finding-1") || strings.Contains(section, "finding-5") {
		t.Fatal("unexpected ranked or unescaped content", section)
	}
	for _, want := range []string{"<details>", "Without a conclusive assessment", "<ul>", "&lt;small&gt;Axis labels&lt;/small&gt;", "Check labels.",
		`id="finding-2"`, `href="#fig-axis"`, `href="#fig-later"`, `href="#fig-gone"`, "No current AI assessment.", "Convert again."} {
		if !strings.Contains(section, want) {
			t.Errorf("missing %s from %s", want, section)
		}
	}
	if !strings.Contains(page, `href="#finding-2"`) {
		t.Error("no return to uncertain item")
	}
}

func TestReviewLinksAdequateDraftsWithoutApproving(t *testing.T) {
	q, figs, sidecar := qualityFixture(t, "plot", "map", "before")
	sidecar.Entries["plot"].Provenance = figdesc.Model
	sidecar.Entries["before"].Provenance = figdesc.Model
	figs[2].Caption = "Before"
	q.AllowUpload = true
	q.Assess = func(_ string, _ string, f *figdesc.Figure) (string, error) {
		if f.Key == "before" {
			return wrongTrend, nil
		}
		return adequate, nil
	}
	q.Rank(figs, sidecar)
	q.AllowUpload = false
	ranking := q.Rank(figs, sidecar)
	page, _ := ReviewWithPriorities(figs, sidecar, q.Product, q.Product, &ranking)
	for _, want := range []string{"Drafts rated adequate that still need review (1)", `id="finding-1"`, `href="#finding-1"`,
		"occurrence 1 · adequate · unapproved draft", "occurrence 3 · misleading · unapproved draft", `id="finding-3"`} {
		if strings.Count(page, want) != 1 {
			t.Errorf("expected one %s", want)
		}
	}
	if strings.Contains(page, `id="finding-2"`) || strings.Contains(page, `type="checkbox" checked`) || ranking.Ranked != 1 {
		t.Fatal("draft navigation changed ranking or approvals")
	}
}
