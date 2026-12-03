package notes

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

func TestLabelStyleJSONRoundTrip(t *testing.T) {
	var label Label
	if err := json.Unmarshal([]byte(`{"HasStyle":true,"Style":{"font":"A"}}`), &label); err != nil {
		t.Fatal(err)
	}
	var styles StyleRecords
	if !label.HasStyle || !label.Style.equal(styles.Intern(map[string]any{"font": "A"})) {
		t.Fatalf("decoded label lost its style: %+v", label)
	}
	got, err := json.Marshal(label.Style)
	if err != nil || string(got) != `{"font":"A"}` {
		t.Fatalf("marshaled style = %s, %v", got, err)
	}
}

func TestStyleRefMarshalJSONPreservesNilContainers(t *testing.T) {
	var styles StyleRecords
	nilMap, nilSlice := map[string]any(nil), []any(nil)
	for _, test := range []struct {
		name  string
		value any
		want  string
	}{
		{"nil map", nilMap, `null`},
		{"nil slice", nilSlice, `null`},
		{"empty map", map[string]any{}, `{}`},
		{"empty slice", []any{}, `[]`},
		{"nested containers", map[string]any{
			"nil_map":   nilMap,
			"nil_slice": nilSlice,
			"items":     []any{nilMap, nilSlice, map[string]any{}, []any{}, canonjson.Float(1)},
		}, `{"items":[null,null,{},[],1.0],"nil_map":null,"nil_slice":null}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := json.Marshal(styles.Intern(test.value))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != test.want {
				t.Fatalf("marshaled style = %s, want %s", got, test.want)
			}
		})
	}
}

func TestReportRecordFromTypedFields(t *testing.T) {
	var styles StyleRecords
	block := &Block{ID: "b2"}
	rawBlock := map[string]any{"id": block.ID, "content": []any{}}
	report := Report{Status: "verified", Notes: []NoteReport{{
		ID: 2, Entity: 9, HasNumber: true, Blocks: []*Block{block},
		Labels: []Label{
			{Block: "b2", Text: "*", Style: styles.Intern(map[string]any{"size": int64(1), "shift": canonjson.Float(1)}), HasStyle: true},
			{Block: "b2", Text: "†", Occurrence: "m1", HasOccurrence: true, HasStyle: true},
		},
		Callsites: []Callsite{{ID: "fn1", Block: "b1", Mark: 7}},
	}, {
		ID: 3, Entity: 10,
	}}, DiscardedMarks: []int64{8}, Diagnostics: []Diagnostic{{Code: "footnote_body_untreed", Note: 5, HasNote: true}}}
	record := styles.ReportRecord(report, func(b *Block) map[string]any {
		if b != block {
			t.Errorf("unexpected block %v", b)
		}
		return rawBlock
	})
	rawBlock["id"] = "changed"
	want := `{"diagnostics":[{"code":"footnote_body_untreed","note":5}],"discarded_marks":[8],"discarded_notes":[],"notes":[{"blocks":[{"content":[],"id":"b2"}],"callsites":[{"block":"b1","id":"fn1","mark":7}],"entity":9,"id":2,"labels":[{"block":"b2","style":{"shift":1.0,"size":1},"text":"*"},{"block":"b2","occurrence":"m1","style":null,"text":"†"}],"number":"","parent":0,"structure":{"discarded_entities":[],"nodes":[],"status":""}},{"blocks":[],"callsites":[],"entity":10,"id":3,"labels":[],"parent":0,"structure":{"discarded_entities":[],"nodes":[],"status":""}}],"status":"verified"}`
	bytes, err := canonjson.Marshal(record)
	if err != nil || string(bytes) != want {
		t.Fatalf("report = %s, %v\nwant %s", bytes, err, want)
	}
	value, err := canonjson.Decode(strings.NewReader(want))
	if err != nil {
		t.Fatal(err)
	}
	roundTrip, err := canonjson.Marshal(value)
	if err != nil || string(roundTrip) != want {
		t.Fatalf("round trip = %s, %v", roundTrip, err)
	}
}

func TestNotesOwnTheirInputs(t *testing.T) {
	rows := append(noteStream(), map[string]any{"kind": "flow_candidate", "owner": int64(8), "seq": int64(10)})
	data, err := DecodeStreamData(rows)
	if err != nil {
		t.Fatal(err)
	}
	tree := noteTree()
	n, err := NewTyped(data, tree)
	if err != nil {
		t.Fatal(err)
	}
	data.Contexts[0].Role = "paragraph"
	data.Bodies[0].Marks[0] = 91
	data.Bodies[0].Printed.Text = "wrong"
	data.Marks[0].Printed.Text = "wrong"
	data.Owners[1].Seq = 0
	tree[0].Info["context"] = int64(41)
	tree[0].Type = "float"

	bodySpan := &Span{Type: "text", Text: "1 Body"}
	callSpan := &Span{Type: "note_reference", Text: "1", Mark: 1, HasMark: true}
	body := &Block{ID: "b1", Entity: 9, Type: "paragraph", Content: []*Span{bodySpan}}
	main := &Block{ID: "b2", HasOwner: true, Owner: 7, Type: "paragraph", Content: []*Span{callSpan}}
	n.CallOwnerTyped(callSpan, 8)
	report, err := n.ProjectTyped([]*Block{body, main})
	if err != nil {
		t.Fatal(err)
	}
	bodySpan.Text, callSpan.Text, main.ID = "changed", "changed", "changed"
	body.Content[0] = nil
	note := report.Notes[0]
	if report.Status != "verified" || len(report.Diagnostics) != 0 || note.Number != "1" ||
		len(note.Labels) != 1 || note.Labels[0].Text != "1" || note.Blocks[0].Content[0].Text != " Body" {
		t.Fatalf("note changed through input alias: %+v, diagnostics %v", note, report.Diagnostics)
	}
	projected := n.MainBlocksTyped()[0]
	if projected.ID != "b2" || projected.InputIndex() != 1 || projected.Content[0].InputIndex() != 0 ||
		projected.Content[0].Text != "1" || projected.Content[0].TargetBlock != "b1" || len(note.Callsites) != 1 {
		t.Fatalf("projected main block = %+v, span = %+v", projected, projected.Content[0])
	}
}

func TestStyleRecordsKeepEqualityAndCopies(t *testing.T) {
	var s StyleRecords
	negativeZero, positiveZero := canonjson.Float(math.Copysign(0, -1)), canonjson.Float(0)
	nested := []any{map[string]any{"offset": negativeZero}}
	source := map[string]any{"extra": nested}
	style := s.Intern(source)
	other := s.Intern(map[string]any{"extra": []any{map[string]any{"offset": positiveZero}}})
	if !style.equal(other) || !s.Intern(int64(1)).equal(s.Intern(canonjson.Float(1))) {
		t.Fatal("styles with equal numeric values should compare equal")
	}
	if s.Intern(map[string]any(nil)).equal(s.Intern(map[string]any{})) ||
		s.Intern([]any(nil)).equal(s.Intern([]any{})) {
		t.Fatal("nil and empty containers have distinct styles")
	}
	nested[0].(map[string]any)["offset"] = positiveZero
	got, err := canonjson.Marshal(s.record(style))
	if err != nil || string(got) != `{"extra":[{"offset":-0.0}]}` {
		t.Fatalf("stored style = %s, %v", got, err)
	}
	got, err = canonjson.Marshal(s.record(other))
	if err != nil || string(got) != `{"extra":[{"offset":0.0}]}` {
		t.Fatalf("second style = %s, %v", got, err)
	}
}

func TestDecodeStreamRefusalOrder(t *testing.T) {
	for _, test := range []struct {
		name   string
		tail   []map[string]any
		want   string
		lookup bool
	}{
		{"missing kind", []map[string]any{{}, {"kind": "math"}}, `key not found: "kind"`, true},
		{"missing formula", []map[string]any{{"kind": "math", "mathml": false}}, `key not found: "formula"`, true},
		{"wrong mathml", []map[string]any{{"kind": "math", "formula": int64(1), "mathml": false}}, "expected a string, got bool", false},
		{"missing source", []map[string]any{{"kind": "note", "type": "mark", "mark": int64(1)}}, `key not found: "source"`, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := DecodeStreamData(append(noteStream(), test.tail...))
			var f stagefail.Failure
			if !errors.As(err, &f) || f.Message != test.want || f.Lookup != test.lookup {
				t.Fatalf("got %#v, want %q (lookup %t)", err, test.want, test.lookup)
			}
		})
	}
	_, err := DecodeStreamData(append(noteStream(), map[string]any{}, map[string]any{"kind": "frame", "entity": "wrong"}))
	var f stagefail.Failure
	if err == nil || err.Error() != "records: frame record: json: cannot unmarshal string into Go struct field Frame.entity of type int64" ||
		errors.As(err, &f) {
		t.Fatalf("broken structural record should take precedence as a fatal contract error: %#v", err)
	}
}

func TestProjectRefusesLookupBeforePrematureCall(t *testing.T) {
	for _, test := range []struct {
		name   string
		owner  int64
		want   string
		lookup bool
	}{
		{"owner lookup", 99, "key not found: 99", true},
		{"premature owner", 7, "Dangling or premature footnote call site", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			n := newFixtureNotes(t, noteStream(), noteTree())
			_, err := n.ProjectTyped([]*Block{{
				Owner: test.owner, HasOwner: true,
				Content: []*Span{{Type: "note_reference", Mark: 91, HasMark: true}},
			}})
			var lookup LookupError
			if err == nil || err.Error() != test.want || errors.As(err, &lookup) != test.lookup {
				t.Fatalf("got %#v, want %q (lookup %t)", err, test.want, test.lookup)
			}
		})
	}
}

func TestProjectRefusesInvalidBlocksAndSpansInOrder(t *testing.T) {
	misplaced := &Block{Content: []*Span{{Type: "note_number"}}}
	for _, test := range []struct {
		name   string
		blocks []*Block
		want   string
		lookup bool
	}{
		{"label before nil block", []*Block{misplaced, nil}, "key not found: 0", true},
		{"nil block before label", []*Block{nil, misplaced}, "missing note projection block", false},
		{"label before nil span", []*Block{{Content: []*Span{misplaced.Content[0], nil}}}, "key not found: 0", true},
		{"nil span before label", []*Block{{Content: []*Span{nil, misplaced.Content[0]}}}, "missing note projection span", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			n := newFixtureNotes(t, noteStream(), noteTree())
			_, err := n.ProjectTyped(test.blocks)
			var lookup LookupError
			if err == nil || err.Error() != test.want || errors.As(err, &lookup) != test.lookup {
				t.Fatalf("got %#v, want %q (lookup %t)", err, test.want, test.lookup)
			}
		})
	}
}

func TestMissingOwnerLookupPreservesKeyType(t *testing.T) {
	for _, test := range []struct {
		name   string
		owner  Block
		key    any
		record string
	}{
		{"unknown owner", Block{Owner: 99, HasOwner: true}, int64(99), `{"Key":99}`},
		{"missing owner", Block{}, "owner", `{"Key":"owner"}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			n := newFixtureNotes(t, noteStream(), noteTree())
			block := test.owner
			block.Content = []*Span{{Type: "note_reference", Mark: 1, HasMark: true}}
			_, err := n.ProjectTyped([]*Block{&block})
			var lookup LookupError
			if !errors.As(err, &lookup) || lookup.Key != test.key {
				t.Fatalf("lookup = %#v, want key %#v", err, test.key)
			}
			got, err := json.Marshal(lookup)
			if err != nil || string(got) != test.record {
				t.Fatalf("marshaled lookup = %s, %v, want %s", got, err, test.record)
			}
		})
	}
}

func TestProjectUsesRegisteredCallOwnerWithoutChangingSpanFields(t *testing.T) {
	rows := append(noteStream(), map[string]any{"kind": "flow_candidate", "owner": int64(8), "seq": int64(10)})
	n := newFixtureNotes(t, rows, noteTree())
	call := &Span{Type: "note_reference", Text: "1", Mark: 1, HasMark: true, CallOwner: 42}
	n.CallOwnerTyped(call, 8)
	body := &Block{ID: "b1", Entity: 9, Type: "paragraph", Content: []*Span{{Type: "text", Text: "1 Body"}}}
	main := &Block{ID: "b2", Owner: 7, HasOwner: true, Content: []*Span{call}}
	if _, err := n.ProjectTyped([]*Block{body, main}); err != nil {
		t.Fatal(err)
	}
	projected := n.MainBlocksTyped()[0].Content[0]
	if projected.CallOwner != call.CallOwner || projected.HasCallOwner != call.HasCallOwner || projected.TargetBlock != body.ID {
		t.Fatalf("projected call = %+v, want original owner fields and target %q", projected, body.ID)
	}
}

func TestStylesStayDistinctUntilTypedCallComparison(t *testing.T) {
	var styles StyleRecords
	plain := styles.Intern(map[string]any{"font": "A"})
	same := styles.Intern(map[string]any{"font": "A"})
	if plain == same {
		t.Fatal("equal style values were deduplicated during construction")
	}
	equalStyle := &Span{Type: "text", Text: "*", Style: same, HasStyle: true}
	changedStyle := &Span{Type: "text", Text: "†", Style: styles.Intern(map[string]any{"font": "B"}), HasStyle: true}
	block := &Block{Content: []*Span{{Type: "text", Text: "Body", Style: plain, HasStyle: true}, equalStyle, changedStyle}}
	n := &Notes{membership: &Membership{}}
	calls := n.typedCalls([]*Block{block})
	if len(calls["*"]) != 0 || len(calls["†"]) != 1 || calls["†"][0].span != changedStyle {
		t.Fatalf("typed calls = %v, want only the symbol with a changed style", calls)
	}
}
