package core

import "slices"

// Loss is one thing the export could not express: the node and why.
type Loss struct {
	Node   string
	Reason string
}

// Losses records what a pass lost and the counts the export's report prints: references frozen to their printed
// text, citations whose numbers could not be expressed, displays whose row numbers were collapsed.
type Losses struct {
	all                           []Loss
	frozen, unexpressed, collapse int
}

// Reset starts a pass: nothing lost, every count zero.
func (l *Losses) Reset() {
	l.all = []Loss{}
	l.frozen, l.unexpressed, l.collapse = 0, 0, 0
}

// Lose records a loss.
func (l *Losses) Lose(node, reason string) { l.all = append(l.all, Loss{Node: node, Reason: reason}) }

// LoseOnce records a loss the pass has not recorded yet: a display is written from its rows and again whole.
func (l *Losses) LoseOnce(node, reason string) {
	if loss := (Loss{Node: node, Reason: reason}); !slices.Contains(l.all, loss) {
		l.all = append(l.all, loss)
	}
}

// All is the pass's losses in the order they happened.
func (l *Losses) All() []Loss { return l.all }

// Freeze counts a reference frozen to its printed text.
func (l *Losses) Freeze() { l.frozen++ }

// Unexpress counts citations whose numbers could not be expressed.
func (l *Losses) Unexpress(count int) { l.unexpressed += count }

// Collapse counts a display whose rows' numbers were not written.
func (l *Losses) Collapse() { l.collapse++ }

// Frozen is the pass's count of frozen references.
func (l *Losses) Frozen() int { return l.frozen }

// Unexpressed is the pass's count of citations whose numbers could not be expressed.
func (l *Losses) Unexpressed() int { return l.unexpressed }

// Collapsed is the pass's count of displays whose rows' numbers were not written.
func (l *Losses) Collapsed() int { return l.collapse }
