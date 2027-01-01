package formulatex

import (
	"strings"
	"testing"
)

// The lines of a table are the | and \hline of an array.
func TestLinesOfATable(t *testing.T) {
	rows := `<mtr><mtd><mi>a</mi></mtd><mtd><mi>b</mi></mtd></mtr><mtr><mtd><mi>c</mi></mtd><mtd><mi>d</mi></mtd></mtr>`
	for attributes, want := range map[string][2]string{
		` columnlines="solid"`:                                   {`{c|c}`, ``},
		` columnlines="solid" rowlines="solid"`:                  {`{c|c}`, `\\ \hline c`},
		` columnlines="none" rowlines="solid" frame="solid"`:     {`{|cc|}`, `\\ \hline\end`},
		` columnlines="none" rowlines="none" columnalign="left"`: {`{ll}`, ``},
	} {
		formula, err := Write(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mtable` + attributes + `>` + rows + `</mtable></math>`)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(formula.Text, want[0]) || !strings.Contains(formula.Text, want[1]) || want[1] == "" && strings.Contains(formula.Text, `\hline`) {
			t.Errorf("%s is %s, want %s and %s", attributes, formula.Text, want[0], want[1])
		}
	}
}
