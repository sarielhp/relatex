package mathexport

import (
	"strings"
	"testing"
)

// Each formula was heard wrong by MathCAT 0.7.7 (tools/mathcat): f of times, P of A divides B, the set x divides x, varies with 60, b dot, C divides s.
func TestSignsAreNamedByTheirPlace(t *testing.T) {
	const open, end = `<math xmlns="http://www.w3.org/1998/Math/MathML">`, `</math>`
	const bar, squared = `<mo stretchy="false">|</mo>`, `<msup><mo stretchy="false">|</mo><mn>2</mn></msup>`
	const dot, named = `<mo>⋅</mo>`, `<mo intent="dot">⋅</mo>`
	for name, form := range map[string][2]string{
		"an argument":                       {`<mi>f</mi><mrow><mo>(</mo>` + dot + `<mo>)</mo></mrow>`, `<mi>f</mi><mrow><mo>(</mo>` + named + `<mo>)</mo></mrow>`},
		"two arguments":                     {`<mo>⟨</mo>` + dot + `<mo>,</mo>` + dot + `<mo>⟩</mo>`, `<mo>⟨</mo>` + named + `<mo>,</mo>` + named + `<mo>⟩</mo>`},
		"between bars":                      {`<mo>‖</mo>` + dot + `<mo>‖</mo>`, `<mo>‖</mo>` + named + `<mo>‖</mo>`},
		"an index":                          {`<msub><mi>a</mi><mrow><mi>i</mi>` + dot + `</mrow></msub>`, `<msub><mi>a</mi><mrow><mi>i</mi>` + named + `</mrow></msub>`},
		"a product":                         {`<mi>a</mi>` + dot + `<mi>b</mi>`, ""},
		"a product with a length":           {`<mi>a</mi>` + dot + `<mo>|</mo><mi>b</mi><mo>|</mo>`, ""},
		"a product over two lines":          {`<mtable><mtr><mtd><mi>a</mi>` + dot + `</mtd></mtr></mtable>`, ""},
		"a lower exclamation mark":          {`<msub><mi>π</mi><mo>!</mo></msub>`, `<msub><mi>π</mi><mo intent="exclamation-point">!</mo></msub>`},
		"such a mark as a letter":           {`<msub><mi>π</mi><mi>!</mi></msub>`, `<msub><mi>π</mi><mi intent="exclamation-point">!</mi></msub>`},
		"stars as letters":                  {`<mn>0</mn><mi>∗</mi><mi>∗</mi>`, `<mn>0</mn><mi intent="star">∗</mi><mi intent="star">∗</mi>`},
		"a star alone":                      {`<mrow><mo lspace="0" rspace="0">∗</mo></mrow>`, `<mrow><mo intent="star" lspace="0" rspace="0">∗</mo></mrow>`},
		"a star as an exponent":             {`<msup><mi>x</mi><mo>∗</mo></msup>`, ""},
		"a star with an index":              {`<msub><mo>∗</mo><mi>G</mi></msub>`, ""},
		"a factorial":                       {`<mi>n</mi><mo>!</mo>`, ""},
		"a star and a sign in a script":     {`<msup><mi>D</mi><mrow><mo>∗</mo><mo>+</mo></mrow></msup>`, `<msup><mi>D</mi><mrow><mo intent="star">∗</mo><mo>+</mo></mrow></msup>`},
		"two stars":                         {`<mn>0</mn><mo>∗</mo><mo>∗</mo>`, `<mn>0</mn><mo intent="star">∗</mo><mo intent="star">∗</mo>`},
		"a mode":                            {`<mi>f</mi><mrow><mo>(</mo><mtext>mode</mtext><mo>,</mo><mi>k</mi><mo>)</mo></mrow>`, ""},
		"a factorial times":                 {`<mi>n</mi><mo>!</mo><mo>∗</mo>`, ""},
		"a definition":                      {`<mi>q</mi><mo>:</mo><mo>=</mo><mn>2</mn>`, `<mi>q</mi><mo intent="_">:</mo><mo intent="is-defined-as">=</mo><mn>2</mn>`},
		"a rule of a grammar":               {`<mi>q</mi><mo>:</mo><mo>:</mo><mo>=</mo><mn>2</mn>`, `<mi>q</mi><mo intent="_">:</mo><mo intent="_">:</mo><mo intent="is-defined-as">=</mo><mn>2</mn>`},
		"a definition backwards":            {`<mi>q</mi><mo>=</mo><mo>:</mo><mi>p</mi>`, `<mi>q</mi><mo intent="_">=</mo><mo intent="defines">:</mo><mi>p</mi>`},
		"a longer chain":                    {`<mi>q</mi><mo>:</mo><mo>=</mo><mo>:</mo><mi>p</mi>`, ""},
		"the sign alone":                    {`<mo>=</mo><mo>:</mo>`, ""},
		"one sign for both":                 {`<mi>q</mi><mo>≔</mo><mi>p</mi>`, `<mi>q</mi><mo intent="is-defined-as">≔</mo><mi>p</mi>`},
		"a typed colon as a ratio":          {`<mi>f</mi><mo>∶</mo><mi>A</mi><mo>→</mo><mi>B</mi>`, `<mi>f</mi><mo intent="colon">∶</mo><mi>A</mi><mo>→</mo><mi>B</mi>`},
		"a definition with a ratio sign":    {`<mi>q</mi><mo>∶</mo><mo>=</mo><mn>2</mn>`, `<mi>q</mi><mo intent="_">∶</mo><mo intent="is-defined-as">=</mo><mn>2</mn>`},
		"the colon command of unicode-math": {`<mi>f</mi><mi>∶</mi><mi>A</mi>`, `<mi>f</mi><mi intent="colon">∶</mi><mi>A</mi>`},
		"a ratio":                           {`<mn>8</mn><mo>∶</mo><mn>1</mn>`, ""},
		"a colon apart":                     {`<mi>q</mi><mo>:</mo><mi>p</mi><mo>=</mo><mn>2</mn>`, ""},
		"strings joined and stored":         {`<mi>c</mi><mo>=</mo><mi>a</mi><mo lspace="0.278em" rspace="0.278em">∥</mo><mi>b</mi>`, `<mi>c</mi><mo>=</mo><mi>a</mi><mo intent="double-bar" lspace="0.278em" rspace="0.278em">∥</mo><mi>b</mi>`},
		"strings joined for a function":     {`<mi>H</mi><mo>(</mo><mi>m</mi><mo lspace="0.278em" rspace="0.278em">∥</mo><mi>r</mi><mo>)</mo>`, `<mi>H</mi><mo>(</mo><mi>m</mi><mo intent="double-bar" lspace="0.278em" rspace="0.278em">∥</mo><mi>r</mi><mo>)</mo>`},
		"three strings joined":              {`<mi>a</mi><mo lspace="0.278em" rspace="0.278em">∥</mo><mi>b</mi><mo lspace="0.278em" rspace="0.278em">∥</mo><mi>c</mi>`, `<mi>a</mi><mo intent="double-bar" lspace="0.278em" rspace="0.278em">∥</mo><mi>b</mi><mo intent="double-bar" lspace="0.278em" rspace="0.278em">∥</mo><mi>c</mi>`},
		"two parallel lines":                {`<mi>g</mi><mo lspace="0.278em" rspace="0.278em">∥</mo><mi>h</mi>`, ""},
		"parallel lines in a remark":        {`<mo>(</mo><mi>g</mi><mo lspace="0.278em" rspace="0.278em">∥</mo><mi>h</mi><mo>)</mo>`, ""},
		"parallel lines and an equation":    {`<mi>g</mi><mo lspace="0.278em" rspace="0.278em">∥</mo><mi>h</mi><mo>,</mo><mi>a</mi><mo>=</mo><mi>b</mi>`, ""},
		"a double slash":                    {`<mi>X</mi><mo>/</mo><mspace width="0pt"/><mo>/</mo><mi>N</mi>`, `<mi>X</mi><mo intent="slash">/</mo><mspace width="0pt"/><mo intent="slash">/</mo><mi>N</mi>`},
		"a slash":                           {`<mi>X</mi><mo>/</mo><mi>N</mi>`, ""},
		"a star and a transpose":            {`<msup><mi>x</mi><mrow><mo>∗</mo><mi>⊤</mi></mrow></msup>`, `<msup><mi>x</mi><mrow><mo intent="star">∗</mo><mi>⊤</mi></mrow></msup>`},
		"two stars and a plus":              {`<msup><mi>x</mi><mrow><mo>∗</mo><mo>∗</mo><mo>+</mo></mrow></msup>`, `<msup><mi>x</mi><mrow><mo intent="star">∗</mo><mo intent="star">∗</mo><mo>+</mo></mrow></msup>`},
		"a product in a script":             {`<msup><mi>x</mi><mrow><mi>a</mi><mo>∗</mo><mi>b</mi></mrow></msup>`, ""},
		"independence":                      {`<mi>X</mi><mo>⫫</mo><mi>Y</mi>`, `<mi>X</mi><mo intent="is-independent-of">⫫</mo><mi>Y</mi>`},
		"independence given another":        {`<mi>X</mi><mo>⫫</mo><mi>Y</mi><mo>∣</mo><mi>Z</mi>`, `<mi>X</mi><mo intent="is-independent-of">⫫</mo><mi>Y</mi><mo intent="given">∣</mo><mi>Z</mi>`},
		"a length after independence":       {`<mi>X</mi><mo>⫫</mo><mo>|</mo><mi>Y</mi><mo>|</mo>`, `<mi>X</mi><mo intent="is-independent-of">⫫</mo><mo>|</mo><mi>Y</mi><mo>|</mo>`},
		"a mean given a variable":           {`<msub><mi>𝔼</mi><mrow><mi>Y</mi><mo>∣</mo><mi>U</mi></mrow></msub>`, `<msub><mi>𝔼</mi><mrow><mi>Y</mi><mo intent="given">∣</mo><mi>U</mi></mrow></msub>`},
		"a letter E with a divisor":         {`<msub><mi>𝐸</mi><mrow><mi>Y</mi><mo>∣</mo><mi>U</mi></mrow></msub>`, ""},
		"a ring":                            {`<mover accent="true"><mi>X</mi><mo>˚</mo></mover>`, `<mover accent="true"><mi>X</mi><mo intent="ring">˚</mo></mover>`},
		"degrees":                           {`<mn>5</mn><mo>˚</mo>`, ""},
		"independence in a graph":           {`<mi>X</mi><msub><mo>⫫</mo><mi>G</mi></msub><mi>Y</mi>`, `<mi>X</mi><msub><mo intent="is-independent-of">⫫</mo><mi>G</mi></msub><mi>Y</mi>`},
		"such a sign with a mark over it":   {`<mi>X</mi><mover><msub><mrow><mo>⫫</mo></mrow><mi>G</mi></msub><mo>~</mo></mover><mi>Y</mi>`, `<mi>X</mi><mover><msub><mrow><mo intent="is-independent-of">⫫</mo></mrow><mi>G</mi></msub><mo>~</mo></mover><mi>Y</mi>`},
		"the sign of independence alone":    {`<mrow><mo>(</mo><mo>⫫</mo><mo>)</mo></mrow>`, ""},
		"such a sign with a foot alone":     {`<msub><mo>⫫</mo><mi>G</mi></msub>`, ""},
		"a convolution":                     {`<mi>f</mi><mo>∗</mo><mi>g</mi>`, ""},
		"a modulus":                         {`<mn>0</mn><mrow><mo>(</mo><mi>mod</mi><mi>k</mi><mo>)</mo></mrow>`, "<mn>0</mn><mo>\u2063</mo><mrow><mo>(</mo><mi>mod</mi><mi>k</mi><mo>)</mo></mrow>"},
		"a divided matrix":                  {`<mo>(</mo><mi>𝐴</mi><mo>|</mo><mi>𝑥</mi><mo>)</mo>`, `<mo>(</mo><mi>𝐴</mi><mo intent="bar">|</mo><mi>𝑥</mi><mo>)</mo>`},
		"a product of two vectors":          {`<mo>(</mo><mi>𝑥</mi><mo>|</mo><mi>𝑦</mi><msub><mo>)</mo><mi>𝐻</mi></msub>`, `<mo>(</mo><mi>𝑥</mi><mo intent="bar">|</mo><mi>𝑦</mi><msub><mo>)</mo><mi>𝐻</mi></msub>`},
		"a bracket":                         {`<mo>⟨</mo><mi>𝑎</mi><mo>|</mo><mi>𝑏</mi><mo>⟩</mo>`, `<mo>⟨</mo><mi>𝑎</mi><mo intent="bar">|</mo><mi>𝑏</mi><mo>⟩</mo>`},
		"a state behind a term":             {`<mi>Γ</mi><mo>|</mo><mi>Ω</mi><mo>⟩</mo>`, `<mi>Γ</mi><mo intent="bar">|</mo><mi>Ω</mi><mo>⟩</mo>`},
		"a state behind a number in bars":   {`<mo>|</mo><mi>c</mi><mo>|</mo><mo>|</mo><mi>x</mi><mo>⟩</mo>`, ""},
		"a state behind a sign":             {`<mi>a</mi><mo>+</mo><mo>|</mo><mi>x</mi><mo>⟩</mo>`, ""},
		"an operator between two states":    {`<mo>⟨</mo><mi>a</mi><mo>|</mo><mi>A</mi><mo>|</mo><mi>b</mi><mo>⟩</mo>`, ""},
		"a relation in brackets":            {`<mo>(</mo><mi>𝐴</mi><mo>∣</mo><mi>𝑥</mi><mo>)</mo>`, ""},
		"a condition":                       {`<mi>P</mi><mo>[</mo><mi>A</mi><mo>|</mo><mi>B</mi><mo>]</mo>`, `<mi>P</mi><mo>[</mo><mi>A</mi><mo intent="given">|</mo><mi>B</mi><mo>]</mo>`},
		"a condition with an index":         {`<msub><mi>p</mi><mi>θ</mi></msub><mrow><mo>(</mo><mi>x</mi><mo>∣</mo><mi>y</mi><mo>)</mo></mrow>`, `<msub><mi>p</mi><mi>θ</mi></msub><mrow><mo>(</mo><mi>x</mi><mo intent="given">∣</mo><mi>y</mi><mo>)</mo></mrow>`},
		"a length as argument":              {`<mi>f</mi><mo>(</mo><mo>|</mo><mi>x</mi><mo>|</mo><mo>)</mo>`, ""},
		"a sum of lengths":                  {`<mi>f</mi><mo>(</mo><mn>1</mn><mo>+</mo><mo>|</mo><mi>x</mi><mo>|</mo><mo>+</mo><mn>1</mn><mo>)</mo>`, ""},
		"a divisor":                         {`<mi>a</mi><mo>∣</mo><mi>b</mi>`, ""},
		"a divisor in brackets":             {`<mo>+</mo><mo>(</mo><mi>a</mi><mo>∣</mo><mi>b</mi><mo>)</mo>`, ""},
		"a set": {`<mo>{</mo><mi>x</mi><mo>∈</mo><mi>S</mi><mo>∣</mo><mi>x</mi><mo>&gt;</mo><mn>0</mn><mo>}</mo>`,
			`<mo>{</mo><mrow><mi>x</mi><mo>∈</mo><mi>S</mi></mrow><mo>∣</mo><mrow><mi>x</mi><mo>&gt;</mo><mn>0</mn></mrow><mo>}</mo>`},
		"a set of one letter": {`<mo>{</mo><mi>x</mi><mo>|</mo><mi>x</mi><mo>&gt;</mo><mn>0</mn><mo>}</mo>`,
			`<mo>{</mo><mi>x</mi><mo>|</mo><mrow><mi>x</mi><mo>&gt;</mo><mn>0</mn></mrow><mo>}</mo>`},
		"a set of one letter behind a relation": {`<mo>{</mo><mi>x</mi><mo>∣</mo><mi>x</mi><mo>&gt;</mo><mn>0</mn><mo>}</mo>`,
			`<mo>{</mo><mi>x</mi><mo intent="such-that">∣</mo><mrow><mi>x</mi><mo>&gt;</mo><mn>0</mn></mrow><mo>}</mo>`},
		"a set with a colon": {`<mo>{</mo><mi>x</mi><mo>:</mo><mi>x</mi><mo>&gt;</mo><mn>0</mn><mo>}</mo>`,
			`<mo>{</mo><mi>x</mi><mo>:</mo><mrow><mi>x</mi><mo>&gt;</mo><mn>0</mn></mrow><mo>}</mo>`},
		"a map": {`<mo>{</mo><mi>f</mi><mo>:</mo><mi>A</mi><mo>→</mo><mi>B</mi><mo>}</mo>`, ""},
		"a set that begins with a sign": {`<mo>{</mo><mo>−</mo><mi>x</mi><mo>∣</mo><mi>x</mi><mo>&gt;</mo><mn>0</mn><mo>}</mo>`,
			`<mo>{</mo><mo>−</mo><mi>x</mi><mo intent="such-that">∣</mo><mi>x</mi><mo>&gt;</mo><mn>0</mn><mo>}</mo>`},
		"a length in braces":             {`<mo>{</mo><mo>|</mo><mi>x</mi><mo>|</mo><mo>&gt;</mo><mn>0</mn><mo>}</mo>`, ""},
		"about a number":                 {`<mo>∼</mo><mn>60</mn>`, `<mo intent="about">∼</mo><mn>60</mn>`},
		"about an angle":                 {`<mo>∼</mo><msup><mn>2</mn><mo>∘</mo></msup>`, `<mo intent="about">∼</mo><msup><mn>2</mn><mo>∘</mo></msup>`},
		"about, the number in the text":  {`<mo>∼</mo>`, `<mo intent="about">∼</mo>`},
		"a raised sign":                  {`<msup><mi>x</mi><mo>∼</mo></msup>`, `<msup><mi>x</mi><mo intent="tilde">∼</mo></msup>`},
		"a rounded argument":             {`<mo>⌊</mo>` + dot + `<mo>⌋</mo>`, `<mo>⌊</mo>` + named + `<mo>⌋</mo>`},
		"a condition over a brace":       {`<munder><mrow><mi>P</mi><mo>(</mo><mi>A</mi><mo>|</mo><mi>B</mi><mo>)</mo></mrow><mo>⏟</mo></munder>`, `<munder><mrow><mi>P</mi><mo>(</mo><mi>A</mi><mo intent="given">|</mo><mi>B</mi><mo>)</mo></mrow><mo>⏟</mo></munder>`},
		"an ellipsis":                    {`<mn>1</mn><mo>,</mo>` + dot + dot + dot + `<mo>,</mo><mi>n</mi>`, `<mn>1</mn><mo>,</mo>` + named + named + named + `<mo>,</mo><mi>n</mi>`},
		"a raised argument":              {`<msup><mi>x</mi><mo>⋅</mo></msup>`, `<msup><mi>x</mi><mo intent="dot">⋅</mo></msup>`},
		"a relation":                     {`<mi>x</mi><mo>∼</mo><mi>y</mi>`, `<mi>x</mi><mo intent="is-similar-to">∼</mo><mi>y</mi>`},
		"a relation to a letter":         {`<mo>∼</mo><mi>N</mi>`, `<mo intent="tilde">∼</mo><mi>N</mi>`},
		"a quotient by a sign in braces": {`<mi>S</mi><mo>/</mo><mi>∼</mi>`, `<mi>S</mi><mo>/</mo><mi intent="tilde">∼</mi>`},
		"a quotient":                     {`<mi>S</mi><mo>/</mo><mo>∼</mo>`, `<mi>S</mi><mo>/</mo><mo intent="tilde">∼</mo>`},
		"a stop in a table":              {`<mtable><mtr><mtd><mi>b</mi><mo>.</mo></mtd></mtr></mtable>`, `<mtable><mtr><mtd><mi>b</mi><mo intent="_">.</mo></mtd></mtr></mtable>`},
		"a stop before a space":          {`<mi>b</mi><mo>.</mo><mspace width="1em"/>`, `<mi>b</mi><mo intent="_">.</mo><mspace width="1em"/>`},
		"a stop before the TeX":          {`<semantics><mrow><mi>b</mi><mo>.</mo><mspace width="1em"/></mrow><annotation>b .</annotation></semantics>`, `<semantics><mrow><mi>b</mi><mo intent="_">.</mo><mspace width="1em"/></mrow><annotation>b .</annotation></semantics>`},
		"the norm of a space":            {`<mo>‖</mo>` + dot + `<msub><mo>‖</mo><mi>H</mi></msub>`, `<mo>‖</mo>` + named + `<msub><mo>‖</mo><mi>H</mi></msub>`},
		"a product of lengths":           {`<mo>|</mo><mi>A</mi><mo>|</mo>` + dot + `<mo>|</mo><mi>B</mi><mo>|</mo>`, ""},
		"a relation with an index":       {`<mi>x</mi><msub><mo>∼</mo><mn>2</mn></msub><mi>y</mi>`, `<mi>x</mi><msub><mo intent="is-similar-to">∼</mo><mn>2</mn></msub><mi>y</mi>`},
		"a divisor in a set": {`<mo>{</mo><mi>d</mi><mo>:</mo><mi>d</mi><mo stretchy="false">∣</mo><mi>n</mi><mo>}</mo>`,
			`<mo>{</mo><mi>d</mi><mo>:</mo><mrow><mi>d</mi><mo stretchy="false">∣</mo><mi>n</mi></mrow><mo>}</mo>`},
		"a set of maps": {`<mo>{</mo><mi>f</mi><mo>:</mo><mi>A</mi><mo stretchy="false">→</mo><mi>B</mi><mo>∣</mo><mi>f</mi><mo>=</mo><mi>g</mi><mo>}</mo>`,
			`<mo>{</mo><mrow><mi>f</mi><mo>:</mo><mi>A</mi><mo stretchy="false">→</mo><mi>B</mi></mrow><mo>∣</mo><mrow><mi>f</mi><mo>=</mo><mi>g</mi></mrow><mo>}</mo>`},
		"a number divides":    {`<mi>P</mi><mo>(</mo><mn>2</mn><mo>∣</mo><mi>X</mi><mo>)</mo>`, ""},
		"a divisor indicator": {`<mi>I</mi><mo>(</mo><mi>d</mi><mo>∣</mo><mi>n</mi><mo>)</mo>`, ""},
		"lengths behind the bar of a set": {`<mi>x</mi><mo>|</mo>` + bar + `<mi>x</mi>` + squared + `<mo>+</mo>` + bar + `<mi>y</mi>` + squared,
			`<mi>x</mi><mo>|</mo><mrow>` + bar + `<mi>x</mi>` + squared + `</mrow><mo>+</mo><mrow>` + bar + `<mi>y</mi>` + squared + `</mrow>`},
		"a divisor and a value at a place": {`<mi>a</mi>` + bar + `<mi>b</mi><mo>,</mo><mi>f</mi>` + `<msub>` + bar + `<mn>0</mn></msub>`, ""},
		"a length with an index":           {`<mi>C</mi>` + bar + `<mi>u</mi><msub>` + bar + `<mi>p</mi></msub>`, `<mi>C</mi><mrow>` + bar + `<mi>u</mi><msub>` + bar + `<mi>p</mi></msub></mrow>`},
		"an operator between bars":         {`<mi>C</mi>` + bar + `<mo>∇</mo>` + squared, ""},
		"a stop at the end":                {`<mi>b</mi><mo>.</mo>`, ""},
		"three dots":                       {`<mtable><mtr><mtd><mo>.</mo><mo>.</mo><mo>.</mo></mtd></mtr></mtable>`, ""},
		"a length to a power": {`<mi>C</mi><mo stretchy="false">|</mo><mi>s</mi><msup><mo stretchy="false">|</mo><mn>2</mn></msup>`,
			`<mi>C</mi><mrow><mo stretchy="false">|</mo><mi>s</mi><msup><mo stretchy="false">|</mo><mn>2</mn></msup></mrow>`},
		"a value at a place": {`<mi>f</mi><msub><mo stretchy="false">|</mo><mn>0</mn></msub><mo>+</mo><mi>x</mi>`, ""},
		"bars that stretch":  {`<mi>C</mi><mo>|</mo><mi>s</mi><msup><mo>|</mo><mn>2</mn></msup>`, ""},
	} {
		root := ParseRaw(open + form[0] + end)
		changed := heardWhole(root)
		want := form[1]
		if want == "" {
			want = form[0]
		}
		if got := root.String(); got != ParseRaw(open+want+end).String() || changed != (form[1] != "") {
			t.Errorf("%s: %s, changed %v", name, got, changed)
		}
		if heardWhole(root) {
			t.Errorf("%s: changed again at the second time", name)
		}
	}
}

// ||f||_p was heard as "the absolute value of the absolute value of f; sub p".
func TestANormTypedAsSingleBarsIsOne(t *testing.T) {
	const open, end = `<math xmlns="http://www.w3.org/1998/Math/MathML">`, `</math>`
	const bar = `<mo lspace="0" rspace="0" stretchy="false">|</mo>`
	const box = `<mpadded depth="0" height="0.5em">`
	const wide = `<mo lspace="0.2em" rspace="0" stretchy="false">|</mo>`
	for form, want := range map[string]string{
		`<mi>a</mi>` + bar + bar + `<mi>f</mi>` + bar + `<msub>` + box + bar + `</mpadded><mi>p</mi></msub>`: `<mi>a</mi><mrow>` + bar + bar + `<mi>f</mi><msub>` + box + `<mrow>` + bar + bar + `</mrow></mpadded><mi>p</mi></msub></mrow>`,
		bar + bar + `<mi>x</mi><mo>−</mo><mi>y</mi>` + bar + `<msup>` + bar + `<mn>2</mn></msup>`:            `<mrow>` + bar + bar + `<mi>x</mi><mo>−</mo><mi>y</mi><msup><mrow>` + bar + bar + `</mrow><mn>2</mn></msup></mrow>`,
		// The length of a length, a divisor between, a list, two lengths and a place.
		bar + `<mi>log</mi>` + bar + `<mi>x</mi>` + bar + `<msup>` + bar + `<mn>2</mn></msup>`:     "",
		bar + bar + `<mi>a</mi>` + bar + `<mi>b</mi>` + bar + `<msup>` + bar + `<mn>2</mn></msup>`: "",
		bar + bar + `<mi>a</mi><mo>,</mo><mi>b</mi>` + bar + `<msup>` + bar + `<mn>2</mn></msup>`:  "",
		wide + bar + `<mi>f</mi>` + bar + `<msub>` + bar + `<mi>p</mi></msub>`:                     `<mrow>` + wide + bar + `<mi>f</mi><msub><mrow>` + bar + bar + `</mrow><mi>p</mi></msub></mrow>`,
		bar + `<mi>x</mi>` + bar + bar + `<mi>y</mi>` + bar + `<msub>` + bar + `<mn>0</mn></msub>`: "",
	} {
		root := ParseRaw(open + form + end)
		if changed := typedNorms(root); changed != (want != "") {
			t.Errorf("%s: changed %v", form, changed)
		}
		if want == "" {
			want = form
		}
		if got := root.String(); got != ParseRaw(open+want+end).String() {
			t.Errorf("%s", got)
		}
		if typedNorms(root) {
			t.Errorf("%s: changed again at the second time", form)
		}
	}
}

// 104.48° and 10.5² were heard as "104. 48 degrees", behind "0," even as 0104.
func TestADecimalWithAScriptIsOneNumber(t *testing.T) {
	const open, end = `<math xmlns="http://www.w3.org/1998/Math/MathML">`, `</math>`
	const point = `<mo lspace="0" rspace="0">.</mo>`
	for form, want := range map[string]string{
		`<mn>104</mn>` + point + `<msup><mn>48</mn><mo>∘</mo></msup>`: `<msup><mn>104.48</mn><mo>∘</mo></msup>`,
		`<mn>104</mn>` + point + `<msup><mi>x</mi><mo>∘</mo></msup>`:  `<mn>104</mn>` + point + `<msup><mi>x</mi><mo>∘</mo></msup>`,
	} {
		root := ParseRaw(open + form + end)
		mergeDecimals(root)
		if got := root.String(); got != ParseRaw(open+want+end).String() {
			t.Errorf("%s: %s", form, got)
		}
	}
}

// Square brackets hold a commutator, a citation, a point or the arguments of a functional as well as an interval.
func TestSquareBracketsThatAreNoIntervals(t *testing.T) {
	for text, marked := range map[string]bool{
		"[ A , B ] = C": true, "[ G , G ]": true, "J [ x , a ]": true, "[ 𝔤 , 𝔤 ]": true, "f + [ H , Q ]": true,
		"x ∈ [ a , b ]": false, "x ∈ [ A , B ]": false, "L [ a , b ]": false, "f [ 0 , 1 ]": false, "[ a , b ]": false, "[ a , b ] ∪ [ c , d ]": false,
		"[ 0 , T ]": false, "[ T_ , T_ + n ]": true, "i [ x_ , p ]": true, "[ x − 1 , y ]": true, "J [ x , a )": false,
	} {
		if got := markPairs(ParseRaw(spelled(text))); got != marked {
			t.Errorf("%s: marked %v", text, got)
		}
	}
	scripted := strings.Replace(spelled("[ x , y ]"), `<mo>]</mo>`, `<msub><mo>]</mo><mo>⋆</mo></msub>`, 1)
	if !markPairs(ParseRaw(scripted)) {
		t.Error("a bracket with an index is not marked")
	}
}
