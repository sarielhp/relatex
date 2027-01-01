package alttext

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/meaningfile"
)

// mathPartOf is a review part for a transposed letter with two suggestions.
func mathPartOf(state, node string) meaningfile.ReviewPart {
	const formula = `<math><msup class="covered"><mi>Y</mi><mi>T</mi></msup></math>`
	entry := meaningfile.Entry{Formula: "f", Node: node, Concept: "transpose", Args: "0", Confidence: "high",
		Evidence: "<transpose>", Status: meaningfile.StatusDrafted, Model: "model-x", Drafted: "2026-12-21", Rank: "1"}
	other := entry
	other.Concept, other.Confidence, other.Rank = "adjoint", "medium", "2"
	return meaningfile.ReviewPart{State: state, Label: "held back until you decide", Uses: 2, Anchor: "n-1", Formula: formula, Part: formula,
		FormulaText: "Y^T", PartText: "Y^T", Spoken: "capital Y superscript capital T",
		Suggestions: []meaningfile.ReviewSuggestion{
			{Entry: entry, Meaning: "the transpose of Y", Label: "held back until you confirm it", Fits: true, Before: "Take the ", After: " of Y."},
			{Entry: other, Meaning: "the adjoint of the operator Y", Label: "not in the export", Fits: true},
		},
		Choices: []meaningfile.ReviewChoice{{Concept: "power", Meaning: "Y to the power T", Likely: true}, {Concept: "closure", Meaning: "the closure"}}}
}

func mathPage(parts ...meaningfile.ReviewPart) string {
	page, _ := ReviewWithPriorities(nil, &figdesc.Sidecar{}, "", "", nil, parts...)
	return page
}

func TestReviewPageAsksOneQuestionPerPart(t *testing.T) {
	part := mathPartOf(meaningfile.ReviewDraft, "0")
	first, second := part.Suggestions[0].Entry, part.Suggestions[1].Entry
	page := mathPage(part)
	for _, want := range []string{"<title>Figure descriptions and math meanings to review</title>", `href="#math-meanings"`, part.Formula,
		"How to review math meanings", "Meaning 1 of 1: Y^T. <span class=\"badge\">Status: ", "capital Y superscript capital T", "occurs 2 times",
		`Take the <strong>&lt;transpose&gt;</strong> of Y.`, "Meaning 1 of 1: Y^T. What does it mean?</legend>",
		"Decide later (it stays held back from the export)", `value="` + first.ID() + `"> <label`, "It means: the adjoint of the operator Y",
		"another meaning, which I choose below", `value="none"`, `<optgroup label="Usual for this notation">`,
		`<option value="power">power: Y to the power T</option>`, "relatex math confirm " + second.ID(), "relatex math reject --all " + first.ID(),
		"outline:2px solid currentColor"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	if strings.Count(page, "<fieldset") != 1 || strings.Count(page, `class="shown"`) != 2 {
		t.Error("the suggestions for one part must share one question")
	}
	if strings.Count(page, `id="save-review"`) != 1 || strings.Count(page, `role="status"`) != 1 {
		t.Error("figures and meanings must share one save button and one live region")
	}
	part.Exported = true
	if !strings.Contains(mathPage(part), "Decide later (the draft stays in the export)") {
		t.Error("deciding later must say that the draft stays in the export")
	}
}

// The link opens the whole page of the conversion at the formula, in another tab: the answers given
// here are not saved yet.
func TestReviewPageLinksToTheFormula(t *testing.T) {
	product := t.TempDir()
	if err := os.MkdirAll(filepath.Join(product, "html"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(product, "html", "index.html"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	page, _ := ReviewWithPriorities(nil, &figdesc.Sidecar{}, product, filepath.Join(product, "review"), nil, mathPartOf(meaningfile.ReviewDraft, "0"))
	if !strings.Contains(page, `<a href="../html/index.html#n-1" target="_blank" rel="noopener">See formula 1 in the paper (new tab)</a>`) {
		t.Error("no link to the formula")
	}
}

// Every control has a label of its own, every id is used once and equal parts have different names.
func TestReviewPageMathControlsAreLabelled(t *testing.T) {
	page := mathPage(mathPartOf(meaningfile.ReviewDraft, "0"), mathPartOf(meaningfile.ReviewDone, "1"))
	ids := map[string]int{}
	for _, match := range regexp.MustCompile(` id="([^"]+)"`).FindAllStringSubmatch(page, -1) {
		if ids[match[1]]++; ids[match[1]] > 1 {
			t.Errorf("id %s is used twice", match[1])
		}
	}
	controls := regexp.MustCompile(`<(?:input|select)[^>]* id="([^"]+)"`).FindAllStringSubmatch(page, -1)
	if len(controls) != 12 {
		t.Errorf("%d controls for two parts, want 5 answers and a concept list each", len(controls))
	}
	for _, match := range controls {
		if !strings.Contains(page, `<label for="`+match[1]+`"`) {
			t.Errorf("control %s has no label", match[1])
		}
	}
	for _, match := range regexp.MustCompile(`aria-labelledby="([^"]+)"`).FindAllStringSubmatch(page, -1) {
		for _, id := range strings.Fields(match[1]) {
			if ids[id] != 1 {
				t.Errorf("aria-labelledby names a missing id %s", id)
			}
		}
	}
	names := map[string]bool{}
	for _, match := range regexp.MustCompile(`<legend[^>]*>([^<]*)<`).FindAllStringSubmatch(page, -1) {
		names[match[1]] = true
	}
	if len(names) != 2 {
		t.Errorf("group names %v", names)
	}
}

func TestReviewPageMathWithoutAUsableSuggestion(t *testing.T) {
	unfit := mathPartOf(meaningfile.ReviewStale, "0")
	unfit.Suggestions[0].Fits, unfit.Suggestions[1].Fits = false, false
	if page := mathPage(unfit); strings.Contains(page, "It means: ") || strings.Contains(page, "relatex math confirm") || !strings.Contains(page, `value="correct"`) {
		t.Error("a part whose suggestions do not fit can get another meaning or none")
	}
	gone := unfit
	gone.Uses, gone.Formula, gone.Part, gone.Choices = 0, "", "", nil
	if page := mathPage(gone); strings.Contains(page, "<fieldset") || !strings.Contains(page, "relatex math reject") || !strings.Contains(page, `<dd dir="auto">Y^T</dd>`) {
		t.Error("a part of a vanished formula shows its TeX and only the reject command")
	}
}

func TestReviewPageWithoutMeaningsSaysNothingOfThem(t *testing.T) {
	page := mathPage()
	body, _, _ := strings.Cut(page, "<script>")
	if strings.Contains(strings.ToLower(body), "meaning") || strings.Contains(body, meaningfile.CoveredClass+"{") {
		t.Error("a page without math meanings mentions them")
	}
}
