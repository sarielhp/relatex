package html

import (
	"maps"
	"strings"
	"testing"
)

func styledRule(axis string, extra map[string]any) map[string]any {
	rule := map[string]any{"axis": axis, "side": "bottom", "start": 0.0, "end": 1.0, "thickness_sp": int64(26_214), "offset_sp": int64(13_107)}
	maps.Copy(rule, extra)
	return rule
}

// A solid rule paints its background colour; no image. Border rules omit z-index:-1, while area fill rules carry it.
func TestSolidRuleIsABackground(t *testing.T) {
	markup := richTableRule(styledRule("horizontal", nil), "", false)
	if !strings.Contains(markup, "background:currentColor") || strings.Contains(markup, "gradient") || strings.Contains(markup, "data-rule-style") {
		t.Errorf("solid rule: %s", markup)
	}
	if strings.Contains(markup, "z-index:-1") {
		t.Errorf("border rule should not carry z-index:-1: %s", markup)
	}
	fill := richTableRule(styledRule("horizontal", nil), "", true)
	if !strings.Contains(fill, "z-index:-1;") {
		t.Errorf("area fill rule should carry z-index:-1: %s", fill)
	}
}

// A dashed rule repeats its dash and gap along the rule; a dotted one is marked dotted.
func TestDashedRuleRepeatsItsDash(t *testing.T) {
	markup := richTableRule(styledRule("horizontal", map[string]any{"style": "dashed", "dash_sp": int64(262_144), "gap_sp": int64(262_144)}), "", false)
	for _, want := range []string{`data-rule-style="dashed"`, "background-image:var(--rule-image)", "background-color:transparent",
		"--rule-image:repeating-linear-gradient(90deg,currentColor 0,currentColor 5.313", "transparent 10.626"} {
		if !strings.Contains(markup, want) {
			t.Errorf("dashed rule lacks %q: %s", want, markup)
		}
	}
	vertical := richTableRule(styledRule("vertical", map[string]any{"style": "dotted", "dash_sp": int64(26_214), "gap_sp": int64(26_214)}), "", false)
	if !strings.Contains(vertical, `data-rule-style="dotted"`) || !strings.Contains(vertical, "repeating-linear-gradient(180deg,") {
		t.Errorf("dotted vertical rule: %s", vertical)
	}
}

// A double rule is one box of the total width: its two lines with the gap between them.
func TestDoubleRuleIsOneBoxOfTwoLines(t *testing.T) {
	markup := richTableRule(styledRule("horizontal", map[string]any{"style": "double", "thickness_sp": int64(183_500),
		"line_sp": int64(26_214), "gap_sp": int64(131_072)}), "", false)
	for _, want := range []string{`data-rule-style="double"`, "--rule-image:linear-gradient(180deg,currentColor 0,currentColor 0.5", "height:3.71"} {
		if !strings.Contains(markup, want) {
			t.Errorf("double rule lacks %q: %s", want, markup)
		}
	}
}

// A rule the PDF paints in an ink of its own keeps it: its colour is the rule span's (its background is that colour),
// where a rule with no recorded ink takes the table's.
func TestRuleKeepsItsOwnInk(t *testing.T) {
	inked := richTableRule(styledRule("horizontal", map[string]any{"color": "#23373b"}), "#23373b", false)
	if !strings.Contains(inked, "background:currentColor;color:#23373b;") {
		t.Errorf("inked rule: %s", inked)
	}
	plain := richTableRule(styledRule("horizontal", nil), "", false)
	if strings.Contains(plain, "color:#") {
		t.Errorf("plain rule: %s", plain)
	}
}

func TestAreaRulesUseFillPaletteWithoutChangingBorders(t *testing.T) {
	rule := styledRule("horizontal", map[string]any{"color": "#e6ffe6"})
	fill := richTableRule(rule, "#e6ffe6", true)
	for _, want := range []string{`data-area-fill=""`, "background:currentColor", "--area-light:#e6ffe6", "--area-dark:#152816"} {
		if !strings.Contains(fill, want) {
			t.Errorf("missing %s in area fill: %s", want, fill)
		}
	}
	if strings.Contains(fill, ";color:") {
		t.Errorf("inline ink overrides the fill palette: %s", fill)
	}
	border := richTableRule(rule, "#e6ffe6", false)
	if !strings.Contains(border, ";color:#e6ffe6") || strings.Contains(border, "data-area-fill") {
		t.Errorf("border must keep its ink: %s", border)
	}
}
