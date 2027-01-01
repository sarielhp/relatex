package mathexport

import (
	"strings"
	"testing"
)

func TestDrawnSigns(t *testing.T) {
	const math = "<math xmlns='http://www.w3.org/1998/Math/MathML'>"
	line := func(voffset, width, height string) string {
		return "<mpadded depth='0pt' height='0pt' lspace='48.9pt' voffset='" + voffset + "' width='0pt'><mspace depth='0pt' height='" + height +
			"' mathbackground='#000000' width='" + width + "'/></mpadded>"
	}
	object := "<mpadded depth='0pt' height='6.8pt' lspace='30pt' voffset='-24.5pt' width='7pt'><mi>A</mi></mpadded>"
	arrow := "<mpadded depth='0pt' height='3.6pt' width='29.9pt'><mrow>" + arrowShaft + arrowBack + arrowHead + "</mrow></mpadded>"
	for _, test := range []struct{ body, want string }{
		{"<mover>" + arrow + "<mi>j</mi></mover>", "data-relatex-length='29.9pt' lspace='0' rspace='0' stretchy='true'>→</mo><mi>j</mi></mover>"},
		{arrow, "data-relatex-length='29.9pt' lspace='0' rspace='0' stretchy='true'>→</mo></math>"},
		{"<mrow>" + object + line("-19.66pt", "29.9pt", "0.4pt") + line("-22.05pt", "29.9pt", "0.4pt") + "</mrow>", "data-relatex-length='29.9pt' stretchy='true'>=</mo></mpadded></mrow>"},
		{"<mrow>" + line("-19.66pt", "29.9pt", "0.4pt") + line("-22.05pt", "29.9pt", "0.4pt") + "</mrow>", ""},         // a double rule
		{"<mrow>" + object + line("-9.66pt", "29.9pt", "0.4pt") + line("-22.05pt", "29.9pt", "0.4pt") + "</mrow>", ""}, // two lines of a table
		{"<mrow>" + line("-19.66pt", "20pt", "0.4pt") + line("-22.05pt", "29.9pt", "0.4pt") + "</mrow>", ""},
		{"<mrow>" + line("-19.66pt", "29.9pt", "0.4pt") + "</mrow>", ""}, // one line
		{"<mpadded width='29.9pt'><mrow><mo>−</mo><mi>x</mi><mo>→</mo></mrow></mpadded>", ""},
		{"<mpadded width='0pt'><mrow>" + arrowShaft + arrowBack + arrowHead + "</mrow></mpadded>", ""}, // of no length
	} {
		source := math + test.body + "</math>"
		got := StretchedArrows(source)
		if test.want == "" && got != source || !strings.Contains(got, test.want) {
			t.Errorf("%s\n got %s\nwant %s", source, got, test.want)
		}
	}
}
