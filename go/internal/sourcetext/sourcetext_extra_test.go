package sourcetext

import (
	"strings"
	"testing"
)

// The line, offset and span helpers index the same rune text New was built from.
func TestAccessors(t *testing.T) {
	visible := New("ab\ncé\nd", nil)
	if got := visible.Length(); got != 7 {
		t.Errorf("Length() = %d, want 7", got)
	}
	if got := visible.At(4); got != "é" {
		t.Errorf("At(4) = %q, want %q", got, "é")
	}
	if got := visible.At(-1); got != "" {
		t.Errorf("At(-1) = %q, want empty", got)
	}
	if got := visible.At(7); got != "" {
		t.Errorf("At(7) = %q, want empty", got)
	}
	if got := visible.LineOf(4); got != 2 {
		t.Errorf("LineOf(4) = %d, want 2", got)
	}
	if got := visible.LineOf(6); got != 3 {
		t.Errorf("LineOf(6) = %d, want 3", got)
	}
	if start, ok := visible.LineStart(3); !ok || start != 6 {
		t.Errorf("LineStart(3) = %d, %t, want 6, true", start, ok)
	}
	if _, ok := visible.LineStart(0); ok {
		t.Error("LineStart(0) reported ok")
	}
	if _, ok := visible.LineStart(4); ok {
		t.Error("LineStart(4) reported ok")
	}
	if first, last, ok := visible.ByteOffsets(2, 2, 1, 2); !ok || first != 1 || last != 3 {
		t.Errorf("ByteOffsets(2, 2, 1, 2) = %d, %d, %t, want 1, 3, true", first, last, ok)
	}
	if _, _, ok := visible.ByteOffsets(0, 1, 0, 1); ok {
		t.Error("ByteOffsets with line 0 reported ok")
	}
	if got := visible.TextBetween(0, 3); got != "ab\n" {
		t.Errorf("TextBetween(0, 3) = %q, want %q", got, "ab\n")
	}
	if got := visible.TextBetween(-2, 99); got != "ab\ncé\nd" {
		t.Errorf("TextBetween(-2, 99) = %q, want the whole text", got)
	}
	if got := visible.TextBetween(4, 2); got != "" {
		t.Errorf("TextBetween(4, 2) = %q, want empty", got)
	}
	if got := ScalarLength("aé"); got != 2 {
		t.Errorf("ScalarLength(%q) = %d, want 2", "aé", got)
	}
}

// Unit lookups are ordered by line and by source extent.
func TestUnitLookups(t *testing.T) {
	visible := New("ab\ncd", nil)
	for line, want := range map[int]int{1: 0, 2: 2, 3: 4} {
		if got := visible.FirstUnit(line); got != want {
			t.Errorf("FirstUnit(%d) = %d, want %d", line, got, want)
		}
	}
	if got := chars(visible.UnitsWithin(1, 4)); got != "bc" {
		t.Errorf("UnitsWithin(1, 4) = %q, want %q", got, "bc")
	}
	if got := chars(visible.UnitsWithin(0, 1)); got != "a" {
		t.Errorf("UnitsWithin(0, 1) = %q, want %q", got, "a")
	}
	accented := New(`\'{e}x`, nil)
	if got := accented.UnitsWithin(0, 2); len(got) != 0 {
		t.Errorf("UnitsWithin(0, 2) cut a multi-character unit: %v", got)
	}
}

func chars(units []Unit) string {
	var text strings.Builder
	for _, unit := range units {
		text.WriteString(unit.Char)
	}
	return text.String()
}

// Accent commands print the base letter with the combining mark, braced or bare.
func TestAccents(t *testing.T) {
	cases := map[string]string{
		`\'{e}`: "é", `\'e`: "é", "\\`{a}": "à", `\"{a}`: "ä",
		`\^{u}`: "û", `\~{n}`: "ñ", `\={a}`: "ā", `\.{z}`: "ż",
		`\u{a}`: "ă", `\v{s}`: "š", `\H{a}`: "a̋", `\c{c}`: "ç",
		`\c c`: "ç", `\k{a}`: "ą", `\r{a}`: "å", `\d{a}`: "ạ",
		`\b{a}`: "a̱",
	}
	for source, want := range cases {
		if got := chars(New(source, nil).Units); got != want {
			t.Errorf("New(%q) prints %q, want %q", source, got, want)
		}
	}
	// An accent looking at a non-letter is not an accent: the command stays a call.
	if calls := New(`\'{}`, nil).Calls; len(calls) != 0 {
		t.Errorf(`\'{} recorded calls %v, want none`, calls)
	}
}

// Control words for letters print one character and eat the spaces after it.
func TestLetterCommands(t *testing.T) {
	cases := map[string]string{
		`\ss`: "ß", `\ae`: "æ", `\AE`: "Æ", `\oe`: "œ", `\o`: "ø", `\O`: "Ø",
		`\l`: "ł", `\L`: "Ł", `\aa`: "å", `\AA`: "Å", `\i`: "ı", `\j`: "ȷ",
		`\dag`: "†", `\ddag`: "‡", `\S`: "§", `\P`: "¶", `\copyright`: "©",
		`\pounds`: "£", `\dots`: "…", `\ldots`: "…", `\textendash`: "–", `\textemdash`: "—",
	}
	for source, want := range cases {
		if got := chars(New(source, nil).Units); got != want {
			t.Errorf("New(%q) prints %q, want %q", source, got, want)
		}
	}
	visible := New(`\ss x`, nil)
	if got := chars(visible.Units); got != "ßx" {
		t.Errorf(`New("\ss x") prints %q, want %q`, got, "ßx")
	}
	if visible.Units[1].Gap {
		t.Error(`New("\ss x") recorded a gap before x; the letter command eats the space`)
	}
}

// Escaped specials print their literal character.
func TestEscapedSymbols(t *testing.T) {
	visible := New(`\%\&\$\#\_\{\}`, nil)
	if got := chars(visible.Units); got != "%&$#_{}" {
		t.Errorf("escaped specials print %q, want %q", got, "%&$#_{}")
	}
	if visible.Units[0].Gap != true || visible.Units[1].Gap {
		t.Errorf("escaped special gaps = %t, %t, want true, false", visible.Units[0].Gap, visible.Units[1].Gap)
	}
}

// Control symbols (\\) take no visible text; a lone backslash does not stall the scan.
func TestControlSymbols(t *testing.T) {
	cases := []struct{ source, want string }{
		{`\\[2pt]x`, "x"}, {`\\x`, "x"}, {"\\ ", ""}, {`\\`, ""}, {`\`, ""},
	}
	for _, c := range cases {
		if got := chars(New(c.source, nil).Units); got != c.want {
			t.Errorf("New(%q) prints %q, want %q", c.source, got, c.want)
		}
	}
	visible := New("a\\\nb", nil)
	if got := chars(visible.Units); got != "ab" {
		t.Errorf("a control symbol before a newline prints %q, want %q", got, "ab")
	}
}

// \verb prints its delimited text literally and records the call.
func TestVerbatim(t *testing.T) {
	visible := New(`\verb|a b%c|`, nil)
	if got := chars(visible.Units); got != "ab%c" {
		t.Errorf(`\verb|a b%%c| prints %q, want %q`, got, "ab%c")
	}
	if visible.Calls[0].Name != "verb" || visible.Calls[0].Stop != 12 {
		t.Errorf("verb call = %+v, want verb through offset 12", visible.Calls[0])
	}
	if !visible.Units[1].Gap {
		t.Error("space inside \\verb did not record a gap")
	}
	if got := chars(New(`\verb*+x+`, nil).Units); got != "x" {
		t.Errorf(`\verb*+x+ prints %q, want %q`, got, "x")
	}
	if got := chars(New(`\verb|x`, nil).Units); got != "x" {
		t.Errorf("an unterminated \\verb prints %q, want %q", got, "x")
	}
}

// Silent arguments (labels, lengths, keys, optional specs) print nothing; the call covers them.
func TestSilentCommands(t *testing.T) {
	visible := New(`\label{q}a\setlength{\x}{2pt}b\includegraphics[w]{f}c`, nil)
	if got := chars(visible.Units); got != "abc" {
		t.Errorf("silent arguments print %q, want %q", got, "abc")
	}
	var names []string
	for _, call := range visible.Calls {
		names = append(names, call.Name)
	}
	if got := strings.Join(names, ","); got != "label,setlength,includegraphics" {
		t.Errorf("calls = %q, want label,setlength,includegraphics", got)
	}
	// extent covers every directly following brace group, escaped braces included.
	bold := New(`\textbf{a}{b}`, nil)
	if len(bold.Calls) != 1 || bold.Calls[0].Stop != 13 {
		t.Errorf("textbf call = %+v, want one call through offset 13", bold.Calls)
	}
	emph := New(`\emph{a\{b\}}`, nil)
	if got := chars(emph.Units); got != "a{b}" {
		t.Errorf("escaped braces print %q, want %q", got, "a{b}")
	}
	if got := emph.Calls[0].Stop; got != 13 {
		t.Errorf("emph call stops at %d, want 13", got)
	}
}

// Fold normalizes to NFKC and folds typographic quotes to straight ones.
func TestFold(t *testing.T) {
	cases := map[string]string{
		"“x” ﬁné ‘y’": `"x" finé 'y'`,
		"a′b″c":       `a'b''c`,
		"e\u0301":     "é",
		"plain":       "plain",
	}
	for source, want := range cases {
		if got := Fold(source); got != want {
			t.Errorf("Fold(%q) = %q, want %q", source, got, want)
		}
	}
}
