package mathml

import "testing"

// The author's stored approvals name a formula by its form without the typeface of its words.
func TestTheEarlierFormHasNoTypefaces(t *testing.T) {
	const with = `<math><mi>A</mi><mtext data-relatex-face="serif m sc" class="smallcaps">opt</mtext></math>`
	const without = `<math><mi>A</mi><mtext class="smallcaps">opt</mtext></math>`
	if got := RewriteAsBefore(with); got != without {
		t.Errorf("earlier form %s", got)
	}
}
