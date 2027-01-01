package pageverify

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// \reflectbox{$\in$} prints ∋ at the left of the place it is turned around; a mirrored letter is like nothing on a page.
func TestAMirroredSignIsReadAsItLooks(t *testing.T) {
	const page = `{"page":2,"fonts":{"1":{"name":"cmsy10","size":655360}},"metrics":{"1:50":[437999,353893,25665]},"matrices":{"1":[-1,0,0,1]},` +
		`"glyphs":{"text":["∈"],"font":[1],"char":[50],"dx":[6553600],"dy":[655360],"formula":[7]}}`
	for text, want := range map[string]string{"∈": "∋", "R": "mirrored R", "=": "="} {
		found, err := ReadPrint(strings.NewReader(strings.Replace(page, "∈", text, 1)), nil, nil)
		if err != nil || found[7] == nil || len(found[7].Glyphs) != 1 {
			t.Fatalf("%s: %v %v", text, found, err)
		}
		if got := found[7].Glyphs[0]; got.Text != want || got.Right <= got.Left || got.Right > 99.7 || got.Right < 99.5 {
			t.Errorf("%s: %+v", text, got)
		}
	}
}

// The tester has a table of its own, which must know every sign the collector mirrors.
func TestTheMirroredSignsOfTheCollector(t *testing.T) {
	source, err := os.ReadFile("../../../tex/relatex-external-boxes.lua")
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`(?s)local PAIRS = '(.*?)'\s*\.\. '(.*?)'`).FindSubmatch(source)
	if found == nil {
		t.Fatal("no pairs in the collector")
	}
	pairs := []rune(string(found[1]) + string(found[2]))
	for at := range pairs {
		if got := mirrored(string(pairs[at])); got != string(pairs[at^1]) {
			t.Errorf("%c: %s", pairs[at], got)
		}
	}
}

// \rotatebox{45}{$\Box$} beside a letter, or beside another sign in such a box of its own, prints ◇; in text that is turned as a whole,
// where the next sign stands higher, every sign stays the one it is.
func TestATurnedSignIsReadAsItLooks(t *testing.T) {
	const page = `{"page":2,"fonts":{"1":{"name":"msam10","size":655360}},"metrics":{"1:3":[509725,442368,0]},"matrices":{"1":[0.70709,0.70709,-0.70709,0.70709]BOTH},` +
		`"glyphs":{"text":["□","ϕ"],"font":[1,1],"char":[3,3],"dx":[6553600,655360],"dy":[6553600,RISE],"formula":[7,7]}}`
	const second = `,"2":[0.70709,0.70709,-0.70709,0.70709]`
	for _, one := range []struct{ both, rise, want string }{{"", "0", "◇"}, {second, "0", "◇"}, {second, "-655360", "□"}} {
		want := one.want
		found, err := ReadPrint(strings.NewReader(strings.NewReplacer("BOTH", one.both, "RISE", one.rise).Replace(page)), nil, nil)
		if err != nil || found[7] == nil || len(found[7].Glyphs) != 2 {
			t.Fatalf("%v %v", found, err)
		}
		got := found[7].Glyphs[0]
		if got.Text != want {
			t.Errorf("%s: %+v", want, got)
		}
		if want == "◇" && (got.Right-got.Left < 10 || got.Right-got.Left > 10.4) {
			t.Errorf("as wide as it was: %+v", got)
		}
	}
}

func TestWhatATurnMakesOfASign(t *testing.T) {
	quarter, half, small := [4]float64{0, 1, -1, 0}, [4]float64{-1, 0, 0, -1}, [4]float64{0.86603, 0.5, -0.5, 0.86603}
	for _, one := range []struct {
		sign   string
		matrix [4]float64
		want   string
	}{{"→", quarter, "↑"}, {"→", half, "←"}, {"\u20d7", half, "\u20d6"}, {"\u20d7", quarter, ""}, {"⊨", quarter, "⫫"}, {"□", quarter, "□"}, {"□", small, ""}, {"R", half, ""}, {"∈", half, "∋"}, {"∈", quarter, ""},
		{"→", [4]float64{-0.9397, 0.342, 0.342, 0.9397}, "←"}, {"□", [4]float64{-0.70711, -0.70711, -0.70711, 0.70711}, "◇"}, {"∈", [4]float64{0, 1, 1, 0}, ""},
		{"⟂", quarter, "⊣"}, {"→", [4]float64{1.5, 0, 0, 1.5}, ""}} {
		if got, ok := turned(one.sign, one.matrix); ok != (one.want != "") || ok && got != one.want {
			t.Errorf("%s %v: %s %v", one.sign, one.matrix, got, ok)
		}
	}
}

// The tester has rings of its own, which must be the collector's.
func TestTheTurnedSignsOfTheCollector(t *testing.T) {
	source, err := os.ReadFile("../../../tex/relatex-external-boxes.lua")
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`(?s)for ring in \('(.*?)'\s*\.\. '(.*?)'\)`).FindSubmatch(source)
	if found == nil || strings.Join(turnRings, " ") != string(found[1])+string(found[2]) {
		t.Errorf("%s", found)
	}
}
