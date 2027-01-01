package mathexport

import (
	"regexp"
	"strings"
	"testing"
)

const (
	testOpen  = `<mo stretchy="false">(</mo>`
	testShut  = `<mo stretchy="false">)</mo>`
	testComma = `<mo>,</mo>`
	testIndex = `<mrow>` + testOpen + `<mi>𝑖</mi>` + testShut + `</mrow>`
)

var testName = regexp.MustCompile(`intent='(_\([^']*\))'`)

// namesIn are the names in words that a formula gets.
func namesIn(body string) string {
	root := ParseRaw(`<math><mrow>` + body + `</mrow></math>`)
	heardWhole(root)
	names := []string{}
	for _, match := range testName.FindAllStringSubmatch(root.String(), -1) {
		names = append(names, match[1])
	}
	return strings.Join(names, " ")
}

// Heard before: "cap x raised to the open paren i close paren power".
func TestRaisedLabelsAreSaidAsPrinted(t *testing.T) {
	const (
		bracketed = "_($base,_super,_open,_paren,$high,_close,_paren,_end,_super)"
		plain     = "_($base,_super,$high,_end,_super)"
	)
	argument := testOpen + `<mi>t</mi>` + testShut
	for name, form := range map[string]struct{ base, raised, after, want string }{
		"in brackets":                 {`<mi>𝑋</mi>`, testIndex, "", bracketed},
		"a one":                       {`<mi>𝐻</mi>`, `<mn>1</mn>`, "", plain},
		"a two":                       {`<mi>𝐻</mi>`, `<mn>2</mn>`, "", ""},
		"a one on a number":           {`<mn>2</mn>`, `<mn>1</mn>`, "", ""},
		"a list":                      {`<mi>𝑋</mi>`, `<mrow><mi>p</mi>` + testComma + `<mi>q</mi></mrow>`, "", plain},
		"a list in the brackets":      {`<mi>𝑋</mi>`, `<mrow><mi>f</mi>` + testOpen + `<mi>p</mi>` + testComma + `<mi>q</mi>` + testShut + `</mrow>`, "", ""},
		"a product of two brackets":   {`<mi>𝑋</mi>`, `<mrow>` + argument + argument + `</mrow>`, "", ""},
		"a binomial":                  {`<mi>𝑋</mi>`, `<mrow>` + testOpen + `<mfrac linethickness="0pt"><mi>k</mi><mn>2</mn></mfrac>` + testShut + `</mrow>`, "", ""},
		"a fraction in brackets":      {`<mi>𝑋</mi>`, `<mrow>` + testOpen + `<mfrac><mi>k</mi><mn>2</mn></mfrac>` + testShut + `</mrow>`, "", bracketed},
		"a shape":                     {`<mi>𝑣</mi>`, `<mo>▾</mo>`, "", plain},
		"a letter as text":            {`<mi>𝑈</mi>`, `<mtext>l</mtext>`, "", plain},
		"a letter on ℝ":               {`<mi>ℝ</mi>`, `<mtext>n</mtext>`, "", ""},
		"letters on a d":              {`<mi>𝑑</mi>`, `<mrow><mi>𝑟</mi><mi>𝑒</mi><mi>𝑑</mi></mrow>`, "", plain},
		"a floor":                     {`<mi>𝑞</mi>`, `<mrow><mo stretchy="false">⌊</mo><mi>n</mi><mo stretchy="false">⌋</mo></mrow>`, "", ""},
		"below a mark, with a strut":  {`<mover accent="true"><mpadded><mrow><mspace height="8pt"/><mpadded><mi>𝛽</mi></mpadded></mrow></mpadded><mo>~</mo></mover>`, testIndex, "", bracketed},
		"a mark beside its letter":    {`<mrow intent="tilde:postfix($speech-a1)"><mrow><mover accent="true"><mspace width="8pt"/><mo stretchy="false">˜</mo></mover><mspace width="0pt"/></mrow><mpadded arg="speech-a1" width="8pt"><mrow><mspace width="0pt"/><mpadded><mrow><mi>𝜷</mi></mrow></mpadded></mrow></mpadded></mrow>`, testIndex, "", bracketed},
		"an index of such a letter":   {besideAccent, `<mi>𝑅</mi>`, "", plain},
		"a power of such a letter":    {besideAccent, `<mi>𝑛</mi>`, "", ""},
		"a transpose sign":            {`<mi>𝐗</mi>`, `<mi>𝖳</mi>`, "", "_($base,_transpose)"},
		"a tangential part":           {`<mi>𝑢</mi>`, `<mo>⊤</mo>`, "", "_($base,$high)"},
		"error bars are no powers":    {`<mn>2</mn>`, `<mrow><mo>+</mo><mn>1</mn></mrow>`, "", ""},
		"a sum below a mark":          {`<mover accent="true"><mrow><mi>𝑎</mi><mo>+</mo><mi>𝑏</mi></mrow><mo>~</mo></mover>`, testIndex, "", ""},
		"an exponential":              {`<mi>𝑒</mi>`, testIndex, "", ""},
		"a bold e":                    {`<mi>𝐞</mi>`, testIndex, "", bracketed},
		"a power of ten":              {`<mn>10</mn>`, testIndex, "", ""},
		"a word":                      {`<mi>𝐸</mi>`, `<mtext>NS</mtext>`, "", plain},
		"a letter":                    {`<mi>𝑥</mi>`, `<mi>𝑛</mi>`, "", ""},
		"an index":                    {`<mi>𝑥</mi>`, `<mi>𝑗</mi>`, "", plain},
		"a capital":                   {`<mi>𝑊</mi>`, `<mi>𝑅</mi>`, "", plain},
		"a nought":                    {`<mi>𝐷</mi>`, `<mn>0</mn>`, "", plain},
		"coordinates":                 {`<mi>𝜖</mi>`, `<mrow><mi>𝜇</mi><mi>𝜈</mi></mrow>`, "", plain},
		"a dimension":                 {`<mi>ℝ</mi>`, `<mi>𝑁</mi>`, "", ""},
		"an exponential of a product": {`<mi>𝑒</mi>`, `<mrow><mi>𝑘</mi><mi>𝑡</mi></mrow>`, "", ""},
		"a derivative":                {`<mi>𝑑</mi>`, `<mi>𝑁</mi>`, "", ""},
		"a term":                      {`<mi>𝑝</mi>`, `<mrow><mi>𝑘</mi><mo>−</mo><mi>𝑖</mi></mrow>`, "", ""},
		"a letter on a function":      {`<mi>𝑢</mi>`, `<mi>𝜀</mi>`, "<mo>\u2061</mo>" + argument, plain},
		"a square of a function":      {`<mi>𝑢</mi>`, `<mn>2</mn>`, "<mo>\u2061</mo>" + argument, ""},
		"a sine":                      {`<mi>sin</mi>`, `<mi>𝑛</mi>`, argument, ""},
		"an italic T":                 {`<mi>𝑏</mi>`, `<mi>𝑇</mi>`, "", plain},
		"a transpose":                 {`<mi>𝐴</mi>`, `<mtext>T</mtext>`, "", ""},
		"a sum in the bracket":        {`<mi>𝑝</mi>`, `<mi>𝑘</mi>`, testOpen + `<mn>1</mn><mo>−</mo><mi>p</mi>` + testShut, ""},
		"a power of the bracket":      {`<mi>𝑝</mi>`, `<mi>𝑘</mi>`, testOpen + `<mi>q</mi><msup>` + testShut + `<mi>n</mi></msup>`, ""},
		"a logarithm behind":          {`<mi>𝑡</mi>`, `<mi>𝑘</mi>`, testOpen + `<mi>log</mi><mi>t</mi>` + testShut, ""},
		"a factorial behind":          {`<mi>𝑚</mi>`, `<mi>𝑘</mi>`, testOpen + `<mi>m</mi><mo>!</mo>` + testShut, ""},
	} {
		if got := namesIn(`<msup>` + form.base + form.raised + `</msup>` + form.after); got != form.want {
			t.Errorf("%s: %q, want %q", name, got, form.want)
		}
	}
	for scripts, want := range map[string]string{
		`<mi>𝑔</mi><mi>𝑇</mi>`:                                    "_($base,_sub,$low,_super,$high,_end,_super)",
		`<mi>𝑔</mi><mtext>T</mtext>`:                              "_($base,_sub,$low,_super,$high,_end,_super)",
		`<mi>𝑔</mi><mi>𝑘</mi>`:                                    "_($base,_sub,$low,_super,$high,_end,_super)",
		`<mi>𝑔</mi><mn>0</mn>`:                                    "_($base,_sub,$low,_super,$high,_end,_super)",
		`<mi>𝑔</mi><mn>4</mn>`:                                    "",
		`<mrow><mi>t</mi><mo>+</mo><mn>1</mn></mrow>` + testIndex: "_($base,_sub,$low,_end,_sub,_super,_open,_paren,$high,_close,_paren,_end,_super)",
	} {
		if got := namesIn(`<msubsup><mi>𝑏</mi>` + scripts + `</msubsup>`); got != want {
			t.Errorf("behind an index, %s: %q, want %q", scripts, got, want)
		}
	}
}

// Heard before: "0.81 sub negative 0.16, raised to the positive 0.15 power", 175 times in 10 of 160 papers, and "cap o sub i, raised to the q
// prime, power".
func TestErrorBarsAndPrimedIndicesAreNoPowers(t *testing.T) {
	const (
		less  = `<mrow><mo>−</mo><mn>0.1</mn></mrow>`
		named = "_($base,_sub,$low,_end,_sub,_super,$high,_end,_super)"
	)
	for parts, want := range map[string]string{
		`<mn>0.8</mn>` + less + `<mrow><mo>+</mo><mn>0.2</mn><mo>+</mo><mn>0.1</mn></mrow>`: named,
		`<mn>0.8</mn>` + less + `<mi>𝑛</mi>`:                                                "",
		`<mn>0.8</mn>` + less + `<mrow><mo>+</mo><mi>𝑛</mi></mrow>`:                         "",
		`<mi>𝑂</mi><mi>𝑖</mi><msup><mi>𝑞</mi><mo>′</mo></msup>`:                             "_($base,_sub,$low,_super,$high,_end,_super)",
		`<mi>𝑂</mi><mi>𝑖</mi><msup><mi>𝑞</mi><mn>2</mn></msup>`:                             "",
	} {
		if got := namesIn(`<msubsup>` + parts + `</msubsup>`); got != want {
			t.Errorf("%s: %q, want %q", parts, got, want)
		}
	}
}

// Heard before: "the cap g power of, Ind of m", "cap b raised to the flat power", "f raised to the is perpendicular to q power".
func TestRaisedPartsThatAreNoPowers(t *testing.T) {
	const (
		plain  = "_($base,_super,$high,_end,_super)"
		mark   = "_($base,$high)"
		accent = `<mover accent="true"><mi>𝜃</mi><mo>ˇ</mo></mover>`
		minus  = `<mrow><mo>−</mo><mn>1</mn></mrow>`
		half   = `<mrow><mn>1</mn><mo>/</mo><mn>2</mn></mrow>`
	)
	argument, square := testOpen+`<mi>t</mi>`+testShut, `<mo>[</mo><mn>0</mn><mo>,</mo><mi>∞</mi><mo>)</mo>`
	for form, want := range map[[3]string]string{
		{`<mi>Ind</mi>`, `<mi>𝐺</mi>`, argument}:              plain,
		{`<mi>Fac</mi>`, `<mi>𝒳</mi>`, ""}:                    plain,
		{`<mi>cm</mi>`, minus, ""}:                            "",
		{`<mi>sin</mi>`, `<mrow><mi>n</mi></mrow>`, argument}: "",
		{`<mi>𝐶</mi>`, `<mi>∞</mi>`, ""}:                      plain,
		{`<mi>ℳ</mi>`, accent, ""}:                            plain,
		{`<mi>𝑡</mi>`, accent, ""}:                            "",
		{`<mi>𝐻</mi>`, half, argument}:                        plain,
		{`<mi>𝐻</mi>`, half, ""}:                              "",
		{`<mi>𝐿</mi>`, `<mn>6</mn>`, argument}:                plain, // the space, papers2/0286
		{`<mi>𝐿</mi>`, `<mn>6</mn>`, ""}:                      "",
		{`<mi>𝐿</mi>`, `<mn>2</mn>`, argument}:                "",
		{`<mi>𝑥</mi>`, `<mn>4</mn>`, testOpen + `<mn>1</mn><mo>−</mo><mi>p</mi>` + testShut}: "",
		{`<mi>sin</mi>`, `<mn>4</mn>`, argument}:                                             "",
		{`<mi>𝐶</mi>`, `<mn>0</mn>`, square}:                                                 plain,
		{`<mi>vec</mi>`, minus, `<mo>[</mo><mi>w</mi><mo>]</mo>`}:                            "_($base,_inverse)",
		{`<mi>𝐶</mi>`, `<mn>0</mn>`, argument}:                                               plain,
		{`<mi>𝑌</mi>`, `<mi>𝜀</mi>`, testOpen + `<mn>0</mn>` + testShut}:                     plain,
		{`<mi>𝐹</mi>`, minus, argument}:                                                      "_($base,_inverse)",
		{`<mi>𝑥</mi>`, minus, ""}:                                                            "",
		{`<mi>𝐵</mi>`, `<mo>♭</mo>`, ""}:                                                     mark,
		{`<mi>𝑉</mi>`, `<mo>⊥</mo>`, argument}:                                               mark,
		{`<mi>𝑥</mi>`, `<mo>∗</mo>`, argument}:                                               "",
		{`<mi>𝑓</mi>`, `<mrow><mo>⊥</mo><mi>q</mi></mrow>`, argument}:                        plain,
		{`<mi>𝒜</mi>`, `<msub><mo>⊥</mo><mn>1</mn></msub>`, ""}:                              plain,
		{`<mi>𝑡</mi>`, `<mrow><mo>′</mo><mo>⊥</mo></mrow>`, ""}:                              plain,
		{`<mi>𝑡</mi>`, `<mrow><mo>′</mo><mo>′</mo></mrow>`, ""}:                              "",
	} {
		if got := namesIn(`<msup>` + form[0] + form[1] + `</msup>` + form[2]); got != want {
			t.Errorf("%s: %q, want %q", form, got, want)
		}
	}
}

func TestAPerpThatAScriptBeginsWith(t *testing.T) {
	for form, want := range map[string]int{
		`<msup><mi>f</mi><mrow><mo>⊥</mo><mi>q</mi></mrow></msup>`:           1,
		`<msup><mi>A</mi><msub><mo>⊥</mo><mn>1</mn></msub></msup>`:           1,
		`<msup><mi>t</mi><mrow><mo>′</mo><mo>⊥</mo></mrow></msup>`:           1,
		`<msub><mi>x</mi><mrow><mi>a</mi><mo>⊥</mo><mi>b</mi></mrow></msub>`: 0,
		`<mi>a</mi><mo>⊥</mo><mi>b</mi>`:                                     0,
	} {
		root := ParseRaw(`<math><mrow>` + form + `</mrow></math>`)
		heardWhole(root)
		if got := strings.Count(root.String(), "intent='perp'"); got != want {
			t.Errorf("%s: %d, want %d", form, got, want)
		}
	}
}

// Heard before: "close brace sub i is equal to 1 end sub, to the n-th power".
// Said as ranges by the first version: values at two places, and marks that are no end.
func TestValuesAtPlacesAreNoRanges(t *testing.T) {
	scripts := func(open, body, shut, letter, high string) string {
		return `<mo stretchy="false">` + open + `</mo>` + body + `<msubsup><mo stretchy="false">` + shut + `</mo><mrow><mi>` + letter + `</mi><mo>=</mo><mn>0</mn></mrow>` + high + `</msubsup>`
	}
	const item, end = `<msub><mi>𝑥</mi><mi>𝑖</mi></msub>`, `<mi>𝑛</mi>`
	if namesIn(scripts("(", item, ")", "𝑖", end)) == "" {
		t.Error("the sequence is a range")
	}
	for name, body := range map[string]string{
		"an exponent":   scripts("[", `<msup><mi>𝑒</mi><mrow><mo>−</mo><mi>𝑖</mi></mrow></msup>`, "]", "𝑖", end),
		"an e":          scripts("(", `<msup><mi>𝑒</mi><mi>𝑖</mi></msup>`, ")", "𝑖", end),
		"a derivative":  scripts("[", `<msub><mi>𝑢</mi><mi>𝑥</mi></msub><mi>𝑣</mi>`, "]", "𝑥", end),
		"inside a word": scripts("{", `<msub><mi>𝐹</mi><mi>max</mi></msub>`, "}", "𝑥", end),
		"a transpose":   scripts("(", item, ")", "𝑖", `<mo>⊤</mo>`),
		"a prime":       scripts("(", item, ")", "𝑖", `<mo>′</mo>`),
		"an inverse":    scripts("(", item, ")", "𝑖", `<mrow><mo>−</mo><mn>1</mn></mrow>`),
		"a word":        scripts("(", item, ")", "𝑖", `<mtext>obs</mtext>`),
		"in brackets":   scripts("(", item, ")", "𝑖", testIndex),
		"a square":      scripts("(", item, ")", "𝑖", `<mn>2</mn>`),
	} {
		if got := namesIn(body); strings.Contains(got, "_from") {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestScriptsOfBracketsAreRanges(t *testing.T) {
	const (
		item = `<msub><mi>𝑥</mi><mi>𝑖</mi></msub>`
		low  = `<mrow><mi>𝑖</mi><mo>=</mo><mn>1</mn></mrow>`
		open = `<mo stretchy="false">{</mo>`
		shut = `<mo stretchy="false">}</mo>`
	)
	want := "_(_open,_brace,$body,_close,_brace,_from,$low,_to,$high)"
	for name, form := range map[string]struct{ body, want string }{
		"flat":               {open + item + `<msubsup>` + shut + low + `<mi>𝑛</mi></msubsup>`, want},
		"the group as base":  {`<msubsup><mrow>` + open + item + shut + `</mrow>` + low + `<mi>𝑛</mi></msubsup>`, want},
		"up to n − 1":        {open + item + `<msubsup>` + shut + low + `<mrow><mi>𝑛</mi><mo>−</mo><mn>1</mn></mrow></msubsup>`, strings.Replace(want, "$high", "$high,_end,_range", 1)},
		"a value at places":  {`<mo stretchy="false">[</mo><mi>F</mi>` + testOpen + `<mi>𝑖</mi>` + testShut + `<msubsup><mo stretchy="false">]</mo>` + low + `<mi>𝑛</mi></msubsup>`, ""},
		"an index on top":    {open + `<msubsup><mi>𝑢</mi><mi>𝑑</mi><mi>𝑖</mi></msubsup><msubsup>` + shut + low + `<mi>𝑛</mi></msubsup>`, want + " _($base,_sub,$low,_super,$high,_end,_super)"},
		"no equation":        {open + item + `<msubsup>` + shut + `<mi>𝑖</mi><mi>𝑛</mi></msubsup>`, ""},
		"a sum":              {`<msubsup><mo>∑</mo>` + low + `<mi>𝑛</mi></msubsup>` + item, ""},
		"another bracket":    {testOpen + item + `<msubsup>` + shut + low + `<mi>𝑛</mi></msubsup>`, ""},
		"behind another one": {open + item + shut + open + item + `<msubsup>` + shut + low + `<mi>𝑛</mi></msubsup>`, want},
	} {
		if got := namesIn(form.body); got != form.want {
			t.Errorf("%s: %q, want %q", name, got, form.want)
		}
	}
}

// Heard before: "u evaluated at cap d".
func TestABarWithASetRestricts(t *testing.T) {
	bar := func(low string) string { return `<msub><mo stretchy="false">|</mo>` + low + `</msub>` }
	const (
		edge  = `<mrow><mi>∂</mi><mi>𝐷</mi></mrow>`
		comma = `<mo>,</mo>`
		group = testOpen + `<mi>f</mi><mo>+</mo><mi>g</mi>` + testShut
		pair  = `<mo stretchy="false">|</mo><mi>𝑆</mi><mo stretchy="false">|</mo>`
	)
	for body, restricts := range map[string]bool{
		`<mi>𝑢</mi>` + bar(edge):         true,
		`<mi>𝑢</mi>` + bar(`<mi>ℝ</mi>`): true,
		`<mi>𝑢</mi>` + bar(`<mrow><mo>[</mo><mi>a</mi>`+comma+`<mi>b</mi><mo>]</mo></mrow>`):                            true,
		`<mi>𝑢</mi>` + bar(`<mrow><mi>𝐴</mi><mo>∩</mo><mi>𝐵</mi></mrow>`):                                               true,
		pair + `<mo>+</mo><mi>𝑢</mi>` + bar(edge):                                                                       true,
		`<mi>𝑢</mi>` + bar(`<mrow><mi>Spec</mi><mi>𝕜</mi></mrow>`):                                                      true,
		`<mi>𝑢</mi>` + bar(`<mrow><mi>∂</mi><msub><mi>Ω</mi><mi>𝑗</mi></msub></mrow>`):                                  true,
		`<mi>𝑟</mi>` + bar(`<msub><mi>𝐺</mi><msub><mi>𝐸</mi><mi>𝑣</mi></msub></msub>`):                                  true,
		`<mi>𝑟</mi>` + bar(`<msub><mi>𝐺</mi><msub><mi>𝐸</mi><mi>𝑛</mi></msub></msub>`):                                  false,
		`<mi>𝜋</mi>` + bar(`<mrow><msub><mi>𝑃</mi><mi>𝛼</mi></msub><mrow><mo>(</mo><mi>𝐹</mi><mo>)</mo></mrow></mrow>`): true, // the points of a group
		`<mi>𝜋</mi>` + bar(`<mrow><mi>𝑇</mi><mrow><mo>(</mo><mi>𝐾</mi><mo>)</mo></mrow></mrow>`):                        false,
		`<mi>𝜋</mi>` + bar(`<mrow><mi>𝑝</mi><mrow><mo>(</mo><mi>𝐹</mi><mo>)</mo></mrow></mrow>`):                        false,
		`<mi>𝑢</mi>` + bar(`<mi>Spec</mi>`):                                                                             false,
		`<mi>𝑢</mi>` + bar(`<mi>𝐷</mi>`):                                                                                false, // a point, a value
		`<mi>𝑢</mi>` + bar(`<mrow><mo>(</mo><mn>2</mn><mo>)</mo></mrow>`):                                               false,
		`<mi>𝑢</mi>` + bar(`<mrow><mi>𝑡</mi><mo>=</mo><mn>0</mn></mrow>`):                                               false,
		`<mi>𝑢</mi>` + bar(`<mn>0</mn>`):                                                                                false,
		`<mo stretchy="false">|</mo><mi>𝑆</mi>` + bar(edge):                                                             false,
		group + bar(edge): true,
		`<mi>𝑟</mi>` + bar(`<msub><mi>𝐺</mi><msub><mi>𝐹</mi><mi>𝑣</mi></msub></msub>`):   true,
		`<mi>𝑟</mi>` + bar(`<msub><mi>𝑇</mi><mi>𝐻</mi></msub>`):                          false, // a temperature
		`<mi>𝑟</mi>` + bar(`<msub><mi>𝐺</mi><mi>𝑛</mi></msub>`):                          false,
		group + bar(`<mrow><mo>(</mo><mi>a</mi>`+comma+`<mi>b</mi><mo>)</mo></mrow>`):    false, // a point
		`<mi>𝛽</mi>` + bar(`<msub><mi>𝐺</mi><mi>𝑁</mi></msub>`):                          false, // a constant
		`<mi>𝑟</mi>` + bar(`<msub><mi>𝐼</mi><mi>𝐾</mi></msub>`):                          true,
		`<mfrac><mi>𝐴</mi><mi>𝑡</mi></mfrac>` + bar(`<msub><mi>𝐺</mi><mi>𝐹</mi></msub>`): false, // a derivative at a value
		`<mi>𝑢</mi>` + bar(edge) + group:                                                 false,
		`<mphantom><mi>𝑢</mi></mphantom>` + bar(edge):                                    false, // nothing before it is printed
		`<mo>=</mo>` + bar(edge): false,
	} {
		if got := namesIn(body) == "_(_restricted,_to,$low)"; got != restricts {
			t.Errorf("%s: %v", body, got)
		}
	}
}

// Heard before: "close paren; times, restricted to".
func TestARestrictionOfABracketIsNoFactor(t *testing.T) {
	bar := `<msub><mo stretchy="false">|</mo><mrow><mi>∂</mi><mi>𝐷</mi></mrow></msub>`
	for body, separators := range map[string]int{
		testOpen + `<mi>f</mi><mo>+</mo><mi>g</mi>` + testShut + bar: 1,
		`<mi>𝑢</mi>` + bar: 0,
	} {
		root := ParseRaw(`<math><mrow>` + body + `</mrow></math>`)
		if heardWhole(root); strings.Count(root.String(), invisibleSeparator) != separators {
			t.Errorf("%s: %s", body, root)
		}
	}
}

// besideAccent is a letter with its mark beside it, over an empty box (papers2/0482: the export ended here).
const besideAccent = `<mrow intent="tilde:postfix($speech-a1)"><mrow><mover accent="true"><mrow><mspace width="8pt"/><mspace width="0pt"/></mrow><mo stretchy="false">˜</mo></mover></mrow>` +
	`<mpadded arg="speech-a1" width="8pt"><mrow><mi>𝜷</mi></mrow></mpadded></mrow>`
