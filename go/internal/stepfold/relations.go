package stepfold

import (
	"regexp"
	"slices"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// order is a family of relations that combine: a < b and b ≤ c give a < c.
type order int

const (
	equal order = iota
	below
	above
	precedes
	follows
	within
	contains
	implies
	equivalent
	near // not transitive: it combines with equality alone, and once
)

// relation is one sign of a family. Of several signs the strongest is what the ends of the chain have.
type relation struct {
	order    order
	strength int
}

var relations = map[string]relation{
	"=": {equal, 0}, "≡": {equal, 0}, "≜": {equal, 0}, "≝": {equal, 0}, "≔": {equal, 0},
	"≤": {below, 1}, "⩽": {below, 1}, "≦": {below, 1}, "<": {below, 2}, "≪": {below, 3}, "≲": {below, 4}, "⪅": {below, 4},
	"≥": {above, 1}, "⩾": {above, 1}, "≧": {above, 1}, ">": {above, 2}, "≫": {above, 3}, "≳": {above, 4}, "⪆": {above, 4},
	"⪯": {precedes, 1}, "≼": {precedes, 1}, "≺": {precedes, 2}, "⪰": {follows, 1}, "≽": {follows, 1}, "≻": {follows, 2},
	"⊆": {within, 1}, "⫅": {within, 1}, "⊂": {within, 1}, "⊊": {within, 2},
	"⊇": {contains, 1}, "⫆": {contains, 1}, "⊃": {contains, 1}, "⊋": {contains, 2},
	"⇒": {implies, 1}, "⟹": {implies, 1}, "⇔": {equivalent, 1}, "⟺": {equivalent, 1},
	"≈": {near, 1}, "∼": {near, 1}, "≃": {near, 1}, "≅": {near, 1}, "≍": {near, 1},
}

// combine is the relation between the two ends of a chain, the strongest that its signs prove: A ≤ . = . < . ≤ B gives
// A < B. Empty when they prove none.
func combine(signs []string) string {
	strongest, best := "", relation{}
	nears := 0
	for _, sign := range signs {
		next, ok := relations[sign]
		switch {
		case !ok:
			return ""
		case next.order == equal:
			continue
		case next.order == near:
			nears++
		}
		joined := best.order == next.order || best.order == equivalent && next.order == implies || best.order == implies && next.order == equivalent
		switch {
		case strongest == "", joined && best.order == equivalent && next.order == implies:
			strongest, best = sign, next
		case !joined || nears > 1:
			return ""
		case next.order == best.order && next.strength > best.strength:
			strongest, best = sign, next
		}
	}
	if strongest == "" {
		if slices.Contains(signs, "≡") {
			return "≡"
		}
		return "="
	}
	if slices.Contains(signs, "≡") {
		return "" // a congruence says nothing of the sizes
	}
	if (best.order == implies || best.order == equivalent) && slices.ContainsFunc(signs, func(sign string) bool { return relations[sign].order == equal }) {
		return "" // an equality between two statements is part of a statement
	}
	return strongest
}

// label is a mark over a relation that leads to its reason: (a), (13), 2.4. Any other may change what the relation says: d, ?, def.
var label = regexp.MustCompile(`^([(\[].*[)\]]|\d+(\.\d+)*)$`)

// signOf is the relation a token is, maybe with a label over or under it.
func signOf(n *pagetree.Node) string {
	children := elements(n)
	switch n.Name {
	case "mo", "mi", "mtext":
		if sign := plain(n); known(sign) {
			return sign
		}
	case "mover", "munder", "munderover":
		if len(children) > 0 && !slices.ContainsFunc(children[1:], func(mark *pagetree.Node) bool { return !label.MatchString(plain(mark)) }) {
			return signOf(children[0])
		}
	case "mrow", "mstyle", "mpadded":
		if len(children) == 1 {
			return signOf(children[0])
		}
	}
	return ""
}

func known(sign string) bool {
	_, ok := relations[sign]
	return ok
}
