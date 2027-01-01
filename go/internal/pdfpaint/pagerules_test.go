package pdfpaint

import (
	"math"
	"testing"
)

func TestPageRulesFromTrace(t *testing.T) {
	trace := `<document><page number="1" mediabox="0 0 600 800">` +
		// Page canvas (ignored)
		`<fill_path colorspace="DeviceRGB" color="0.95 0.95 0.95" transform="1 0 0 1 0 0">` +
		`<moveto x="0" y="0"/><lineto x="600" y="0"/><lineto x="600" y="800"/><lineto x="0" y="800"/><closepath/></fill_path>` +
		// Standalone stroked horizontal rule (kept)
		`<stroke_path linewidth="0.4" colorspace="DeviceGray" color="0" transform="1 0 0 1 0 0">` +
		`<moveto x="100" y="200"/><lineto x="450" y="200"/></stroke_path>` +
		// Standalone filled horizontal rule (kept)
		`<fill_path colorspace="DeviceGray" color="0" transform="1 0 0 1 0 0">` +
		`<moveto x="100" y="300"/><lineto x="220" y="300"/><lineto x="220" y="300.5"/><lineto x="100" y="300.5"/><closepath/></fill_path>` +
		// White horizontal rule (ignored)
		`<fill_path colorspace="DeviceGray" color="1" transform="1 0 0 1 0 0">` +
		`<moveto x="100" y="320"/><lineto x="300" y="320"/><lineto x="300" y="320.5"/><lineto x="100" y="320.5"/><closepath/></fill_path>` +
		// Too narrow (< 39.5 bp, ignored)
		`<stroke_path linewidth="0.4" colorspace="DeviceGray" color="0" transform="1 0 0 1 0 0">` +
		`<moveto x="100" y="340"/><lineto x="125" y="340"/></stroke_path>` +
		// Too thick (> 1.55 bp, ignored)
		`<fill_path colorspace="DeviceGray" color="0" transform="1 0 0 1 0 0">` +
		`<moveto x="100" y="360"/><lineto x="300" y="360"/><lineto x="300" y="363"/><lineto x="100" y="363"/><closepath/></fill_path>` +
		// Frame: horizontal rule touching a vertical rule (rejected)
		`<stroke_path linewidth="0.4" colorspace="DeviceGray" color="0" transform="1 0 0 1 0 0">` +
		`<moveto x="100" y="400"/><lineto x="400" y="400"/></stroke_path>` +
		`<stroke_path linewidth="0.4" colorspace="DeviceGray" color="0" transform="1 0 0 1 0 0">` +
		`<moveto x="100" y="400"/><lineto x="100" y="460"/></stroke_path>` +
		// Coloured box with top rule inside/on its border (rejected)
		`<fill_path colorspace="DeviceRGB" color="0.9 0.9 0.95" transform="1 0 0 1 0 0">` +
		`<moveto x="100" y="500"/><lineto x="400" y="500"/><lineto x="400" y="560"/><lineto x="100" y="560"/><closepath/></fill_path>` +
		`<stroke_path linewidth="0.5" colorspace="DeviceGray" color="0" transform="1 0 0 1 0 0">` +
		`<moveto x="100" y="500"/><lineto x="400" y="500"/></stroke_path>` +
		// Minimal text for traceProof validity
		`<fill_text colorspace="DeviceGray" color="0" transform="1 0 0 -1 0 800"><span font="CMR10" trm="10 0 0 10"><g unicode="A" x="100" y="100" adv="0.5"/></span></fill_text>` +
		`</page></document>`

	proof := traceProof([]byte(trace), false)
	rules := proof.PageRules[1]
	if len(rules) != 2 {
		t.Fatalf("got %d rules, want 2: %+v", len(rules), rules)
	}
	if math.Abs(rules[0].Left-100) > 0.01 || math.Abs(rules[0].Right-450) > 0.01 || math.Abs((rules[0].Bottom-rules[0].Top)-0.4) > 0.01 {
		t.Errorf("rule[0] = %+v", rules[0])
	}
	if math.Abs(rules[1].Left-100) > 0.01 || math.Abs(rules[1].Right-220) > 0.01 || math.Abs((rules[1].Bottom-rules[1].Top)-0.5) > 0.01 {
		t.Errorf("rule[1] = %+v", rules[1])
	}
}
