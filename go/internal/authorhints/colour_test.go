package authorhints

import "testing"

// A colour caption attestation is read from a comment and from hints.json, which wins (decision 188).
func TestColourCaptionHints(t *testing.T) {
	const old = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const current = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	hints := parse(t, []Source{{Path: "main.tex", Text: "%% relatex colour_captions: fig:a = \"" + old + "\"\n"}},
		`{"colour_captions": {"fig:a": "`+current+`", "16.9": "`+old+`"}}`)
	if hint, ok := hints.Get(ColourCaptionsSection, "fig:a"); !ok || hint.Value != current {
		t.Fatalf("fig:a = %+v %v", hint, ok)
	}
	if hint, ok := hints.Get(ColourCaptionsSection, "16.9"); !ok || hint.Value != old {
		t.Fatalf("16.9 = %+v %v", hint, ok)
	}
	if len(hints.Conflicts) != 1 || len(hints.Unknown) != 0 {
		t.Fatalf("conflicts %+v unknown %+v", hints.Conflicts, hints.Unknown)
	}
}

// The object form names its kind: author is the plain sha, sampled is marked and needs its judges and
// sample (decision 202); a bad kind or an unnamed sample is refused.
func TestColourCaptionObjectForm(t *testing.T) {
	const sum = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	hints := parse(t, nil, `{"colour_captions": {"fig:a": {"sha256": "`+sum+`", "kind": "sampled", "judges": "a,b", "sample": "s1"},
		"fig:b": {"sha256": "`+sum+`", "kind": "author"}}}`)
	if hint, _ := hints.Get(ColourCaptionsSection, "fig:a"); hint.Value != SampledPrefix+sum {
		t.Fatalf("fig:a = %+v", hint)
	}
	if sha, sampled := ColourAttestation(SampledPrefix + sum); sha != sum || !sampled {
		t.Errorf("split = %s %v", sha, sampled)
	}
	if hint, _ := hints.Get(ColourCaptionsSection, "fig:b"); hint.Value != sum {
		t.Fatalf("fig:b = %+v", hint)
	}
	for _, bad := range []string{`{"sha256": "` + sum + `", "kind": "sampled"}`, `{"sha256": "` + sum + `", "kind": "model"}`, `{"kind": "author"}`} {
		if _, err := Parse(nil, []byte(`{"colour_captions": {"fig:a": `+bad+`}}`), contract(t)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
