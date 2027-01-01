package pageverify

import (
	"strings"
	"testing"
)

const trace = `<document filename="p.pdf">
<page number="2" mediabox="0 0 612 792">
<stroke_path linewidth=".4" colorspace="DeviceGray" color="0" transform="1 0 0 -1 100 200">
    <moveto x="0" y="0"/>
    <lineto x="20" y="0"/>
</stroke_path>
<fill_path winding="nonzero" colorspace="DeviceGray" color="0" transform="1 0 0 1 0 0">
    <moveto x="10" y="10"/>
    <lineto x="90" y="10"/>
    <lineto x="90" y="90"/>
    <lineto x="10" y="90"/>
    <closepath/>
</fill_path>
</page>
</document>
`

func TestReadRules(t *testing.T) {
	rules, err := ReadRules(strings.NewReader(trace))
	if err != nil || len(rules) != 1 || rules[0] != (PageRule{2, 100, 199.8, 120, 200.2}) {
		t.Errorf("rules %+v, %v", rules, err)
	}
	if _, err := ReadRules(strings.NewReader("error: cannot open\n")); err == nil {
		t.Error("a trace without a page passed")
	}
}

// One formula with a fraction's line between its two letters, and a number beside it.
const records = `{"page":2,"fonts":{"1":{"name":"cmr10","size":655360}},"metrics":{"1:97":[328909,328909,0],"1:49":[328909,328909,0]},"matrices":{},
"glyphs":{"text":["a","a","(","1",")"],"font":[1,1,1,1,1],"char":[97,97,49,49,49],"dx":[6578176,0,13156352,328909,328909],"dy":[13156352,-986726,493363,0,0],
"formula":[7,7,0,0,0],"picture":[0,0,0,0,0]}}
`

func TestReadPrint(t *testing.T) {
	found, err := ReadPrint(strings.NewReader(records), []PageRule{{2, 100, 192.5, 105, 192.9}, {2, 300, 300, 400, 300.4}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	formula := found[7]
	if formula == nil || len(formula.Glyphs) != 2 || len(formula.Lines) != 1 || formula.Lines[0].Row != 2 {
		t.Fatalf("formula %+v", formula)
	}
	if first := formula.Glyphs[0]; first.Page != 2 || first.Font != "cmr10" || first.Left < 99.9 || first.Left > 100.1 {
		t.Errorf("glyph %+v", first)
	}
	if len(formula.Numbers) != 1 || formula.Numbers[0].Text != "(1)" {
		t.Errorf("numbers %+v", formula.Numbers)
	}
	if _, err := ReadPrint(strings.NewReader(`{"page":1,"glyphs":{"text":["a"]}}`), nil, nil); err == nil {
		t.Error("columns of different lengths passed")
	}
}

func TestReadNumbersAndDrawn(t *testing.T) {
	document := `{"payload":{"document":{"nodes":{"a":{"id":"m1","type":"math","provenance":{"formula":4}},"b":{"id":"p1","type":"paragraph"},"c":{"id":"m2","type":"math","provenance":{"formula":null}}}}}}`
	sources, err := ReadSources(strings.NewReader(document))
	numbers := sources.Numbers
	if err != nil || len(numbers) != 1 || numbers["m1"] != 4 {
		t.Errorf("numbers %v, %v", numbers, err)
	}
	drawn, err := ReadDrawn(`[{"id":"m1","display":true,"text":"x","signs":[{"text":"x","left":1,"bar":true,"box":{"left":2}}],"lines":[]}]`)
	if err != nil || len(drawn) != 1 || !drawn[0].Signs[0].Bar || drawn[0].Signs[0].Box.Left != 2 {
		t.Errorf("drawn %+v, %v", drawn, err)
	}
	if !strings.HasPrefix(Expression(), "JSON.stringify((() => {") || !strings.Contains(Expression(), "formula.words = words(") {
		t.Error("the expression is not the script")
	}
}

func TestSummary(t *testing.T) {
	var found []Finding
	for range 6 {
		found = append(found, Finding{Kind: "lost", Text: "t"})
	}
	if text := Summary(found, nil, 9, false); !strings.Contains(text, "and 3 more (--all or --json lists them)") || !strings.HasSuffix(text, "6 findings of 1 kind in 1 issue, 1 harmful.\n") {
		t.Errorf("%q", text)
	}
	if text := Summary(nil, nil, 1, true); text != "Compared the words and 1 formula of the page with the PDF: 0 findings.\n" {
		t.Errorf("%q", text)
	}
}
