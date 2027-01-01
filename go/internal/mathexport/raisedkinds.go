package mathexport

import (
	"slices"
	"strings"
	"unicode"
)

// Raised parts that MathCAT reads as powers and that hardly ever are one: "the cap g power of, Ind sub cap h, of cap m", "cap b raised to the
// flat power" (decision 215, amendment 2026-12-27). What is said instead, "Ind sub cap h super cap g", is true of a power as well.

// raisedAlone are the marks that are said behind their base with no "super": B flat, V perp.
const raisedAlone = "♯♭⊥⟂⊤"

// marksBase tells that the raised part is one such mark.
func marksBase(marks []*Node) bool {
	return len(marks) == 1 && marks[0].Name != "mrow" && among(plainText(marks[0]), raisedAlone)
}

// marksTranspose tells that the raised part is a sign that stands for nothing but a transpose; ⊤ is a tangential part as well.
func marksTranspose(marks []*Node) bool {
	return len(marks) == 1 && (printedText(marks) == "𝖳" || tokenString(marks[0]) == "⊺")
}

// isNoPower tells a raised part that is said as a label for what it is or for what it stands on: ∞, one that begins with ⊥, a letter with an
// accent on a script letter, anything on a word, and before an argument anything but a 2 or a 3: L^4(D) is a space, and "squared" is short.
func isNoPower(node *Node, marks []*Node) bool {
	base := labelledLetter(flatParts(belowAccent(node.Elements()[0]))[0])
	word, calls := len([]rune(plainText(base))) > 1, takesArgument(node)
	if word && slices.Contains(speechFunctions, plainText(base)) || slices.ContainsFunc(marks, isRaisedMark) && !beginsWithPerp(marks) {
		return false
	}
	switch {
	case len(marks) == 1 && plainText(marks[0]) == "∞", beginsWithPerp(marks), !word && isIndex(node, base, marks):
		return true
	case isWholeNumber(marks):
		return calls && !word && !among(plainText(marks[0]), "123")
	case word:
		return calls || !among(signOf(marks[0]), "−-") && marks[0].Name != "mn"
	case len(marks) == 1 && isScriptCapital(base) && marks[0].Name == "mover" && isLetter(marks[0]):
		return true
	}
	return calls
}

// coordinateLetters are the raised letters that count or name a coordinate wherever they stand.
const coordinateLetters = "ijμν"

// isIndex tells raised parts on a letter that are an index or a name far more often than a power: 0, D^0 and u^0; one capital, W^R; letters side
// by side, ε^{μνρ}; any letter over a lower script, ω_ν^a; and i, j, μ and ν. ℝ^N and dⁿx are what they seem.
func isIndex(node *Node, base *Node, marks []*Node) bool {
	if isDoubleStruck(base) || plainText(base) == "d" && len(marks) == 1 {
		return false
	}
	letters := !slices.ContainsFunc(marks, func(mark *Node) bool { return mark.Name != "mi" || !isLetter(mark) })
	if len(marks) > 1 {
		return letters
	}
	if node.Name == "msubsup" && marks[0].Name == "msup" && isArgumentLetter(marks[0]) { // O_i^{q'}
		return true
	}
	text := plainText(marks[0])
	if text == "T" { // a transpose has rules of its own
		return false
	}
	if marks[0].Name == "mtext" { // U_k^{\text{L}}
		return isLetter(marks[0])
	}
	return marks[0].Name == "mn" && text == "0" ||
		letters && (node.Name == "msubsup" || among(text, coordinateLetters) || unicode.IsUpper([]rune(text)[0]))
}

// isDoubleStruck tells ℝ, ℂ and the like, whose raised letter is a dimension.
func isDoubleStruck(base *Node) bool {
	raw := []rune(printedText([]*Node{base}))
	return len(raw) == 1 && (raw[0] >= 0x1D538 && raw[0] <= 0x1D56B || strings.ContainsRune("ℂℍℕℙℚℝℤ", raw[0]))
}

// isRaisedMark tells a sign alone with a way of its own to be said: a star, a prime, a dagger.
func isRaisedMark(node *Node) bool {
	sign := signOf(scriptCore(node))
	return sign != "" && !among(sign, "∞⊥⟂+−-/⋅·()[]") && !unicode.IsLetter([]rune(sign)[0])
}

// beginsWithPerp passes over primes: t'^{\perp} is one raised part (papers2/0441).
func beginsWithPerp(marks []*Node) bool {
	for len(marks) > 1 && isPrime(marks[0]) {
		marks = marks[1:]
	}
	return len(marks) > 0 && among(plainText(scriptCore(marks[0])), "⊥⟂")
}

func isNoPrime(node *Node) bool { return !isPrime(node) }

func isPrime(node *Node) bool { return node.Name == "mo" && among(tokenString(node), "′″‴") }

func isWholeNumber(marks []*Node) bool {
	return len(marks) == 1 && marks[0].Name == "mn" && !strings.ContainsFunc(plainText(marks[0]), func(r rune) bool { return !unicode.IsDigit(r) }) &&
		plainText(marks[0]) != "0"
}

// isMinusOne tells the raised part of an inverse.
func isMinusOne(marks []*Node) bool {
	return len(marks) == 2 && among(signOf(marks[0]), "−-") && marks[1].Name == "mn" && plainText(marks[1]) == "1"
}

// isScriptCapital tells a capital of the script, the Fraktur or the sans-serif letters, the names of spaces and sheaves.
func isScriptCapital(base *Node) bool {
	raw, plain := []rune(printedText([]*Node{base})), []rune(plainText(base))
	return len(raw) == 1 && len(plain) == 1 && unicode.IsUpper(plain[0]) &&
		(raw[0] >= 0x1D49C && raw[0] <= 0x1D537 || raw[0] >= 0x1D56C && raw[0] <= 0x1D5D3 || strings.ContainsRune("ℋℌℐℑℒℛℜℨℬℭℰℱℳ", raw[0]))
}

// namePerp names a ⊥ that a script begins with, f^{⊥q} and A^{⊥_1}: "is perpendicular to q".
func namePerp(node *Node) bool {
	if node.Name != "mo" && node.Name != "mi" || node.Has("intent") || !among(tokenString(node), "⊥⟂") {
		return false
	}
	at := node
	for at.Parent != nil && !slices.ContainsFunc(at.Parent.Elements()[:max(slices.Index(at.Parent.Elements(), at), 0)], isNoPrime) && (at.Parent.Name == "mrow" || slices.Contains(speechScripts, at.Parent.Name)) {
		at = at.Parent
	}
	if !inScript(at) {
		return false
	}
	node.SetAttribute("intent", "perp")
	return true
}

// areErrorBars tells a number with what may be more and less of it, 0.81_{−0.16}^{+0.15}.
func areErrorBars(parts []*Node) bool {
	return len(parts) == 3 && len(flatParts(parts[0])) == 1 && flatParts(parts[0])[0].Name == "mn" &&
		isSignedNumber(flatParts(parts[1]), "−-") && isSignedNumber(flatParts(parts[2]), "+")
}

// isSignedNumber tells numbers with a sign before each, the first of the given ones: +0.15 and +0.15 + 0.03.
func isSignedNumber(marks []*Node, signs string) bool {
	if len(marks) < 2 || len(marks)%2 != 0 || !among(signOf(marks[0]), signs) {
		return false
	}
	for at, mark := range marks {
		if at%2 == 0 && !among(signOf(mark), "+−-") || at%2 == 1 && mark.Name != "mn" {
			return false
		}
	}
	return true
}

// raisedShapes are signs that never are an exponent: v^▾, x^★ and D^□ are names (papers6/0261: "to the black down pointing small triangle-th power").
const raisedShapes = "▾▴▿▵★☆□■△▽▲▼◇◆◊⧫♮○●◯♣♠♥♦"

func areShapes(marks []*Node) bool {
	return !slices.ContainsFunc(marks, func(mark *Node) bool { return !among(plainText(mark), raisedShapes) })
}
