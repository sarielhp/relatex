package mathexport

import (
	"strings"
	"testing"
)

func plainProject(t *testing.T, body string) string {
	t.Helper()
	return strings.TrimSuffix(strings.TrimPrefix(Project(parseRaw(speechMath+body+"</math>")), "<math xmlns='http://www.w3.org/1998/Math/MathML'>"), "</math>")
}

func TestPlainMarks(t *testing.T) {
	marked := func(letter string) string {
		return `<mi mathvariant="normal" data-relatex-plain="true">` + letter + `</mi>`
	}
	upright := func(letter string) string {
		return `<mi mathvariant="normal">` + letter + `</mi>`
	}
	cases := []struct{ name, body, want string }{
		{"marked letters", marked("X") + marked("A"),
			"<mi mathvariant='normal'>X</mi><mo>\u2062</mo><mi mathvariant='normal'>A</mi>"},
		{"marked base and upright run", "<msub>" + marked("X") + "<mn>2</mn></msub>" + upright("r") + upright("k") + marked("X"),
			"<msub><mi mathvariant='normal'>X</mi><mn>2</mn></msub><mi intent='rank'>rk</mi><mo>\u2061</mo><mi mathvariant='normal'>X</mi>"},
		{"unmarked upright letters", upright("X") + upright("A"),
			"<mi>XA</mi>"},
		{"unmarked log", "<mrow>" + upright("l") + upright("o") + upright("g") + "</mrow>",
			"<mrow><mi>log</mi></mrow>"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := plainProject(t, tc.body)
			if strings.Contains(got, "data-relatex-plain") {
				t.Errorf("plainProject(%q) = %q, must not contain data-relatex-plain", tc.body, got)
			}
			if got != tc.want {
				t.Errorf("plainProject(%q) = %q, want %q", tc.body, got, tc.want)
			}
		})
	}
}
