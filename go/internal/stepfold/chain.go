package stepfold

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// chain is a derivation: where it starts, and its steps, each a relation and what stands behind it.
type chain struct {
	first, last int // the rows it stands on
	start       []*pagetree.Node
	steps       []step
	tail        []*pagetree.Node // what follows the last step: a comma, a condition
	number      *pagetree.Node   // the equation number of one of its rows
	numbers     int
	broken      bool // part of it was not understood: its ends are not certain
}

type step struct {
	sign string
	side []*pagetree.Node
}

// row is one line of a formula.
type row struct {
	tokens []*pagetree.Node
	number *pagetree.Node
}

// line is a row cut at its relations.
type line struct {
	before []*pagetree.Node
	steps  []step
	tail   []*pagetree.Node
	unsure bool // it may hold more than one formula
}

// cut divides a row at the relations that stand in no bracket. Behind the first, a comma, a period or a word ends the chain.
func cut(all []*pagetree.Node) line {
	var l line
	depth, parted := 0, false
	for i, t := range all {
		if t.Name == gap {
			parted = depth == 0
			continue
		}
		if len(l.steps) > 0 && depth == 0 && endsFormula(all, i) {
			l.tail = all[i:]
			return l
		}
		depth += nesting(t)
		sign := signOf(t)
		side := &l.before
		if len(l.steps) > 0 {
			side = &l.steps[len(l.steps)-1].side
		}
		switch {
		case sign != "" && depth == 0:
			l.steps = append(l.steps, step{sign: sign})
		case definingColon(all, i): // the colon of := and =:
		default:
			l.unsure = l.unsure || parted && len(*side) > 0 && !dangling(*side)
			*side = append(*side, t)
		}
		parted = false
	}
	return l
}

// endsFormula reports a token behind which the formula is not the chain: punctuation, a reason, a word.
func endsFormula(all []*pagetree.Node, i int) bool {
	if operatorIn(all[i], ".") && i+1 < len(all) && (all[i+1].Name == "mn" || operatorIn(all[i+1], ".…")) || operatorIn(all[i], ".") && i > 0 && operatorIn(all[i-1], ".") {
		return false // a decimal point, dots
	}
	return operatorIn(all[i], ",;.") || reasonAt(all, i) || wordy(all[i])
}

func definingColon(all []*pagetree.Node, i int) bool {
	return operatorIn(all[i], ":") && (i+1 < len(all) && signOf(all[i+1]) == "=" || i > 0 && signOf(all[i-1]) == "=")
}

// chains finds the derivations of a formula's rows.
func chains(rows []row) []chain {
	var all []chain
	for i, r := range rows {
		l := cut(r.tokens)
		if len(all) == 0 || !all[len(all)-1].takes(l) {
			// A line that begins with an operator belongs to the line above, and so may one below a line without a relation.
			part := beginsWith(l.before, binary) && i > 0 || len(all) > 0 && len(all[len(all)-1].steps) == 0
			all = append(all, chain{first: i, start: l.before, broken: part})
		} else if last := &all[len(all)-1]; len(l.before) > 0 {
			last.steps[len(last.steps)-1].side = append(last.steps[len(last.steps)-1].side, l.before...)
		}
		c := &all[len(all)-1]
		c.last, c.tail = i, l.tail
		c.broken = c.broken || l.unsure
		c.steps = append(c.steps, l.steps...)
		if r.number != nil {
			c.number = r.number
			c.numbers++
		}
	}
	return all
}

// takes reports that a row goes on with the chain above it: it begins with a relation, or goes on with a side that was too long for its
// line. Where that is not certain the chain is broken: it would end too early.
func (c *chain) takes(l line) bool {
	if len(c.steps) == 0 || len(l.before)+len(l.steps) == 0 {
		return false
	}
	side := c.steps[len(c.steps)-1].side
	switch {
	case len(l.before) == 0:
		c.broken = c.broken || !mayGoOn(c.tail)
		return true
	case len(c.tail) == 0 && dangling(side):
		return true
	case beginsWith(l.before, binary):
		// A minus may also begin a formula of its own.
		c.broken = c.broken || len(c.tail) > 0 || len(l.steps) > 0 && beginsWith(l.before, "−-±∓")
		return !c.broken
	}
	// A line without a relation, or from a bracket on, may belong to the line above; words below a finished chain do not.
	finished := len(c.tail) > 0
	c.broken = c.broken || len(l.steps) == 0 && !(finished && wordy(l.before[0])) || !(finished && operatorIn(c.tail[0], ",;.")) && nesting(firstSign(l.before[0])) > 0
	return false
}

func firstSign(t *pagetree.Node) *pagetree.Node {
	for t = base(t); t.Name == "mrow" && len(elements(t)) > 0; {
		t = elements(t)[0]
	}
	return t
}

// mayGoOn reports that the next row can go on with a chain: after its last side stands nothing, a comma or the reason for the step.
func mayGoOn(tail []*pagetree.Node) bool {
	return len(tail) == 0 || onlyReason(tail) || !slices.ContainsFunc(tail, func(t *pagetree.Node) bool { return !operatorIn(t, ",;.") && t.Name != gap })
}

func beginsWith(side []*pagetree.Node, signs string) bool {
	return len(side) > 0 && operatorIn(side[0], signs)
}

// dangling reports a side that ends with an operator whose second part is still to come.
func dangling(side []*pagetree.Node) bool {
	return len(side) > 0 && operatorIn(base(side[len(side)-1]), binary+"∑∏∫") && !operatorIn(side[len(side)-1], "∗*") || len(side) == 1 && operatorIn(side[0], "∗*")
}

const (
	leastSteps = 3 // relations that make a derivation long enough to fold
	// leastHidden is how much a fold must hide, in letters and signs: p > q > r > 0 is a list, and short enough to read.
	leastHidden, leastHiddenInOneRow = 12, 30
)

// gist is the relation between the chain's ends; empty when its short form would not be certain, or not say what the chain says.
func (c *chain) gist() string {
	if len(c.steps) < leastSteps || c.numbers > 1 || c.broken || !certain(c.start) || anotherFormula(c.tail) {
		return ""
	}
	signs := make([]string, 0, len(c.steps))
	hidden, names := 0, c.first == c.last && isName(c.start)
	for i, s := range c.steps {
		if !certain(s.side) {
			return ""
		}
		names = names && relations[s.sign].order == equal && (isName(s.side) || isBound(s.side))
		if i < len(c.steps)-1 {
			hidden += utf8.RuneCountInString(strings.ReplaceAll(words(s.side), " ", ""))
		}
		signs = append(signs, s.sign)
	}
	if names || hidden < leastHidden || c.first == c.last && hidden < leastHiddenInOneRow {
		return ""
	}
	last := c.steps[len(c.steps)-1].side
	// 0 ≤ x ≤ y, 1 − e ≤ x ≤ 1: what counts is x
	if relations[signs[0]].order != equal && (isBound(c.start) || isBound(last) && slices.ContainsFunc(c.start, isNumber)) || words(c.start) == words(last) {
		return ""
	}
	return combine(signs)
}

// isName reports a side that is one name, maybe with an index: b₁ = b₂ = … = 0 says something of each, and the ends alone do not.
func isName(side []*pagetree.Node) bool {
	return len(side) == 1 && (base(side[0]).Name == "mi" || base(side[0]).Name == "mtext")
}

// certain reports a side that is one value, whole: its brackets and bars close, and each of its signs is known.
func certain(side []*pagetree.Node) bool {
	depth, bar := 0, 0
	for _, t := range side {
		if depth += nesting(t); depth < 0 || (depth == 0 || t.Name == "mtext") && !ordinary(t) { // in a bracket a relation is part of the value
			return false
		}
		if sign := base(t); sign.Name == "mo" && strings.Trim(plain(sign), bars) == "" {
			bar += utf8.RuneCountInString(plain(sign))
		}
	}
	dots := !slices.ContainsFunc(side, func(t *pagetree.Node) bool { return strings.Trim(plain(t), "⋯…⋮⋅·.,") != "" })
	return depth == 0 && bar%2 == 0 && !dots && !dangling(side)
}

// isBound reports a constant: numbers, infinity, a fraction of numbers.
func isBound(side []*pagetree.Node) bool {
	return !slices.ContainsFunc(side, func(t *pagetree.Node) bool {
		return !isNumber(t) && (t.Name != "mo" && t.Name != "mi" || !strings.Contains("+−-∞.,", plain(t)))
	})
}

func isNumber(t *pagetree.Node) bool {
	if t.Name != "mfrac" {
		return t.Name == "mn"
	}
	return !slices.ContainsFunc(elements(t), func(part *pagetree.Node) bool { return !isBound(tokens(part)) })
}

// anotherFormula reports a relation behind the chain: a = b, c = d. One in a condition or a reason in words is none.
func anotherFormula(tail []*pagetree.Node) bool {
	for len(tail) > 0 && (operatorIn(tail[0], ",;.") || tail[0].Name == gap) {
		tail = tail[1:]
	}
	if len(tail) == 0 || (wordy(tail[0]) || reasonAt(tail, 0) || strings.HasPrefix(plain(tail[0]), "∀")) && !joined.MatchString(plain(tail[0])) {
		return false
	}
	return slices.ContainsFunc(tail, func(t *pagetree.Node) bool {
		return signOf(t) != "" || t.Name != gap && !ordinary(t) && !operatorIn(t, ",;:")
	})
}
