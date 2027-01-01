package mathexport

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mathml"
)

func TestSetFrameSizes(t *testing.T) {
	root := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mpadded width="7pt" height="3.5pt" depth="0pt"><mspace width="7pt" height="0.7pt" depth="0pt"/></mpadded>` +
		`<mspace width="7pt" height="1pt" depth="0pt"/></mrow></math>`)
	SetFrameSizes(root, []mathml.FrameSize{{Path: "/math/mrow[1]/mpadded[1]", SizeSP: 458752}}, 655360)
	got := root.String()
	for _, part := range []string{`width="10.000000pt"`, `height="5.000000pt"`, `height="1.000000pt"`, `height="1pt" width="7pt"`} {
		if !strings.Contains(strings.ReplaceAll(got, "'", `"`), part) {
			t.Errorf("no %s in %s", part, got)
		}
	}
}
