package pagetext

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// A word whose last letters are of a ligature's own font goes on in the font of its other letters: "Schiff-|mann" with the ff of txfonts
// (papers4/1063), "coeffi-|cient" and the small capitals of "Libre-|Esprit" (papers4/1117).
func TestABrokenWordWithALigatureOfAnotherFont(t *testing.T) {
	first := []textPiece{{"Times", "F. Schi"}, {"rtxr", "ff"}, {"Times", "-"}}
	got := readLines(t, &Places{}, first, []textPiece{{"Times", "mann, D."}}, []textPiece{{"Times", "the end"}})
	if strings.Join(got, "|") != "F.|Schiff-mann,|D.|the|end" {
		t.Errorf("words %q", got)
	}
	// The hyphen's font alone says nothing of a line further down: no other letter of the word has it.
	got = readLines(t, &Places{}, []textPiece{{"CMTI10", "sense"}, {"CMR10", "-"}}, nil, []textPiece{{"CMR10", "a note"}}, []textPiece{{"CMTI10", "inference"}})
	slices.Sort(got)
	if strings.Join(got, "|") != "a|note|sense-inference" {
		t.Errorf("words %q", got)
	}
	// On the next line it does: "DA-|ports" with DA in another font goes on there, and not where that font comes again (papers4/1086).
	got = readLines(t, &Places{}, []textPiece{{"Math", "DA"}, {"Times", "-"}}, []textPiece{{"Times", "ports are"}}, []textPiece{{"Math", "DA"}, {"Times", "-link"}})
	if strings.Join(got, "|") != "DA-ports|are|DA-link" {
		t.Errorf("words %q", got)
	}
	// A name that goes on with a capital is two words, where they are printed.
	got = readLines(t, &Places{}, []textPiece{{"Times", "L"}, {"rtxsc", "ibre"}, {"Times", "-"}}, []textPiece{{"Times", "E"}, {"rtxsc", "sprit"}}, plain("more"))
	if strings.Join(got, "|") != "Libre-|Esprit|more" {
		t.Errorf("words %q", got)
	}
}

// A page 40 bp wide, whose glyphs are 5 bp wide: mutool gives the line up to the edge.
func TestALineOverTheEdgeOfThePaper(t *testing.T) {
	places := func(line string) *Places {
		records := `{"page":1,"width":` + sp(40) + `,"height":` + sp(100) + `,"metrics":{"1:1":[` + sp(5) + `,0,0]},"glyphs":{"text":["` +
			strings.Join(strings.Split(line, ""), `","`) + `"],"font":[1` + strings.Repeat(",1", len(line)-1) + `],"char":[1` + strings.Repeat(",1", len(line)-1) +
			`],"dx":[0` + strings.Repeat(","+sp(5), len(line)-1) + `],"dy":[0` + strings.Repeat(",0", len(line)-1) + `]}}`
		found, err := ReadPlaces(strings.NewReader(records), nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	words := func(line string) string {
		return strings.Join(readLines(t, places(line), plain(line[:8]), plain("next")), "|")
	}
	if got := words("statistics/and"); got != "statistics/and|next" {
		t.Errorf("a URL over the edge: %q", got)
	}
	if got := words("statisti"); got != "statisti|next" {
		t.Errorf("a line that ends at the edge: %q", got)
	}
	whole := printed(sentence + " statistics/and")
	if found := Compare(Print{Words: whole}, shown(sentence+" statistics/and")); len(found) != 0 {
		t.Errorf("the whole word on the page: %+v", found)
	}
	if found := Compare(Print{Words: whole}, shown(sentence+" statisti")); kinds(found) != "lost added" {
		t.Errorf("a word cut on the page: %+v", found)
	}
}

// sp is a length in bp as the records have it.
func sp(length float64) string { return strconv.FormatFloat(length*spPerBP, 'f', -1, 64) }

// mutool names no space behind a ™, though print has one there (papers4/1116). Without that room, and between letters, a word goes on.
func TestTheSpaceBehindASign(t *testing.T) {
	read := func(sign string, room float64) string {
		text := `<page id="page1">` + "\n" + `<font name="Times" size="10">` + "\n"
		left := 0.0
		for _, char := range []string{"a", sign, "f"} {
			if char == "f" {
				left += room
			}
			at, end := strconv.FormatFloat(left, 'f', -1, 64), strconv.FormatFloat(left+5, 'f', -1, 64)
			text += `<char c="` + char + `" quad="` + at + ` 0 ` + end + ` 0" x="` + at + `" y="10"/>` + "\n"
			left += 5
		}
		words, err := ReadWords(strings.NewReader(text+"</line>\n"), &Places{})
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(printedTexts(words), "|")
	}
	for _, one := range []struct {
		sign string
		room float64
		want string
	}{{"™", 3.5, "a™|f"}, {"™", 0, "a™f"}, {"b", 3.5, "abf"}} {
		if got := read(one.sign, one.room); got != one.want {
			t.Errorf("%s with %v: %q", one.sign, one.room, got)
		}
	}
	printed, joined := printed(sentence+" a™ f"), shown(sentence+" a™f")
	if found := Compare(Print{Words: printed}, joined); kinds(found) != "spacing" {
		t.Errorf("without its space on the page: %+v", found)
	}
}
