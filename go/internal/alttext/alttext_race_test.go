package alttext

import (
	"strings"
	"sync"
	"testing"

	"github.com/sarielhp/relatex/internal/figdesc"
)

// raceSpecialKey has characters the review page must escape in its ids and text.
const raceSpecialKey = `fig "quoted" <&>`

// raceFigures builds a fresh set for each caller: Figure caches its measured complexity, so two
// goroutines must never share one while rendering the page.
func raceFigures() []*figdesc.Figure {
	return []*figdesc.Figure{
		{Key: "", File: "figs/empty.svg", SHA256: "sha-empty"},
		{Key: raceSpecialKey, File: "figs/special.svg", SHA256: "sha-special"},
		{Key: "done", File: "figs/done.svg", SHA256: "sha-done#p1"},
		{Key: "draft", File: "figs/draft.svg", SHA256: "sha-draft#p1"},
		{Key: "stale", File: "figs/stale.svg", SHA256: "sha-new"},
		{Key: "empty", File: "figs/no-entry.svg", SHA256: "sha-no-entry"},
	}
}

func raceSidecar() *figdesc.Sidecar {
	return &figdesc.Sidecar{Entries: map[string]*figdesc.Entry{
		raceSpecialKey: {Key: raceSpecialKey, Alt: "Special text.", SHA256: "sha-old-special", Provenance: figdesc.Model},
		"done":         {Key: "done", Alt: "A finished figure.", SHA256: "sha-done#p1", Provenance: figdesc.Reviewed},
		"draft":        {Key: "draft", Alt: "A draft.", SHA256: "sha-draft#p1", Provenance: figdesc.Model},
		"stale":        {Key: "stale", Alt: "Written earlier.", SHA256: "sha-old", Provenance: figdesc.Author},
	}}
}

var raceClasses = []string{"missing", "stale", "done", "draft", "stale", "missing"}

func TestConcurrentReviewPageAndStateClassification(t *testing.T) {
	sidecar := raceSidecar()
	if states := States(raceFigures(), sidecar); len(states) != len(raceClasses) {
		t.Fatalf("baseline states: %+v", states)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 20 {
				figures := raceFigures()
				states := States(figures, sidecar)
				if len(states) != len(raceClasses) {
					t.Errorf("states = %+v", states)
					return
				}
				for index, state := range states {
					if state.Class != raceClasses[index] || state.Key != figures[index].Key {
						t.Errorf("state %d = %+v; want class %q key %q", index, state, raceClasses[index], figures[index].Key)
						return
					}
				}
				if !strings.Contains(states[1].Label, "earlier version") {
					t.Errorf("stale draft label = %q", states[1].Label)
					return
				}
				page := ReviewPage(figures, sidecar)
				for _, want := range []string{"6 figures", "&#34;quoted&#34;", "&lt;&amp;&gt;", `id="fig-draft"`, "A draft."} {
					if !strings.Contains(page, want) {
						t.Errorf("review page lacks %q", want)
						return
					}
				}
				if strings.Contains(page, "<script src") {
					t.Error("the review page loads an external script")
					return
				}
				if forms := strings.Count(page, `<fieldset class="decision"`); forms == 0 {
					t.Error("the review page offers no decision form")
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestReviewPageHandlesEmptyAndSpecialFigureKeys(t *testing.T) {
	sidecar := &figdesc.Sidecar{Entries: map[string]*figdesc.Entry{
		raceSpecialKey: {Key: raceSpecialKey, Alt: "A <special> & quoted key.", Provenance: figdesc.Author},
	}}
	figures := []*figdesc.Figure{
		{Key: "", File: "figs/empty.svg"},
		{Key: raceSpecialKey, File: "figs/special.svg", SHA256: "sha-special"},
	}
	states := States(figures, sidecar)
	if len(states) != 2 || states[0].Class != "missing" || states[1].Class != "done" {
		t.Fatalf("states = %+v", states)
	}
	page := ReviewPage(figures, sidecar)
	if strings.Contains(page, "<special>") || strings.Contains(page, "A <special>") {
		t.Error("a figure key or description was not escaped")
	}
	for _, want := range []string{`id="fig-"`, "&lt;special&gt; &amp; quoted key.", "2 figures"} {
		if !strings.Contains(page, want) {
			t.Errorf("review page lacks %q", want)
		}
	}
}
