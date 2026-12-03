package evidence

import "testing"

// IEEEtran's \thesubsection is \mbox{III-A}; a paragraph counter appends its own letter.
func TestLiteralNumberBoxedWithTail(t *testing.T) {
	for number, want := range map[string]string{`\mbox  {III-A}`: "III-A", `\mbox  {III-A}0a`: "III-A0a"} {
		got := LiteralNumber(number)
		if got == nil || *got != want {
			t.Errorf("LiteralNumber(%q) = %v, want %q", number, got, want)
		}
	}
}

// A plain group inside a number prints nothing (a theorem counter written 44.1.{5}).
func TestLiteralNumberPlainGroup(t *testing.T) {
	if got := LiteralNumber("44.1.{5}"); got == nil || *got != "44.1.5" {
		t.Errorf("LiteralNumber(44.1.{5}) = %v", got)
	}
	if got := LiteralNumber("44.1.{5"); got != nil {
		t.Errorf("unbalanced group = %v", *got)
	}
}

// enumitem records a custom item label inside nested groups ({{(i)}}, {{1:}}): they print nothing.
func TestLiteralNumberNestedGroups(t *testing.T) {
	for number, want := range map[string]string{"{{(i)}}": "(i)", "{{1:}}": "1:", "{(A)}": "(A)"} {
		if got := LiteralNumber(number); got == nil || *got != want {
			t.Errorf("LiteralNumber(%q) = %v, want %q", number, got, want)
		}
	}
	for _, number := range []string{"{{(i)}", "{(i)}}"} {
		if got := LiteralNumber(number); got != nil {
			t.Errorf("LiteralNumber(%q) = %q", number, *got)
		}
	}
}

// A biblatex alphabetic label may hold one space before its year part (G E97); prose may not.
func TestBibliographyLabel(t *testing.T) {
	for _, label := range []string{"1", "ADM25", "BLT+25", "G E97", "2012b", "O'G99", "O’N63"} {
		if !bibliographyLabel.MatchString(label) {
			t.Errorf("label %q rejected", label)
		}
	}
	for _, label := range []string{"0", "a b", "[1]", "2012bc", "12B"} {
		if bibliographyLabel.MatchString(label) {
			t.Errorf("label %q accepted", label)
		}
	}
}

// A number typeset as math prints its glyphs: scripts flatten, groups drop; a macro or a number
// with no math run is not one.
func TestMathNumber(t *testing.T) {
	for number, want := range map[string]string{"{$A$}": "A", "{NLS$_a$}": "NLSa", "{($R_1$)}": "(R1)", "$x^{2}$": "x2",
		`$\bm  {\mathcal  {Q}}_1$`: "Q1", `{$\ddagger $}`: "‡", `{$\ddagger \ddagger $}`: "‡‡", `{$\dagger $}`: "†", `{$P$\textsubscript  {0}}`: "P0", `{$x$\textsuperscript{2}}`: "x2"} {
		if got := MathNumber(number); got == nil || *got != want {
			t.Errorf("MathNumber(%q) = %v, want %q", number, got, want)
		}
	}
	for _, number := range []string{"1.2", `{$\alpha$}`, "{$A}", "", `{$\mathcal{\alpha}$}`, `{$\dagger$}x$`} {
		if got := MathNumber(number); got != nil {
			t.Errorf("MathNumber(%q) = %q, want nil", number, *got)
		}
	}
}

// A \tag's number may hold Greek letters in math (author decision 2026-11-18, an exception to
// rule D5 for \tag text only): MathNumber still rejects them, TagMathNumber reads their glyphs.
func TestLiteralNumberComma(t *testing.T) {
	if got := LiteralNumber("R1, vsig"); got == nil || *got != "R1, vsig" {
		t.Errorf("LiteralNumber comma = %v", got)
	}
}

func TestTagMathNumberGreek(t *testing.T) {
	for number, want := range map[string]string{`{$P_{\tau}$}`: "Pτ", `{$R$\textsubscript{$\nu$}}`: "Rν", `{($\Omega_1$)}`: "(Ω1)",
		`{$A$}`: "A", `{$\bm{\alpha}$}`: "α", `{$R$\textsubscript  {$\nu ,\sigma $}}`: "Rν,σ"} {
		if got := TagMathNumber(number); got == nil || *got != want {
			t.Errorf("TagMathNumber(%q) = %v, want %q", number, got, want)
		}
	}
	for _, number := range []string{`{$P_{\tau}$}`, `{$R$\textsubscript{$\nu$}}`} {
		if got := MathNumber(number); got != nil {
			t.Errorf("MathNumber(%q) = %q, want nil", number, *got)
		}
	}
	for _, number := range []string{`{$\foo$}`, `{$\tau\to\sigma$}`, `{$\alpha$}x$`, "1.2", ""} {
		if got := TagMathNumber(number); got != nil {
			t.Errorf("TagMathNumber(%q) = %q, want nil", number, *got)
		}
	}
}

// A colour prints no glyph (papers3/0552's \theequation is {\color{blue}\arabic{equation}}).
func TestLiteralNumberColoured(t *testing.T) {
	for number, want := range map[string]string{`{\color  {blue}8}`: "8", `\textcolor{red}{4.2}`: "4.2"} {
		if got := LiteralNumber(number); got == nil || *got != want {
			t.Errorf("LiteralNumber(%q) = %v, want %q", number, got, want)
		}
	}
}

// A custom number format prints as TeX typeset it (hunt: 2009.02654, 2412.07581, 1212.1558, 2307.10299,
// 2512.00994, 2211.09597): a discretionary hyphen, a boxed or raised part, a font command's argument,
// plain groups (a group followed by a letter prints both), a font family switch. Markup that prints
// anything else (a bold switch inside a box, an unknown command) is not read.
func TestLiteralNumberCustomFormats(t *testing.T) {
	for number, want := range map[string]string{`S-1\-.1`: "S-1.1", `\hbox {A4}`: "A4", `3\raise .5ex\hbox {.}3`: "3.3",
		`{3\textnormal  {(b)}}`: "3(b)", `{{\textit  {A2}}}`: "A2", `{{(\emph  {a})}}`: "(a)", `{{4.1}.2}`: "4.1.2",
		`\rmfamily  \upshape 6.2`: "6.2", "{{a}b}": "ab", `\mbox  {IV-B}`: "IV-B"} {
		if got := LiteralNumber(number); got == nil || *got != want {
			t.Errorf("LiteralNumber(%q) = %v, want %q", number, got, want)
		}
	}
	for _, number := range []string{`3\raise .5ex\hbox {\bf .}3`, `S-1\-.\foo`, `\raise 3\hbox{a}`, `\hbox {A`, `{}`} {
		if got := LiteralNumber(number); got != nil {
			t.Errorf("LiteralNumber(%q) = %q, want none", number, *got)
		}
	}
}
