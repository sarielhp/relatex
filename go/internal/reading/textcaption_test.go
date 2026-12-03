package reading

import (
	"testing"
)

// A caption set in the text (caption context 3, no float) painted inside the main paragraph 13 makes the
// paragraph's next fragment a block of its own; a float caption (context 4 of float 5) does not, and a
// partition never interrupts itself (case 20261124-algorithm2e-caption-order).
func TestATextCaptionInterruptsTheParagraphReadBeforeIt(t *testing.T) {
	records := []map[string]any{
		{"kind": "context", "seq": int64(1), "entity": int64(2), "parent": int64(1), "role": "paragraph"},
		{"kind": "context", "seq": int64(2), "entity": int64(3), "parent": int64(1), "role": "paragraph"},
		{"kind": "caption", "type": "context", "seq": int64(3), "entity": int64(3), "parent": int64(1),
			"category": "algocf", "float": int64(0), "numbered": true, "source": "caption-package-public-hooks"},
		{"kind": "context", "seq": int64(4), "entity": int64(5), "parent": int64(1), "role": "paragraph"},
		{"kind": "float", "type": "context", "seq": int64(5), "entity": int64(5), "parent": int64(1),
			"category": "figure", "source": "latex-float-environment-hooks"},
		{"kind": "context", "seq": int64(6), "entity": int64(4), "parent": int64(5), "role": "paragraph"},
		{"kind": "caption", "type": "context", "seq": int64(7), "entity": int64(4), "parent": int64(5),
			"category": "figure", "float": int64(5), "numbered": true, "source": "caption-package-public-hooks"},
	}
	e := newTestEvidence(t, records, nil, &MathRetention{Occurrences: []RetentionOccurrence{}})
	paragraph := &FlowCandidate{Owner: int64(13), Entity: int64(2), Seq: int64(10)}
	textCaption := &FlowCandidate{Owner: int64(9), Entity: int64(3), Seq: int64(11)}
	floatCaption := &FlowCandidate{Owner: int64(8), Entity: int64(4), Seq: int64(12)}
	main := e.readingPartition(paragraph)

	e.interruptBesideCaption(paragraph)
	e.lastKeys[main] = blockKey{int64(13), 0}
	e.interruptBesideCaption(floatCaption)
	e.interruptBesideCaption(paragraph)
	if e.lastKeys[main].owner != int64(13) {
		t.Fatalf("a float caption interrupted the paragraph: %v", e.lastKeys[main])
	}
	e.interruptBesideCaption(textCaption)
	if e.lastKeys[main].owner != int64(9) {
		t.Fatalf("the text caption did not interrupt the paragraph: %v", e.lastKeys[main])
	}
	e.interruptBesideCaption(textCaption)
	if caption := e.readingPartition(textCaption); e.lastKeys[caption].owner != nil {
		t.Errorf("the caption's own partition was interrupted: %v", e.lastKeys[caption])
	}
}
