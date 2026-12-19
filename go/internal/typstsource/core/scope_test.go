package core

import "testing"

// A rule written inside a block is hoisted and written once no block is open; at the top level it stays.
func TestScopedRulesHoistOutOfBlocks(t *testing.T) {
	scope := &RuleScope{}
	if got := scope.Scoped("#set a"); got != "#set a" {
		t.Fatalf("top-level rule = %q", got)
	}
	inner := scope.Nested(func() string {
		scope.SwitchInside()
		if _, ok := scope.Hoist(); ok {
			t.Fatal("hoisted inside a block")
		}
		return scope.Scoped("#set b")
	})
	if inner != "" || !scope.Switched() || !scope.TopLevel() {
		t.Fatalf("inner = %q, switched %v, top level %v", inner, scope.Switched(), scope.TopLevel())
	}
	if lines, ok := scope.Hoist(); !ok || lines != "#set b" || scope.Switched() {
		t.Fatalf("Hoist = %q %v, switched after %v", lines, ok, scope.Switched())
	}
}

// A book keeps the latest rule of each kind; outside a book nothing is tracked.
func TestBookTracksTheLatestRules(t *testing.T) {
	scope := &RuleScope{}
	scope.Scoped("#set heading(numbering: \"1\")")
	scope.BeginBook()
	scope.Scoped("#set heading(numbering: \"A\")")
	scope.NestedList(func() []string { return []string{scope.Scoped("#set math.equation(numbering: \"(1)\")")} })
	if scope.ActiveRule("heading") != "#set heading(numbering: \"A\")" || scope.ActiveRule("equation") == "" {
		t.Fatalf("heading %q equation %q", scope.ActiveRule("heading"), scope.ActiveRule("equation"))
	}
	scope.EndBook()
	scope.Reset()
	if scope.ActiveRule("heading") != "" || !scope.TopLevel() {
		t.Fatal("rules kept after the book")
	}
}

func TestScopeReaderAndNester(t *testing.T) {
	ctx := New(DocFacts{}, nil)
	reader := ctx.ScopeReader()
	nester := ctx.ScopeNester()
	if !reader.TopLevel() || reader.Switched() || reader.ActiveRule("heading") != "" {
		t.Fatal("initial scope state not empty")
	}
	got := nester.Nested(func() string {
		if reader.TopLevel() {
			t.Fatal("TopLevel true inside Nested")
		}
		list := nester.NestedList(func() []string { return []string{"a"} })
		return list[0]
	})
	if got != "a" || !reader.TopLevel() {
		t.Fatalf("after Nested: got=%q topLevel=%v", got, reader.TopLevel())
	}
}
