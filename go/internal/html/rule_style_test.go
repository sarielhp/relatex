package html

import (
	"maps"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/htmlkit"
)

func styledRule(axis string, extra map[string]any) map[string]any {
	rule := map[string]any{"axis": axis, "side": "bottom", "start": 0.0, "end": 1.0, "thickness_sp": int64(26_214), "offset_sp": int64(13_107)}
	maps.Copy(rule, extra)
	return rule
}

// A solid rule paints its background colour; no image. Border rules omit z-index:-1, while area fill rules carry it.
func TestSolidRuleIsABackground(t *testing.T) {
	markup := richTableRule(htmlkit.NewTableScale(0), styledRule("horizontal", nil), "", ruleSetting{})
	if !strings.Contains(markup, "background:currentColor") || strings.Contains(markup, "gradient") || strings.Contains(markup, "data-rule-style") {
		t.Errorf("solid rule: %s", markup)
	}
	if strings.Contains(markup, "z-index:-1") {
		t.Errorf("border rule should not carry z-index:-1: %s", markup)
	}
	fill := richTableRule(htmlkit.NewTableScale(0), styledRule("horizontal", nil), "", ruleSetting{areaFill: true})
	if !strings.Contains(fill, "z-index:-1;") {
		t.Errorf("area fill rule should carry z-index:-1: %s", fill)
	}
}

// A dashed rule repeats its dash and gap along the rule; a dotted one is marked dotted.
func TestDashedRuleRepeatsItsDash(t *testing.T) {
	markup := richTableRule(htmlkit.NewTableScale(0), styledRule("horizontal", map[string]any{"style": "dashed", "dash_sp": int64(262_144), "gap_sp": int64(262_144)}), "", ruleSetting{})
	for _, want := range []string{`data-rule-style="dashed"`, "background-image:var(--rule-image)", "background-color:transparent",
		"--rule-image:repeating-linear-gradient(90deg,currentColor 0,currentColor 5.313", "transparent 10.626"} {
		if !strings.Contains(markup, want) {
			t.Errorf("dashed rule lacks %q: %s", want, markup)
		}
	}
	vertical := richTableRule(htmlkit.NewTableScale(0), styledRule("vertical", map[string]any{"style": "dotted", "dash_sp": int64(26_214), "gap_sp": int64(26_214)}), "", ruleSetting{})
	if !strings.Contains(vertical, `data-rule-style="dotted"`) || !strings.Contains(vertical, "repeating-linear-gradient(180deg,") {
		t.Errorf("dotted vertical rule: %s", vertical)
	}
}

// A double rule is one box of the total width: its two lines with the gap between them.
func TestDoubleRuleIsOneBoxOfTwoLines(t *testing.T) {
	markup := richTableRule(htmlkit.NewTableScale(0), styledRule("horizontal", map[string]any{"style": "double", "thickness_sp": int64(183_500),
		"line_sp": int64(26_214), "gap_sp": int64(131_072)}), "", ruleSetting{})
	for _, want := range []string{`data-rule-style="double"`, "--rule-image:linear-gradient(180deg,currentColor 0.5", "transparent calc(100% - 0.5", "height:3.71"} {
		if !strings.Contains(markup, want) {
			t.Errorf("double rule lacks %q: %s", want, markup)
		}
	}
}

// A rule the PDF paints in an ink of its own keeps it: its colour is the rule span's (its background is that colour),
// where a rule with no recorded ink takes the table's.
func TestRuleKeepsItsOwnInk(t *testing.T) {
	inked := richTableRule(htmlkit.NewTableScale(0), styledRule("horizontal", map[string]any{"color": "#23373b"}), "#23373b", ruleSetting{})
	if !strings.Contains(inked, "background:currentColor;color:#23373b;") {
		t.Errorf("inked rule: %s", inked)
	}
	plain := richTableRule(htmlkit.NewTableScale(0), styledRule("horizontal", nil), "", ruleSetting{})
	if strings.Contains(plain, "color:#") {
		t.Errorf("plain rule: %s", plain)
	}
}

func TestAreaRulesUseFillPaletteWithoutChangingBorders(t *testing.T) {
	rule := styledRule("horizontal", map[string]any{"color": "#e6ffe6"})
	fill := richTableRule(htmlkit.NewTableScale(0), rule, "#e6ffe6", ruleSetting{areaFill: true})
	for _, want := range []string{`data-area-fill=""`, "background:currentColor", "--area-light:#e6ffe6", "--area-dark:#152816"} {
		if !strings.Contains(fill, want) {
			t.Errorf("missing %s in area fill: %s", want, fill)
		}
	}
	if strings.Contains(fill, ";color:") {
		t.Errorf("inline ink overrides the fill palette: %s", fill)
	}
	border := richTableRule(htmlkit.NewTableScale(0), rule, "#e6ffe6", ruleSetting{})
	if !strings.Contains(border, ";color:#e6ffe6") || strings.Contains(border, "data-area-fill") {
		t.Errorf("border must keep its ink: %s", border)
	}
}

// A rule at the bottom of a cell stands in the space below the row: its distance is taken from the
// bottom of the row above, so a bottom padding of 1rem moves it up by 1rem.
func TestRuleStandsInTheGapBelowItsRow(t *testing.T) {
	rule := styledRule("horizontal", nil)
	rule["side"], rule["offset_sp"] = "bottom", int64(65_536)
	scale := htmlkit.NewTableScale(655_360)
	if markup := richTableRule(scale, rule, "", ruleSetting{}); !strings.Contains(markup, "bottom:calc(-0.1rem") {
		t.Errorf("without a gap: %s", markup)
	}
	if markup := richTableRule(scale, rule, "", ruleSetting{gap: 655_360}); !strings.Contains(markup, "bottom:calc(0.9rem") {
		t.Errorf("in a gap: %s", markup)
	}
}
