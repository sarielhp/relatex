package tables

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
)

// decodeOneRichEvent decodes a single collector record and returns its rich_table event.
func decodeOneRichEvent(t *testing.T, input string) RichEvent {
	t.Helper()
	in, err := DecodeRichStream([]map[string]any{parseTableRecord(t, input)})
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Events) != 1 {
		t.Fatalf("events = %d, want 1", len(in.Events))
	}
	return in.Events[0]
}

// encodeOneGlyph encodes a glyph through a fragment and returns its published record.
func encodeOneGlyph(glyph NativeGlyph) map[string]any {
	fragment := &NativeFragment{Glyphs: []NativeGlyph{glyph}}
	encoded := encodeObject(fragment)["glyphs"].([]any)
	return encoded[0].(map[string]any)
}

func TestRichBorderPreservesFloatCoordinates(t *testing.T) {
	event := decodeOneRichEvent(t, `{"kind":"rich_table","type":"row","source":"native-rich-table","table":1,"page":1,
	  "snapshot":{"cells":[{"cell":0,"borders":[{"x":0.5,"width":2,"height":10,"depth":0}]}]}}`)
	row := event.RowSnapshot
	if row == nil || len(row.Cells) != 1 || len(row.Cells[0].Borders) != 1 {
		t.Fatalf("row snapshot lost its border: %+v", row)
	}
	border := row.Cells[0].Borders[0]
	if border.X != canonjson.Float(0.5) || border.Width != int64(2) {
		t.Fatalf("decoded border = %#v, %#v", border.X, border.Width)
	}
	encoded := encodeObject(row)["cells"].([]any)[0].(map[string]any)["borders"].([]any)[0]
	if got, want := mustJSON(encoded), `{"depth":0,"height":10,"width":2,"x":0.5}`; got != want {
		t.Fatalf("re-encoded border = %s, want %s", got, want)
	}

	classic := strings.Replace(classicGridJSON, `"x":0`, `"x":0.5`, 1)
	if _, err := DecodeGridSpan(parseTableRecord(t, classic)); err == nil || !strings.Contains(err.Error(), "expected an integer") {
		t.Fatalf("classic fractional border error = %v, want an integer refusal", err)
	}
}

func TestPopulatedNativeGlyphAndNullRoundTrip(t *testing.T) {
	populated := encodeOneGlyph(NativeGlyph{Cell: int64(0), Text: "A", BaselineSP: []any{int64(0), int64(3)}})
	if populated == nil || populated["text"] != "A" || populated["cell"] != int64(0) {
		t.Fatalf("populated glyph = %#v, want its typed fields, not null", populated)
	}
	nulled := decodeObject[NativeFragment](parseTableRecord(t, `{"glyphs":[null]}`))
	glyphs := encodeObject(nulled)["glyphs"].([]any)
	if len(glyphs) != 1 || glyphs[0] != nil {
		t.Fatalf("decoded null glyph re-encoded as %#v, want null", glyphs)
	}
}

func TestNativeGlyphNumericTextRoundTrip(t *testing.T) {
	collector := decodeOneRichEvent(t, `{"kind":"rich_table","type":"glyphs","glyphs":[{"cell":0,"text":42}]}`)
	if len(collector.Glyphs) != 1 || collector.Glyphs[0].Text != "42" {
		t.Fatalf("collector glyph = %+v, want text 42", collector.Glyphs)
	}
	if got := encodeOneGlyph(collector.Glyphs[0])["text"]; got != int64(42) {
		t.Fatalf("re-encoded collector text = %#v, want int64(42)", got)
	}
	published := decodeObject[NativeFragment](parseTableRecord(t, `{"glyphs":[{"cell":0,"text":42}]}`)).Glyphs
	if len(published) != 1 || published[0].Text != "42" {
		t.Fatalf("published glyph = %+v, want text 42", published)
	}
	if got := encodeOneGlyph(published[0])["text"]; got != int64(42) {
		t.Fatalf("re-encoded published text = %#v, want int64(42)", got)
	}
}

// assertRuleOwnerSlot checks a rule's provenance binding.
func assertRuleOwnerSlot(t *testing.T, rule *NativeRule, owner, slot any) {
	t.Helper()
	if !rule.HasOwner || !rule.HasSlot || rule.Owner != owner || rule.Slot != slot {
		t.Fatalf("rule owner/slot = %#v/%#v (%v/%v), want %#v/%#v",
			rule.Owner, rule.Slot, rule.HasOwner, rule.HasSlot, owner, slot)
	}
}

func TestNativeRuleOwnerAndSlotBinding(t *testing.T) {
	collector := decodeOneRichEvent(t, `{"kind":"rich_table","type":"rule","owner":7,"slot":2,"width":2}`).Rule
	assertRuleOwnerSlot(t, collector, int64(7), int64(2))
	published := decodeObject[NativeRule](parseTableRecord(t, `{"owner":7,"slot":2}`))
	assertRuleOwnerSlot(t, published, int64(7), int64(2))
	for name, rule := range map[string]*NativeRule{"collector": collector, "published": published} {
		rule.Owner, rule.Slot = "edited", int64(9)
		if record := encodeObject(rule); record["owner"] != "edited" || record["slot"] != int64(9) {
			t.Fatalf("%s edited rule = %s", name, mustJSON(record))
		}
		rule.HasOwner, rule.HasSlot = false, false
		record := encodeObject(rule)
		if _, ok := record["owner"]; ok {
			t.Fatalf("%s rule without HasOwner kept owner: %s", name, mustJSON(record))
		}
		if _, ok := record["slot"]; ok {
			t.Fatalf("%s rule without HasSlot kept slot: %s", name, mustJSON(record))
		}
	}
}

func TestRuleWithColorClearsProvenance(t *testing.T) {
	rule := &NativeRule{Owner: int64(7), HasOwner: true, Slot: int64(2), HasSlot: true,
		Color: "#ff0000", HasColor: true}
	fragment := ruleWithColor(rule, nil)
	if fragment.HasOwner || fragment.HasSlot {
		t.Fatalf("published rule kept provenance flags: %+v", fragment)
	}
	record := encodeObject(fragment)
	for _, name := range []string{"owner", "slot"} {
		if _, ok := record[name]; ok {
			t.Fatalf("published rule kept %q: %s", name, mustJSON(record))
		}
	}
	if !fragment.HasColor || fragment.Color != "#ff0000" {
		t.Fatalf("published rule ink = %q (%v), want #ff0000", fragment.Color, fragment.HasColor)
	}
	if !rule.HasOwner || !rule.HasSlot {
		t.Fatal("ruleWithColor mutated the collector rule")
	}
}

func TestClassicIntegerTypeAcceptsCanonJSONInteger(t *testing.T) {
	const big = canonjson.Integer("9223372036854775808")
	raw := parseTableRecord(t, classicGridJSON)
	cell := raw["grid"].(map[string]any)["rows"].([]any)[0].([]any)[0].(map[string]any)
	cell["height_sp"] = big
	span, err := DecodeGridSpan(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := span.ClassicGrid.Rows[0][0].HeightSP; got != big {
		t.Fatalf("decoded height_sp = %#v, want %s", got, big)
	}
	encoded := SpanRecord(span)["grid"].(map[string]any)["rows"].([]any)[0].([]any)[0].(map[string]any)
	if encoded["height_sp"] != big || mustJSON(encoded["height_sp"]) != string(big) {
		t.Fatalf("re-encoded height_sp = %#v, want %s", encoded["height_sp"], big)
	}
}
