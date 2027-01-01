package markup

import "testing"

// Text quoted in a mark's own script is not raised again by the superscript around the marks (papers2/0297,
// papers6/0702); every other mark stands in it.
func TestRaisedMarks(t *testing.T) {
	for want, marks := range map[string][]string{
		`$""^1$#super[,]$""^(ast.op)$`:            {`$""^1$`, `$""^(ast.op)$`},
		`#super[$"a,b"$]`:                         {`$"a,b"$`},
		`$""^("a" , "b")$`:                        {`$""^("a" , "b")$`},
		`$""^("1, 2")$#super[,]$""^(dagger)$`:     {`$""^("1, 2")$`, `$""^(dagger)$`},
		`#link("mailto:a")[$""^("a")$]`:           {`#link("mailto:a")[$""^("a")$]`},
		`$""^(dagger)$#super[,]$""^("b") , "Dr"$`: {`$""^(dagger)$`, `$""^("b") , "Dr"$`},
		`$""^("1,")$$""^("2")$`:                   {`$""^("1,")$`, `$""^("2")$`},
		`#super[1]$""^(",")$#super[2]`:            {`1`, `$""^(",")$`, `2`},
	} {
		if got := Raised("#super[", marks); got != want {
			t.Errorf("Raised(%q) = %q, want %q", marks, got, want)
		}
	}
}
