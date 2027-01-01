package html

import (
	"strings"
	"testing"
)

func TestPageStyleFitsRaisedNumberBeforeLetters(t *testing.T) {
	const prescript = `msubsup:has(> mrow:empty):has(> mspace:nth-child(2)):has(> mpadded > mpadded > mrow > mstyle > mn:only-child):has(+ mi, + mtext, + mrow > mi:first-child, + mrow > mtext:first-child)`
	for _, want := range []string{
		prescript + ` > mspace:nth-child(2) { width: 0; }`,
		prescript + ` > mpadded, ` + prescript + ` > mpadded > mpadded { width: max-content; }`,
	} {
		if !strings.Contains(pageStyle, want) {
			t.Errorf("pageStyle missing %s", want)
		}
	}
}
