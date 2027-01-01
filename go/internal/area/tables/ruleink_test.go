package tables

import "testing"

// A table rule's ink is the fill its rule_paint record names, by the rule's flow owner and slot: no colour (an ordinary black
// rule), a slot whose records disagree and a record without a slot are unbound.
func TestRuleInksBindByOwnerAndSlot(t *testing.T) {
	e := &rich{rulePaints: []RulePaint{
		{Owner: int64(1), Slot: int64(1), Color: "#23373b"},
		{Owner: int64(1), Slot: int64(2), Color: ""},
		{Owner: int64(1), Slot: int64(3), Color: "#23373b"},
		{Owner: int64(1), Slot: int64(3), Color: "#a61916"},
		{Owner: int64(1), Slot: int64(4), Color: "#000000"},
	}}
	inks := e.ruleInks()
	if len(inks) != 2 || inks[key(int64(1), int64(1))] != "#23373b" || inks[key(int64(1), int64(4))] != "#000000" {
		t.Errorf("inks: %v", inks)
	}
}

// A running rule has no rule_paint record: the colour the collector read where the rule is painted carries, except
// black (the default) and a cell's fill.
func TestPaintedColorOfARunningRule(t *testing.T) {
	cases := []struct {
		rule *NativeRule
		want string
	}{
		{&NativeRule{Color: "#ffffff", HasColor: true}, "#ffffff"},
		{&NativeRule{Color: "#000000", HasColor: true}, ""},
		{&NativeRule{Color: "#ffffff", HasColor: true, Cell: int64(3), HasCell: true}, ""},
		{&NativeRule{}, ""},
	}
	for _, c := range cases {
		if got := paintedColor(c.rule); got != c.want {
			t.Errorf("%+v: %q, want %q", c.rule, got, c.want)
		}
	}
}
