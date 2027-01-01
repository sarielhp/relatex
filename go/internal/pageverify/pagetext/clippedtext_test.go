package pagetext

import (
	"strings"
	"testing"
)

// mutool 1.28 writes the first letter alone of a ligature in a text drawn as a clip; the trace has both where the glyph is drawn as text.
func TestLettersOfClippedLigatures(t *testing.T) {
	const line = `<page id="page1" width="612" height="792">` + "\n" + `<font name="Pagella" size="10">` + "\n"
	char := func(letter, quad, x string) string {
		return `<char c="` + letter + `" quad="` + quad + `" x="` + x + `" y="20.5" color="#000000"/>` + "\n"
	}
	stext := line + char("i", "10 1 13 1", "10") + char("f", "13 1 19 1", "13") + char("e", "19 1 23 1", "19") + "</font>\n"
	whole := line + char("i", "10 1 13 1", "10") + char("f", "13 1 19 1", "13") + char("f", "19 1 19 1", "19") + char("e", "19 1 23 1", "19") + "</font>\n"
	trace := func(kind, further string) string {
		return `<page number="1" mediabox="0 0 612 792">` + "\n" + `<` + kind + ` transform="1 0 0 -1 0 792">` + "\n" + `<span font="Pagella" trm="10 0 0 10">` +
			"\n" + `<g unicode="i" glyph="7" x="10" y="771.5" adv=".3"/>` + "\n" + `<g unicode="f" glyph="9" x="13" y="771.5" adv=".6"/>` + "\n" +
			further + `<g unicode="e" glyph="8" x="19" y="771.5" adv=".4"/>` + "\n</span>\n</" + kind + ">\n"
	}
	elsewhere := strings.Replace(trace("fill_text", `<g unicode="f" x="13" y="771.5" adv="0"/>`+"\n"), `number="1"`, `number="2"`, 1)
	clipped := trace("clip_text", "") + elsewhere
	read := func(text []byte) string {
		words, err := ReadWords(strings.NewReader(string(text)), &Places{})
		if err != nil {
			t.Fatal(err)
		}
		return words[0].Text
	}
	if got := read([]byte(stext)); got != "ife" {
		t.Fatalf("without the trace %q", got)
	}
	// Drawn twice, once for the screen and once for the printer, it is one word.
	if got := read(WithClippedText([]byte(stext), trace("clip_text", "")+clipped)); got != "iffe" {
		t.Errorf("the clipped text reads %q", got)
	}
	if got := string(WithClippedText([]byte(whole), clipped)); got != whole {
		t.Errorf("a ligature named whole is changed: %s", got)
	}
	if got := string(WithClippedText([]byte(stext), trace("fill_text", "")+elsewhere)); got != stext {
		t.Errorf("a text that is no clip is changed: %s", got)
	}
}

// The mark of a note that is drawn as a clip, a link in a layer, is not in mutool's text at all; the trace has it (books/0006).
func TestAMarkDrawnAsAClip(t *testing.T) {
	const page = `<page id="page1" width="612" height="792">` + "\n" + `<font name="Pagella" size="10">` + "\n"
	char := func(letter, x, right, y string) string {
		return `<char c="` + letter + `" quad="` + x + ` 1 ` + right + ` 1" x="` + x + `" y="` + y + `" color="#000000"/>` + "\n"
	}
	stext := page + char("m", "10", "18", "20.5") + char(" ", "18", "18", "20.5") + char("f", "22", "26", "20.5") + "</font>\n"
	trace := func(kind, x, y string) string {
		return `<page number="1" mediabox="0 0 612 792">` + "\n" + `<fill_text transform="1 0 0 -1 0 792">` + "\n" + `<span font="Pagella" trm="10 0 0 10">` + "\n" +
			`<g unicode="m" glyph="7" x="10" y="771.5" adv=".8"/>` + "\n</span>\n</fill_text>\n" + `<` + kind + ` transform="1 0 0 -1 0 792">` + "\n" +
			`<span font="Pagella" trm="7 0 0 7">` + "\n" + `<g unicode="∗" glyph="9" x="` + x + `" y="` + y + `" adv=".4"/>` + "\n</span>\n</" + kind + ">\n"
	}
	read := func(text []byte) string {
		words, err := ReadWords(strings.NewReader(string(text)), &Places{formulaSigns: map[int]map[string]bool{}})
		if err != nil {
			t.Fatal(err)
		}
		var found []string
		for _, word := range words {
			found = append(found, word.Text)
		}
		return strings.Join(found, " ")
	}
	if got := read(WithClippedText([]byte(stext), trace("clip_text", "18", "776"))); got != "m∗ f" {
		t.Errorf("the clipped mark reads %q", got)
	}
	if got := string(WithClippedText([]byte(stext), trace("fill_text", "18", "776"))); got != stext {
		t.Errorf("a mark that is no clip: %s", got)
	}
	// One hundredth of a point beside it the sign is the same: mutool rounds its two readings otherwise.
	named := page + char("m", "10", "18", "20.5") + char("∗", "18.01", "21", "16") + "</font>\n"
	if got := string(WithClippedText([]byte(named), trace("clip_text", "18", "776"))); got != named {
		t.Errorf("a mark that the text has: %s", got)
	}
}

// A link over a ligature drawn as a clip has all its letters ("Definition", books/0006).
func TestALinkOverAClippedLigature(t *testing.T) {
	ligature := func(kind, number, further string) string {
		return `<page number="` + number + `" mediabox="0 0 612 792">` + "\n" + `<` + kind + ` transform="1 0 0 -1 0 792">` + "\n" + `<span font="Pagella" trm="10 0 0 10">` +
			"\n" + `<g unicode="f" glyph="9" x="13" y="771.5" adv=".6"/>` + "\n" + further + "</span>\n</" + kind + ">\n" + `<fill_path transform="1 0 0 1 0 0">` + "\n"
	}
	trace := ligature("clip_text", "1", "") + ligature("fill_text", "2", `<g unicode="i" x="13" y="771.5" adv="0"/>`+"\n")
	if got := under(readGlyphs(trace)[1], [4]float64{0, 0, 100, 40}); got != "fi" {
		t.Errorf("under the link: %q", got)
	}
}
