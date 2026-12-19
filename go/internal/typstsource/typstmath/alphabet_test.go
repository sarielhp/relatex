package typstmath

import "testing"

// M21 (case 20261217-m2-math-tokens): a multi-letter <mi> whose characters mix math
// alphabets splits per character instead of wrapping trailing italic letters in the
// leading alphabet call (bb("Ef") printed 𝔼𝕗). Uniformly styled words stay grouped.
func TestAlphabetRunSplitsAcrossVariants(t *testing.T) {
	convertAndCompile(t, [][3]string{
		// Single <mi> mixing double-struck and italic/ASCII letters:
		{mathOpen + `<mi>𝔼𝑓</mi></math>`, `bb(E) f`, "𝔼𝑓"},
		{mathOpen + `<mi>𝔼f</mi></math>`, `bb(E) f`, "𝔼𝑓"},
		{mathOpen + `<mi>𝔼𝑓𝑔</mi></math>`, `bb(E) f g`, "𝔼𝑓𝑔"},
		{mathOpen + `<mi>𝑓𝔼</mi></math>`, `f bb(E)`, "𝑓𝔼"},
		// Already-split siblings (\mathbb{E}f, \ExChar f):
		{mathOpen + `<mi>𝔼</mi><mi>𝑓</mi></math>`, `bb(E) f`, "𝔼𝑓"},
		// Mixed bold upright and italic preserves bold(upright(...)) on the bold letter:
		{mathOpen + `<mi>𝐱𝑓</mi></math>`, `bold(upright(x)) f`, "𝐱𝑓"},
		// Uniformly styled multi-letter identifiers stay one call:
		{mathOpen + `<mi>𝔼ℙ</mi></math>`, `bb("EP")`, "𝔼ℙ"},
		{mathOpen + `<mi>𝐱𝐲</mi></math>`, `bold("xy")`, "𝐱𝐲"},
		// Typst 0.15.1 attaches U+FE00 variation selectors to calligraphic letters.
		{mathOpen + `<mi>𝓦𝓐</mi></math>`, `bold(cal("WA"))`, "𝓦\uFE00𝓐\uFE00"},
	})
	convertMathml(t, mathOpen+`<mi>ℱ𝑥</mi></math>`, `cal(F) x`)
	convertMathml(t, mathOpen+`<mi>𝓦𝑥</mi></math>`, `bold(cal(W)) x`)
	convertMathml(t, mathOpen+`<mi>sin</mi></math>`, `sin`)
	convertMathml(t, mathOpen+`<mi>Re</mi></math>`, `op("Re")`)
}
