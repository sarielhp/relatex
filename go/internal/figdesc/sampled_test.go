package figdesc

import (
	"strings"
	"testing"
)

const sampledDraft = `[figs.disk]
alt = "A circle."
provenance = "model"
sha256 = "abc"
`

// A bulk accept after a clean sample marks a model draft sampled with its judges and sample; the entry
// reads back, is never replaced by a draft, and a second mark changes nothing (decision 202).
func TestMarkSampled(t *testing.T) {
	sidecar, err := Parse(sampledDraft)
	if err != nil {
		t.Fatal(err)
	}
	if marked, markErr := sidecar.MarkSampled("disk", "2026-11-30", "a,b", "papers-20261130-1"); !marked || markErr != nil {
		t.Fatalf("marked %v err %v", marked, markErr)
	}
	reread, err := Parse(string(sidecar.Bytes()))
	if err != nil {
		t.Fatalf("%v\n%s", err, sidecar.Bytes())
	}
	entry := reread.Entries["disk"]
	if entry.Provenance != Sampled || entry.Judges != "a,b" || entry.Sample != "papers-20261130-1" || entry.Reviewed != "2026-11-30" {
		t.Fatalf("entry = %+v", entry)
	}
	if err := reread.PutDraft(Entry{Key: "disk", Alt: "Another."}); err == nil {
		t.Error("a draft replaced a sampled entry")
	}
	if marked, _ := reread.MarkSampled("disk", "2026-12-01", "a,b", "s2"); marked {
		t.Error("a sampled entry was marked again")
	}
	if _, err := reread.MarkSampled("disk", "2026-12-01", "", ""); err != nil {
		t.Errorf("a sampled entry left alone still errs: %v", err)
	}
}

// A sample needs its judges and id; a provenance outside the four is refused.
func TestSampledNeedsItsNames(t *testing.T) {
	sidecar, _ := Parse(sampledDraft)
	if _, err := sidecar.MarkSampled("disk", "2026-11-30", "", "s"); err == nil {
		t.Error("a sampled mark without judges was written")
	}
	if _, err := Parse(strings.Replace(sampledDraft, `"model"`, `"judged"`, 1)); err == nil {
		t.Error("an unknown provenance was read")
	}
}

// The header of a sidecar relatex creates carries no internal decision jargon for the author.
func TestSidecarHeaderHasNoDecisionJargon(t *testing.T) {
	sidecar, err := Parse("")
	if err != nil {
		t.Fatal(err)
	}
	if err := sidecar.Set("a", "alt", "A circle."); err != nil {
		t.Fatal(err)
	}
	if text := string(sidecar.Bytes()); !strings.HasPrefix(text, "# Figure descriptions") || strings.Contains(text, "(decision") {
		t.Errorf("sidecar header:\n%s", text)
	}
}

// Applied, a sampled entry counts apart from the reviewed ones and keeps its provenance in the document.
func TestApplyCountsSampled(t *testing.T) {
	sidecar, _ := Parse(strings.Replace(sampledDraft, `"model"`, `"sampled"`, 1))
	figure := &Figure{Key: "disk", IDs: []string{"i1"}, SHA256: "abc"}
	summary, alts := ComputeApplications([]*Figure{figure}, sidecar)
	if summary.Sampled != 1 || summary.Reviewed != 0 || len(summary.Drafts) != 0 {
		t.Fatalf("summary = %+v", summary)
	}
	if alts["i1"].Provenance != Sampled {
		t.Errorf("provenance = %q", alts["i1"].Provenance)
	}
}
