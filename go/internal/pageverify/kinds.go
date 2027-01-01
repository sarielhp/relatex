package pageverify

// kindOf says how the findings of one kind are reported.
type kindOf struct {
	kind, title string
	// harmful is whether a reader may miss something or take it for something else; otherwise it only looks different.
	harmful bool
	// exact is whether the signs themselves are the issue: only findings of the same signs are then one issue.
	exact bool
	// mild is the sentence of the findings of a harmful kind that are mild all the same.
	mild string
}

// kindTable has one line for each kind. A kind that is missing here counts as harmful and exact, so that nothing
// new is hidden before somebody has judged it.
var kindTable = []kindOf{
	{kind: formulaGone, title: "Formulas that are not on the page", harmful: true, exact: true},
	{kind: "lost", title: "Printed and not on the page", harmful: true, exact: true},
	{kind: "added", title: "On the page and not printed", harmful: true, exact: true},
	{kind: "order", title: "Out of the printed order", harmful: true, exact: true},
	{kind: "hidden", title: "Words that cannot be seen", harmful: true, exact: true},
	{kind: "covered", title: "Words under something else", harmful: true, exact: true},
	{kind: "cut", title: "Cut off at the edge of a box", harmful: true},
	{kind: "beyond", title: "Beyond the right edge", harmful: true, mild: "a table stands"},
	{kind: "picture", title: "Pictures missing or in another order", harmful: true},
	{kind: "rule", title: "Slanted lines", harmful: true},
	{kind: "target", title: "Links that lead elsewhere", harmful: true, exact: true},
	{kind: "place", title: "Raised or lowered otherwise than printed", harmful: true},
	{kind: "limits", title: "Limits and scripts exchanged", harmful: true},
	{kind: "rows", title: "Rows too near or too far apart", harmful: true},
	{kind: "overlap", title: "Signs of different rows over each other", harmful: true},
	{kind: "number", title: "Equation numbers on other lines", harmful: true},
	{kind: "accent", title: "Accents over other signs", harmful: true, mild: "is printed narrow, on the page wide"},
	{kind: "brace", title: "Braces along other signs", harmful: true},
	{kind: "line", title: "Lines that differ", harmful: true, mild: "is a line of its own in print, on the page one with the next"},
	{kind: "display", title: "Displayed formulas in the middle in only one of the two", harmful: true},
	{kind: "column", title: "Columns aligned otherwise"},
	{kind: "middle", title: "Blocks in the middle in only one of the two"},
	{kind: "level", title: "Blocks beside each other that begin at different heights"},
	{kind: "link", title: "Printed links that are plain text"},
	{kind: "spacing", title: "Words parted or joined otherwise"},
	{kind: "wide", title: "Formulas wider than the column"},
	{kind: "scrolls", title: "Seen only after scrolling"},
	{kind: "size", title: "Sizes that differ"},
	{kind: "script", title: "Scripts that hang otherwise"},
	{kind: "alphabet", title: "Letters in another alphabet"},
	{kind: "delimiter", title: "Delimiters and roots that are too low"},
	{kind: "arrow", title: "Arrows that are too short"},
	{kind: "gap", title: "Signs nearer to each other or farther apart than printed"},
}

func kindNamed(kind string) kindOf {
	for _, one := range kindTable {
		if one.kind == kind {
			return one
		}
	}
	return kindOf{kind: kind, title: kind, harmful: true, exact: true}
}
