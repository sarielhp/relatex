package typstmath

import (
	"cmp"
	"math"
	"slices"
	"strings"

	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// A rule of inference, or a tree of them, set from boxes (bussproofs, ebproof, mathpar's names beside a rule): premises, a line and the
// conclusion under it, whose own line may stand on another. Typst has the same form, a fraction whose parts are as large as the formula.

const (
	// nameRoom is how far, in points, a name may start behind the end of its line, and how far it stands from the line's height.
	nameRoom = 7.0
	// sameLine is how far the lines of a double rule stand from one another at most.
	sameLine = 3.5
	// fewSigns is how many signs a part has at most whose width glyphRoom tells well enough.
	fewSigns = 3
)

// proofPart is an entry of a tree: a formula, or a rule with all that stands on it, which starts where its conclusion does.
type proofPart struct {
	x, baseline float64
	text        string
	signs       int // how many signs a formula prints, 0 for a rule
}

// maxFractions is how many lines a tree written as fractions has at most. The line of a fraction is as wide as all that stands on it,
// names too, so that a tall tree would grow out of the page (papers/0229).
const maxFractions = 3

// proofTree writes a tree: a small one as fractions, and one with more lines, double lines or steps without a line as TeX drew it.
func (m *MathWriter) proofTree(stack *xmltree.Node, rows [][]gridEntry) (string, bool) {
	rules := stackRules(stack)
	if slices.ContainsFunc(rules, stackRule.upright) {
		return "", false
	}
	tree, one := m.inference(rules, rows)
	if one && len(rules) <= maxFractions && len(singleRules(rules)) == len(rules) {
		return tree, true
	}
	if !one && !namedRule(rules, rows) {
		return "", false
	}
	places := &drawing{}
	if !places.collect(stack, 0, 0) || len(places.rules) == 0 || len(places.entries) == 0 {
		return tree, one
	}
	return m.drawn(stack, places), true
}

// namedRule: a name stands beside a line, outside it, as in a rule of inference and in no table.
func namedRule(rules []stackRule, rows [][]gridEntry) bool {
	return slices.ContainsFunc(slices.Concat(rows...), func(entry gridEntry) bool {
		part := proofPart{x: entry.lspace, baseline: entry.offset}
		return slices.ContainsFunc(rules, func(rule stackRule) bool {
			return (entry.small || entry.scale <= smallGlyphs) && (part.x < rule.x-1 || part.x >= rule.x+rule.width) && besideRule(part, rule, rules)
		})
	})
}

// inference writes the stack as fractions. False for anything that is no single tree: two rows of premises over one line, two
// conclusions under one, or an entry that is part of no rule.
func (m *MathWriter) inference(rules []stackRule, rows [][]gridEntry) (string, bool) {
	rules = slices.Clone(rules)
	parts := []proofPart{}
	for _, entry := range slices.Concat(rows...) {
		part := proofPart{x: entry.lspace, baseline: entry.offset, text: entry.text, signs: strtext.Size(entry.content)}
		if entry.small || entry.scale <= smallGlyphs {
			part.text = "script(" + argument(part.text) + ")"
		}
		parts = append(parts, part)
	}
	slices.SortStableFunc(rules, func(a, b stackRule) int { return cmp.Compare(b.foot, a.foot) })
	rules = singleRules(rules)
	for _, rule := range rules {
		var ok bool
		if parts, ok = underRule(parts, rule, rules); !ok {
			return "", false
		}
	}
	if len(parts) != 1 {
		return "", false
	}
	return "display(" + argument(parts[0].text) + ")", true
}

// singleRules are the rules, highest first, with one line for two close to one another.
func singleRules(rules []stackRule) []stackRule {
	single := []stackRule{}
	for _, rule := range rules {
		same := slices.ContainsFunc(single, func(other stackRule) bool {
			return math.Abs(other.x-rule.x) < 1 && math.Abs(other.width-rule.width) < 1 && other.foot-rule.foot < sameLine
		})
		if !same {
			single = append(single, rule)
		}
	}
	return single
}

// underRule joins the parts above a line, the one below it and the names beside it to one part.
func underRule(parts []proofPart, rule stackRule, rules []stackRule) ([]proofPart, bool) {
	names, above, rest := []proofPart{}, []proofPart{}, []proofPart{}
	conclusion := -1
	for _, part := range parts {
		inside := part.x > rule.x-1 && part.x < rule.x+rule.width
		switch {
		case !inside && besideRule(part, rule, rules):
			names = append(names, part)
		case inside && part.baseline > rule.foot:
			above = append(above, part)
		default:
			if inside && (conclusion < 0 || part.baseline > rest[conclusion].baseline) {
				conclusion = len(rest)
			}
			rest = append(rest, part)
		}
	}
	byPlace := func(a, b proofPart) int { return cmp.Compare(a.x, b.x) }
	slices.SortStableFunc(above, byPlace)
	slices.SortStableFunc(names, byPlace)
	if conclusion < 0 || !oneRow(above) || !aloneInRow(rest, conclusion, rule) {
		return nil, false
	}
	joined := rest[conclusion]
	joined.text, joined.signs = "frac("+largePart(above)+", "+largePart([]proofPart{joined})+")", 0
	behind := slices.IndexFunc(names, func(name proofPart) bool { return name.x > rule.x })
	if behind < 0 {
		behind = len(names)
	}
	if behind > 0 {
		joined.text = besideOneAnother(names[:behind]) + " thin " + joined.text
	}
	if behind < len(names) {
		joined.text += " thin " + besideOneAnother(names[behind:])
	}
	rest[conclusion] = joined
	return rest, true
}

// besideRule: the part is a name of the rule: at its height, and no other rule at that height is nearer.
func besideRule(part proofPart, rule stackRule, rules []stackRule) bool {
	if math.Abs(part.baseline-rule.foot) > nameRoom {
		return false
	}
	nearest := slices.MinFunc(slices.DeleteFunc(slices.Clone(rules), func(other stackRule) bool {
		return math.Abs(part.baseline-other.foot) > nameRoom
	}), func(a, b stackRule) int { return cmp.Compare(nameDistance(part, a), nameDistance(part, b)) })
	return nearest == rule
}

// nameDistance is the room between a name and a line: none right behind its end.
func nameDistance(part proofPart, rule stackRule) float64 {
	if behind := part.x - rule.x - rule.width; behind >= 0 {
		return max(0, behind-nameRoom)
	}
	return rule.x - part.x
}

func oneRow(parts []proofPart) bool {
	return !slices.ContainsFunc(parts, func(part proofPart) bool { return math.Abs(part.baseline-parts[0].baseline) > 1 })
}

// aloneInRow: nothing else stands under the line on the baseline of its conclusion.
func aloneInRow(parts []proofPart, conclusion int, rule stackRule) bool {
	for at, part := range parts {
		if at != conclusion && math.Abs(part.baseline-parts[conclusion].baseline) < 1 && part.x > rule.x-1 && part.x < rule.x+rule.width {
			return false
		}
	}
	return true
}

// largePart writes the parts beside one another as large as the formula around the line, which a fraction makes smaller.
func largePart(parts []proofPart) string {
	if len(parts) == 0 {
		return `""`
	}
	return "display(" + argument(besideOneAnother(parts)) + ")"
}

// besideOneAnother writes the parts in a line, with room between two but where the second starts right behind the few signs of the first:
// "[", "A" and "]" are one assumption.
func besideOneAnother(parts []proofPart) string {
	var line strings.Builder
	for at, part := range parts {
		if at > 0 {
			before := parts[at-1]
			if before.signs == 0 || before.signs > fewSigns || part.x-before.x > glyphRoom*float64(before.signs) {
				line.WriteString(" quad")
			}
			line.WriteString(" ")
		}
		line.WriteString(part.text)
	}
	return line.String()
}
