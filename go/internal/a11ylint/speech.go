package a11ylint

import (
	"fmt"
	"maps"
	"slices"

	"github.com/sarielhp/relatex/internal/authorhints"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/mathintent"
)

// speechItems reports a hint at its declaration, once, when no verified
// formula in the current conversion can apply it. Ordinary source lint
// already reports absent names and invalid concept names.
func speechItems(paper Paper, hints *authorhints.Hints) []Item {
	doc := paper.speechDocument
	macros := mathintent.MacrosOf(doc.Extra)
	recorded := macros.Speech()
	unused := map[string]bool{}
	for key, hint := range hints.Sections["speech"] {
		if _, ok := mathintent.IntentName(hint.Value); ok && recorded[key] == hint.Value && speechHintUsed(paper.Files, key) {
			unused[key] = true
		}
	}
	verified := false
	for _, node := range doc.Nodes {
		if len(unused) == 0 {
			return nil
		}
		if node.Type != "math" || node.MathML == nil {
			continue
		}
		tex := mathexport.AuthorTeXOf(strOf(node.Tex["status"]), strOf(node.Tex["text"]))
		if tex == "" {
			continue
		}
		verified = true
		for _, key := range mathexport.AppliedSpeechHints(mathexport.ParsePaper(*node.MathML), tex, macros) {
			delete(unused, key)
		}
	}
	fix := "convert again with --author-math so relatex can verify the formula"
	if verified {
		fix = "check the printed operator and its argument in verified author math. A script or an ambiguous symbol can prevent a match"
	}
	var items []Item
	for _, key := range slices.Sorted(maps.Keys(unused)) {
		hint := hints.Sections["speech"][key]
		items = append(items, Item{Kind: "hint", File: hint.File, Line: hint.Line, Advisory: true,
			Message: fmt.Sprintf("speech hint for %q has no matching formula in the last conversion", key), Fix: fix})
	}
	return items
}
