package reviewpage

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/judgefile"
)

func colourReport(items ...any) map[string]any {
	return map[string]any{"structural": []any{map[string]any{"check": "use_of_color", "items": items}}}
}

// Figure 1 and Table 1 without labels had one card between them: the answer to the second was written for the first.
func TestAFigureAndATableOfOneNumberAreTwoCards(t *testing.T) {
	figure, table := strings.Repeat("a", 64), strings.Repeat("b", 64)
	paper := Paper{Name: "p", Report: colourReport(
		map[string]any{"number": "1", "text": "Figure 1: Red line.", "sha256": figure},
		map[string]any{"number": "1", "text": "Table 1: Blue entry.", "sha256": table},
		map[string]any{"number": "2", "text": "Figure 2: Green line.", "sha256": figure},
		map[string]any{"number": "2", "label": "tab:two", "text": "Table 2: Grey entry.", "sha256": table})}
	judged := &judgefile.File{Captions: map[string]*judgefile.Verdict{"1": {SHA256: table, Verdict: judgefile.Accept}}}
	cards := captionCards(0, paper, judged)
	var keys []string
	ids := map[string]bool{}
	for _, card := range cards {
		keys = append(keys, card.Key)
		ids[card.ID] = true
	}
	if strings.Join(keys, ", ") != "Figure 1, Table 1, 2, tab:two" || len(ids) != 4 {
		t.Errorf("keys %v", keys)
	}
	if cards[0].Group != GroupUnjudged || cards[1].Group != GroupSample {
		t.Errorf("the verdict on the table: %q and %q", cards[0].Group, cards[1].Group)
	}
}

// The author's answer to a caption is none to other words in its place.
func TestAnAnswerIsForTheWordsItWasGiven(t *testing.T) {
	old, changed := strings.Repeat("a", 64), strings.Repeat("b", 64)
	paper := func(sha string) Paper {
		return Paper{Name: "p", Report: colourReport(map[string]any{"label": "fig:line", "number": "1", "text": "Figure 1: A line.", "sha256": sha})}
	}
	judged := &judgefile.File{Captions: map[string]*judgefile.Verdict{"fig:line": {SHA256: old, Verdict: judgefile.Accept, Author: ActionAccept}}}
	if card := captionCards(0, paper(old), judged)[0]; card.Answer != ActionAccept {
		t.Errorf("the same caption: %+v", card)
	}
	if card := captionCards(0, paper(changed), judged)[0]; card.Answer != "" || card.Group != GroupStale {
		t.Errorf("a changed caption is shown as answered: %+v", card)
	}
}
