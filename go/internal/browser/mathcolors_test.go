package browser

import "testing"

func runsOf(parts ...string) []colorRun {
	runs := []colorRun{}
	for i := 0; i < len(parts); i += 2 {
		runs = addRun(runs, parts[i], parts[i+1])
	}
	return runs
}

// The page has one sign for an arrow that TeX sets of a shaft and a head; the paper (papers6/0383) was refused for it.
func TestAnArrowOfTwoSignsIsOne(t *testing.T) {
	same := func(a, b []colorRun) bool { return formulaRuns{a}.equal(formulaRuns{b}) }
	recorded := runsOf("black", "z", "black", "−", "black", "→", "red", "t", "black", "←", "black", "−")
	if !same(recorded, runsOf("black", "z", "black", "⟶", "red", "t", "black", "⟵")) {
		t.Errorf("an arrow of two signs counts as %v", recorded)
	}
	for name, shown := range map[string][]colorRun{
		"a sign less":    runsOf("black", "⟶", "red", "t", "black", "⟵"),
		"another colour": runsOf("black", "z⟶", "blue", "t", "black", "⟵"),
		"an arrow less":  runsOf("black", "z", "red", "t", "black", "⟵"),
		"a minus sign":   runsOf("black", "z−x", "red", "t", "black", "⟵"),
	} {
		if same(recorded, shown) {
			t.Errorf("%s passes", name)
		}
	}
}

// The page has one sign for the three points TeX stacks for \vdots; a deck (slides/0024) was refused for it.
func TestStackedPointsAreOneSign(t *testing.T) {
	recorded := runsOf("blue", "y", "blue", ".", "blue", ".", "blue", ".", "red", "x")
	if shown := runsOf("blue", "y⋮", "red", "x"); !(formulaRuns{recorded}).equal(formulaRuns{shown}) {
		t.Errorf("three points and their sign count as %v and %v", recorded, shown)
	}
	for name, shown := range map[string][]colorRun{
		"a sign less":    runsOf("blue", "⋮", "red", "x"),
		"another colour": runsOf("blue", "y", "red", "⋮x"),
	} {
		if (formulaRuns{recorded}).equal(formulaRuns{shown}) {
			t.Errorf("%s passes", name)
		}
	}
}
