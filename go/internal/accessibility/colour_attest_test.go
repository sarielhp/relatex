package accessibility

import "testing"

const attestedCaption = "Figure 1: measured (solid blue) and reconstructed (dashed red) traces."

// attestFixture is a figure float with a label whose caption names colours.
func attestFixture(attestations map[string]any) map[string]any {
	document := map[string]any{
		"block_order": []any{"c1"},
		"labels":      map[string]any{"fig:traces": map[string]any{"target": "f1", "number": "1"}},
		"nodes": map[string]any{
			"root": map[string]any{"id": "root", "type": "document", "children": []any{"f1"}},
			"f1":   map[string]any{"id": "f1", "type": "figure_float", "children": []any{"k1"}},
			"k1":   map[string]any{"id": "k1", "type": "float_caption", "children": []any{"c1"}},
			"c1": map[string]any{"id": "c1", "type": "paragraph", "children": []any{},
				"content": []any{map[string]any{"type": "text", "text": attestedCaption}}},
		},
	}
	if attestations != nil {
		document["colour_captions"] = attestations
	}
	return document
}

// A caption attested by its float's label, caption number or caption name, with the sha of its text,
// is attested: listed with its key, never a gap; the row says attested and the claim can follow.
func TestAttestedColourCaptionIsNotAGap(t *testing.T) {
	sha := CaptionSHA(attestedCaption)
	for _, key := range []string{"fig:traces", "1", "Figure 1"} {
		document := attestFixture(map[string]any{key: sha})
		w := fixtureWalk(t, document, nil)
		row := structuralRowMap(colourRow(w.document, w))
		items, _ := row["items"].([]any)
		if row["status"] != "attested" || row["count"] != int64(0) || len(items) != 0 {
			t.Fatalf("key %q: row = %v", key, row)
		}
		attested, _ := row["attested"].([]any)
		first, _ := attested[0].(map[string]any)
		if len(attested) != 1 || first["key"] != key {
			t.Errorf("key %q: attested = %v", key, attested)
		}
	}
}

// Without an attestation, with another float's key or after an edit, the caption stays a gap; an
// edited one says its attestation is void. Nothing is attested without the author's key.
func TestEditedOrMissingAttestationIsAGap(t *testing.T) {
	stale := CaptionSHA("Figure 1: measured (solid blue) traces.")
	cases := map[string]map[string]any{"none": nil, "other key": {"fig:other": CaptionSHA(attestedCaption)}, "edited": {"fig:traces": stale}}
	for name, attestations := range cases {
		document := attestFixture(attestations)
		w := fixtureWalk(t, document, nil)
		row := structuralRowMap(colourRow(w.document, w))
		if row["status"] != "gap" || row["count"] != int64(1) {
			t.Fatalf("%s: row = %v", name, row)
		}
		if _, has := row["attested"]; has {
			t.Errorf("%s: attested = %v", name, row["attested"])
		}
		items, _ := row["items"].([]any)
		item, _ := items[0].(map[string]any)
		if item["sha256"] != CaptionSHA(attestedCaption) {
			t.Errorf("%s: item = %v", name, item)
		}
		if _, voided := item["attestation"]; voided != (name == "edited") {
			t.Errorf("%s: item = %v", name, item)
		}
	}
}

// An attested row adds no open item, so the claim depends on the other checks only.
func TestAttestedColourRowRaisesNoOpenItem(t *testing.T) {
	document := attestFixture(map[string]any{"fig:traces": CaptionSHA(attestedCaption)})
	w := fixtureWalk(t, document, nil)
	row := colourRow(w.document, w)
	if items := openItemsTyped(nil, []StructuralRow{row}); len(items) != 0 {
		t.Errorf("open items = %v", items)
	}
}

// A caption closed by a clean AI-review sample is attested with kind sampled, never author; an edited
// one is voided as an author's would be (decision 202).
func TestSampledColourCaptionKeepsItsKind(t *testing.T) {
	document := attestFixture(map[string]any{"fig:traces": "sampled:" + CaptionSHA(attestedCaption)})
	w := fixtureWalk(t, document, nil)
	row := structuralRowMap(colourRow(w.document, w))
	attested, _ := row["attested"].([]any)
	if row["status"] != "attested" || len(attested) != 1 {
		t.Fatalf("row = %v", row)
	}
	if first, _ := attested[0].(map[string]any); first["kind"] != "sampled" {
		t.Errorf("kind = %v", first["kind"])
	}
	edited := attestFixture(map[string]any{"fig:traces": "sampled:" + CaptionSHA("Figure 1: other.")})
	w = fixtureWalk(t, edited, nil)
	if row := structuralRowMap(colourRow(w.document, w)); row["status"] != "gap" {
		t.Errorf("edited sampled caption: %v", row)
	}
	own := attestFixture(map[string]any{"fig:traces": CaptionSHA(attestedCaption)})
	w = fixtureWalk(t, own, nil)
	attested, _ = structuralRowMap(colourRow(w.document, w))["attested"].([]any)
	if first, _ := attested[0].(map[string]any); first["kind"] != "author" {
		t.Errorf("author kind = %v", first["kind"])
	}
}
