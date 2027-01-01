package frontpage

import (
	"errors"
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
	"slices"
)

func assertFailure(t *testing.T, err error, message string, lookup bool) {
	t.Helper()
	if !errors.Is(err, (stagefail.Failure{Message: message, Lookup: lookup})) {
		t.Fatalf("got %#v, want %q (lookup %t)", err, message, lookup)
	}
}

// A footnote call in the abstract is a typed note's mark: the summary skips it, as blockProse does.
func TestAbstractSummarySkipsNoteCalls(t *testing.T) {
	document := map[string]any{"nodes": map[string]any{"p": map[string]any{"content": []any{
		map[string]any{"type": "text", "text": "Abstract. Some prose."},
		map[string]any{"type": "note_reference", "text": "b"},
	}}}}
	if got, err := AbstractSummaryTyped(abstractView(t, document), []string{"p"}); err != nil || got != "Some prose." {
		t.Errorf("summary %q", got)
	}
}

// block is a document node made from a reading block.
func block(kind, key, text string) map[string]any {
	return map[string]any{"type": kind, "provenance": map[string]any{"inspection_key": key},
		"content": []any{map[string]any{"type": "text", "text": text}}}
}

// abstractDocument: a title, the abstract's heading line and two paragraphs, then a section heading.
func abstractDocument() map[string]any {
	return map[string]any{"identity": map[string]any{"input_sha256": "abc"},
		"block_order": []any{"t", "h", "p1", "p2", "s"},
		"nodes": map[string]any{"t": block("paragraph", "r1", "A Title"), "h": block("heading", "r2", "Abstract"),
			"p1": block("paragraph", "r3", "First part."), "p2": block("paragraph", "r4", "Second part."),
			"s": block("heading", "r5", "1 Introduction")}}
}

func abstractView(t *testing.T, document map[string]any) DocumentView {
	t.Helper()
	view, err := decodeDocumentNodes(document)
	if err != nil {
		t.Fatal(err)
	}
	return view
}

// The abstract's blocks are the ones its role marked, without the heading the environment prints.
func TestObservedAbstractTakesTheMarkedBlocks(t *testing.T) {
	document := abstractDocument()
	got, err := ObservedAbstractTyped(abstractView(t, document), map[string]bool{"r2": true, "r3": true, "r4": true})
	if err != nil || !slices.Equal(got, []string{"p1", "p2"}) {
		t.Fatalf("blocks %v", got)
	}
	if summary, err := AbstractSummaryTyped(abstractView(t, document), got); err != nil || summary != "First part. Second part." {
		t.Errorf("summary %q", summary)
	}
	if got, err := ObservedAbstractTyped(abstractView(t, document), map[string]bool{"r1": true, "r4": true}); err != nil || got != nil {
		t.Errorf("two blocks apart are no abstract run: %v", got)
	}
	if got, err := ObservedAbstractTyped(abstractView(t, document), map[string]bool{}); err != nil || got != nil {
		t.Errorf("nothing marked: %v", got)
	}
}

// observedRecord is a front matter record whose abstract is bound to its observed blocks alone.
func observedRecord(abstract string) map[string]any {
	return map[string]any{"status": "source_bound", "title": "A Title", "language": map[string]any{"status": DefaultLanguage.Status, "reason": DefaultLanguage.Reason},
		"authors":  []any{map[string]any{"name": "Ada", "affiliations": []any{}, "emails": []any{}}},
		"abstract": abstract, "abstract_blocks": []any{"p1", "p2"},
		"source":      map[string]any{"path": "paper.tex", "sha256": "abc"},
		"decorations": []any{}, "links": []any{}}
}

// A record whose abstract is bound to its observed blocks validates without a source reader; its text must be their
// summary. A stored record's abstract_source (the retired reader's binding) is a legacy field: CheckStored ignores it,
// the summary still holds; a new record never carries it (CheckNew).
func TestValidateAnObservedAbstract(t *testing.T) {
	document := abstractDocument()
	document["frontmatter"] = observedRecord("First part. Second part.")
	if err := CheckStored(document); err != nil {
		t.Fatal(err)
	}
	document["frontmatter"] = observedRecord("First part.")
	assertFailure(t, CheckStored(document), "Structured AMS abstract differs from source or retained summary", false)
	source := observedRecord("First part. Second part.")
	source["abstract_source"] = "First part. Second part."
	document["frontmatter"] = source
	if err := CheckStored(document); err != nil {
		t.Fatal(err)
	}
	if source["abstract_source"] == nil {
		t.Error("validation changed the record")
	}
	assertFailure(t, CheckNew(document), "A new front matter record carries the retired source reader's abstract_source", false)
	source["abstract"] = "First part."
	assertFailure(t, CheckStored(document), "Structured AMS abstract differs from source or retained summary", false)
	document["frontmatter"] = observedRecord("First part. Second part.")
	if err := CheckNew(document); err != nil {
		t.Fatal(err)
	}
}

// cas wraps its abstract in horizontal rule blocks after a bare "ABSTRACT" paragraph; standalone "Abstract." stays intact.
func TestObservedAbstractSkipsRulesAndPreservesStandaloneAbstractDot(t *testing.T) {
	ruleBlock := func(key string) map[string]any {
		return map[string]any{"type": "paragraph", "provenance": map[string]any{"inspection_key": key},
			"content": []any{map[string]any{"type": "rule"}}}
	}
	document := map[string]any{
		"identity":    map[string]any{"input_sha256": "abc"},
		"block_order": []any{"h", "r1", "p", "r2"},
		"nodes": map[string]any{
			"h":  block("paragraph", "b1", "ABSTRACT"),
			"r1": ruleBlock("b2"),
			"p":  block("paragraph", "b3", "Abstract."),
			"r2": ruleBlock("b4"),
		},
	}
	got, err := ObservedAbstractTyped(abstractView(t, document), map[string]bool{"b1": true, "b2": true, "b3": true, "b4": true})
	if err != nil || !slices.Equal(got, []string{"p"}) {
		t.Fatalf("blocks %v, want [p]", got)
	}
	if summary, err := AbstractSummaryTyped(abstractView(t, document), got); err != nil || summary != "Abstract." {
		t.Errorf("summary %q, want %q", summary, "Abstract.")
	}
	if got := withoutAbstractHeading("Abstract. Some prose."); got != "Some prose." {
		t.Errorf("heading stripped %q", got)
	}
}

// The class prints its heading in a block of its own: an Abstract that opens the text is the author's.
func TestAbstractKeepsItsOwnFirstWord(t *testing.T) {
	document := abstractDocument()
	document["nodes"].(map[string]any)["p1"] = block("paragraph", "r3", "Abstract Syntax Trees.")
	if got, err := AbstractSummaryTyped(abstractView(t, document), []string{"p1"}); err != nil || got != "Abstract Syntax Trees." {
		t.Errorf("summary %q %v", got, err)
	}
	delete(document["nodes"].(map[string]any), "h")
	document["block_order"] = []any{"t", "p1", "p2", "s"}
	if got, err := AbstractSummaryTyped(abstractView(t, document), []string{"p1"}); err != nil || got != "Syntax Trees." {
		t.Errorf("run-in summary %q %v", got, err)
	}
}
