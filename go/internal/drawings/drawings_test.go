package drawings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// recorded reads the drawings of a document in testdata: its .tex beside it was set by LuaLaTeX with relatex-drawings.
func recorded(t *testing.T, name string) []Record {
	t.Helper()
	file, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	records, err := Read(file)
	if err != nil {
		t.Fatal(err)
	}
	return records
}

func TestDiagramsInWords(t *testing.T) {
	tests := []struct {
		file          string
		drawing       int
		alt, all, why string
	}{
		{file: "tikz.jsonl", drawing: 0, alt: "A diagram of 4 objects in 2 rows, joined by 4 arrows: A tilde; B super vee; C times sub S D; Bun sub G.",
			all: "Row 1: A tilde; B super vee. Row 2: C times sub S D; Bun sub G. Arrows: f, from A tilde to B super vee; act sub M, from C times sub S D " +
				"to Bun sub G. Hooked arrow: ι sub 1, from A tilde to C times sub S D. Dashed arrow with two heads: g, from B super vee to Bun sub G."},
		{file: "tikz.jsonl", drawing: 1, alt: "A diagram of 8 objects in 2 rows, joined by 9 arrows and 1 line: " +
			"0; script M; M; 0; 0; script M; X sub n plus 1 end sub prime; 0.",
			all: "Row 1: 0; script M; M; 0. Row 2: 0; script M; X sub n plus 1 end sub prime; 0. " +
				"Arrows: from the first 0 to the first script M then by u to M then by (1 over 0) to the second 0; from the third 0 to the second script M; " +
				"h, from the second script M back to itself. Double line (equality): between the first script M and the second script M. " +
				"Arrow from a bar: from M to X sub n plus 1 end sub prime. Dotted arrow: from the second 0 to the fourth 0. " +
				"Wavy arrow: from the second script M to X sub n plus 1 end sub prime. Two-way arrow: between X sub n plus 1 end sub prime and the fourth 0."},
		{file: "tikz.jsonl", drawing: 2, why: "an arrow does not go from one object to another"}, // it starts at another arrow
		{file: "tikz.jsonl", drawing: 3, alt: "A diagram of 2 objects, joined by 1 line: a; b.", all: "The objects: a; b. Line: between a and b."},
		{file: "graph.jsonl", drawing: 0, alt: "A diagram of 3 objects, joined by 2 arrows and 2 lines: a; b; γ.",
			all: "The objects: a; b; γ. In a circle: a. In a circle filled light blue: b. In a double red circle: γ. " +
				"Lines: between a and b; between a and γ. Thick red arrow: from b to γ. Arrow: μ, from a to γ."},
		{file: "graph.jsonl", drawing: 1, why: "an object is joined to nothing"},
		{file: "graph.jsonl", drawing: 2, why: "a node stands around another one"},
		{file: "graph.jsonl", drawing: 3, alt: "A diagram of 2 objects, joined by 1 arrow: a multilingual representation of incomprehensibility; b.",
			all: "The objects: a multilingual representation of incomprehensibility; b. " +
				"Two-way arrow: between a multilingual representation of incomprehensibility and b."},
		{file: "graph.jsonl", drawing: 4, alt: "A diagram of 2 objects, joined by 1 arrow: mod End sub R P; dim M plus sin(x).",
			all: "The objects: mod End sub R P; dim M plus sin(x). Arrow: from mod End sub R P to dim M plus sin(x)."},
		// What a review of the reader found: each was described as something it is not, or stopped the run.
		{file: "odd.jsonl", drawing: 0, why: "an arrow is drawn shorter than it goes"},
		{file: "odd.jsonl", drawing: 1, why: "an arrow head is turned, halved or one of several"},
		{file: "odd.jsonl", drawing: 2, alt: "A diagram of 2 objects, joined by 1 arrow: A; B.", all: "The objects from left to right: A; B. Arrow: f, from A to B."},
		{file: "odd.jsonl", drawing: 3, why: "a node has several parts"},
		{file: "odd.jsonl", drawing: 4, alt: "A diagram of 3 objects, joined by 3 arrows: A; B; C.",
			all: "The objects: A; B; C. Arrow: from A to B. Blue arrow: from B to C. Red arrow: from A to C."},
		{file: "odd.jsonl", drawing: 5, alt: "A diagram of 2 objects, joined by 1 arrow: A; B.", all: "The objects: A; B. Arrow: from A to B."},
		{file: "odd.jsonl", drawing: 6, why: "a part of it is moved or turned as a picture"},
		{file: "odd.jsonl", drawing: 7, alt: "A diagram of 3 objects, joined by 2 arrows: A; B; C.",
			all: "The objects: A; B; C. Red arrow: from A to B. Arrow: from B to C."},
		{file: "odd.jsonl", drawing: 8, why: "a reference in it has no number yet"},
		// And a second one of the repairs.
		{file: "again.jsonl", drawing: 0, why: "an arrow head is turned, halved or one of several"},
		{file: "again.jsonl", drawing: 1, why: "an arrow is drawn shorter than it goes"},
		{file: "again.jsonl", drawing: 2, why: "something is painted on an arrow"},
		{file: "again.jsonl", drawing: 3, why: "a node has several parts"},
		{file: "again.jsonl", drawing: 4, alt: "A diagram of 2 objects, joined by 2 arrows: A; B.", all: "The objects: A; B. Arrow: from A to B. Blue arrow: from B to A."},
		{file: "again.jsonl", drawing: 5, alt: "A diagram of 2 objects, joined by 1 arrow: A; B.", all: "The objects: A; B. Arrow: from A to B."},
		{file: "again.jsonl", drawing: 6, why: "a part of it is moved or turned as a picture"},
		{file: "again.jsonl", drawing: 7, why: "an arrow does not go from one object to another"},
		{file: "again.jsonl", drawing: 8, why: "it draws lines that are no arrows"},
		{file: "again.jsonl", drawing: 9, alt: "A diagram of 2 objects, joined by 2 arrows: A; B.", all: "The objects: A; B. Arrows: from A to B; from B to A."},
		{file: "again.jsonl", drawing: 10, alt: "A diagram of 2 objects, joined by 2 arrows: A; B.", all: "The objects: A; B. Arrows: from A to B; from B to A."},
		// And a third one, of what papers plausibly hold.
		{file: "third.jsonl", drawing: 0, why: "an arrow head is turned, halved or one of several"},
		{file: "third.jsonl", drawing: 1, why: "an arrow is drawn shorter than it goes"},
		{file: "third.jsonl", drawing: 2, why: "an arrow does not go from one object to another"},
		{file: "third.jsonl", drawing: 3, why: "an arrow is moved as far as the next object"},
		{file: "third.jsonl", drawing: 4, alt: "A diagram of 3 objects, joined by 2 arrows: A; B; C.", all: "The objects: A; B; C. Arrow: from A to B. Blue arrow: from B to C."},
		{file: "third.jsonl", drawing: 5, why: "an object is joined to nothing"},
		{file: "third.jsonl", drawing: 6, why: "a line goes through an object"},
		{file: "third.jsonl", drawing: 7, alt: "A diagram of 2 objects, joined by 1 arrow: A; B.", all: "The objects: A; B. Arrow: from A to B."},
		{file: "third.jsonl", drawing: 8, why: "a label stands where two lines cross"},
		{file: "third.jsonl", drawing: 9, alt: "A diagram of 2 objects, joined by 1 line: A; B.", all: "The objects from left to right: A; B. Line: between A and B."},
		{file: "third.jsonl", drawing: 10, why: "a line ends in a mark that is no arrow head"},
		{file: "third.jsonl", drawing: 11, alt: "A diagram of 2 objects, joined by 1 arrow: A; B.", all: "The objects: A; B. In an ellipse: A. In a double circle: B. Arrow: from A to B."},
		{file: "third.jsonl", drawing: 12, alt: "A diagram of 3 objects, joined by 2 arrows: A; B; C.", all: "The objects: A; B; C. Arrows: from A to B then to C."},
		{file: "third.jsonl", drawing: 13, alt: "A diagram of 3 objects, joined by 2 arrows: A; B; C.", all: "The objects: A; B; C. Red arrow: from A to B. Blue arrow: from B to C."},
		{file: "third.jsonl", drawing: 14, why: "words are there that nobody sees"},
		{file: "third.jsonl", drawing: 15, alt: "A diagram of 2 objects, joined by 2 arrows: A; B.", all: "The objects from left to right: A; B. Arrows: from A to B; from B to A."},
		{file: "thirdxy.jsonl", drawing: 0, why: "it draws lines that are no arrows"},
		{file: "thirdxy.jsonl", drawing: 1, why: "a sign stands on an arrow"},
		{file: "thirdxy.jsonl", drawing: 2, why: "an object is a sign without words"},
		{file: "thirdxy.jsonl", drawing: 3, alt: "A diagram of 2 objects, joined by 1 arrow: A; B.", all: "The objects from left to right: A; B. Arrow: from A to B."},
		{file: "thirdxy.jsonl", drawing: 4, alt: "A diagram of 2 objects, joined by 1 arrow: Hom(A,B); B.", all: "The objects from left to right: Hom(A,B); B. Arrow: Hom(f,1), from Hom(A,B) to B."},
		{file: "thirdxy.jsonl", drawing: 5, alt: "A diagram of 2 objects, joined by 1 arrow: A; B.", all: "The objects from left to right: A; B. Arrow: f, from A to B."},
		{file: "thirdxy.jsonl", drawing: 6, why: "a sign stands on an arrow"},
		{file: "xypic.jsonl", drawing: 0, alt: "A diagram of 5 objects in 2 rows, joined by 5 arrows and 1 line: A; B super vee; C times sub S D; Bun sub G; 0.",
			all: "Row 1: A; B super vee. Row 2: C times sub S D; Bun sub G; 0. Arrows: f, from A to B super vee; a, from C times sub S D to Bun sub G; " +
				"b, from C times sub S D to Bun sub G. Hooked arrow: ι sub 1, from A to C times sub S D. " +
				"Dashed arrow with two heads: g, from B super vee to Bun sub G. Double line (equality): between Bun sub G and 0."},
		{file: "xypic.jsonl", drawing: 1, alt: "A diagram of 3 objects, joined by 4 arrows: X; Y; Z.",
			all: "The objects from left to right: X; Y; Z. Arrows: u, from X to Y; v, from X to Y; h, from X back to itself. Dotted arrow: k, from Y to Z."},
		{file: "xypic.jsonl", drawing: 2, why: "words stand beside the objects and the arrows"},
	}
	for _, test := range tests {
		words, err := Describe(&recorded(t, test.file)[test.drawing])
		if err != nil {
			if err.Error() != test.why {
				t.Errorf("%s, drawing %d: %v", test.file, test.drawing+1, err)
			}
			continue
		}
		if all := strings.TrimSpace(words.Long + " " + words.Details); words.Alt != test.alt || all != test.all || test.why != "" {
			t.Errorf("%s, drawing %d:\n%s\n%s", test.file, test.drawing+1, words.Alt, all)
		}
	}
}

// Everything that is not explained refuses the drawing: a part of it must never be left out in silence.
func TestWhatIsNotExplainedIsRefused(t *testing.T) {
	entry := func(x float64, text string) Entry { return Entry{At: Point{x, 0}, Words: []Piece{{Text: text}}} }
	arrow := func(change func(*Arrow)) Arrow {
		drawn := Arrow{Tail: "{}", Stem: "{-}", Head: "{>}", Ends: []Point{{0, 0}, {50, 0}}}
		change(&drawn)
		return drawn
	}
	tests := []struct {
		why    string
		change func(*Record)
	}{
		{"", func(*Record) {}},
		{"the sign msam10:7 has no known character", func(r *Record) { r.Entries[0].Words = []Piece{{Unknown: "msam10:7"}} }},
		{`the sign "⟔" has no word`, func(r *Record) { r.Entries[0].Words = []Piece{{Text: "⟔"}} }},
		{"an arrow does not go from one object to another", func(r *Record) { r.Arrows[0].Ends[1] = Point{50, 40} }},
		{"an arrow does not go from one object to another", func(r *Record) { r.Arrows[0].Ends = nil }},
		{`the head "*" of an arrow is not known`, func(r *Record) { r.Arrows[0].Head = "{*}" }},
		{"words stand where no arrow is drawn", func(r *Record) {
			r.Arrows[0] = arrow(func(a *Arrow) { a.Stem, a.Head, a.Labels = "{}", "{}", []Entry{entry(25, "x")} })
		}},
		{"words stand beside the objects and the arrows", func(r *Record) { r.Others = []Entry{entry(25, "x")} }},
		{"it is no diagram of objects and arrows", func(r *Record) { r.Arrows = nil }},
		{"it is no diagram of objects and arrows", func(r *Record) { r.Kind = "picture" }},
	}
	for _, test := range tests {
		record := Record{Kind: "xy", Entries: []Entry{entry(0, "A"), entry(50, "B")}, Arrows: []Arrow{arrow(func(*Arrow) {})}}
		test.change(&record)
		got := ""
		if _, err := Describe(&record); err != nil {
			got = err.Error()
		}
		if got != test.why {
			t.Errorf("got %q, want %q", got, test.why)
		}
	}
}

func TestPiecesAreSaidAsTheyAreRead(t *testing.T) {
	text := func(s string) []Piece { return []Piece{{Text: s}} }
	tests := []struct {
		pieces []Piece
		want   string
	}{
		{[]Piece{{Text: "f"}, {Sup: text("∗")}}, "f star"},
		{[]Piece{{Text: "f"}, {Sup: text("−1")}, {Text: "(x)"}}, "f inverse (x)"},
		{[]Piece{{Text: "X"}, {Sub: text("n+1")}}, "X sub n plus 1 end sub"},
		{[]Piece{{Accent: text("˜"), On: text("AB")}}, "AB tilde"},
		{[]Piece{{Accent: text("ˆ"), On: text("A+B")}}, "begin hat A plus B end hat"},
		{[]Piece{{Rows: [][]Piece{text("1"), text("0")}}}, "1 above 0"},
		{text("A▷◁B,"), "A bowtie B"},
		{text("..."), "dots"},
		{text("ℤ"), "Z"},
	}
	for _, test := range tests {
		if got, err := say(test.pieces, false); err != nil || got != test.want {
			t.Errorf("%+v: %q, want %q (%v)", test.pieces, got, test.want, err)
		}
	}
	if got, _ := say(text("𝓜ℤ𝕬"), true); got != "script M blackboard Z Fraktur A" {
		t.Errorf("alphabets: %q", got)
	}
}

func TestColoursHaveNames(t *testing.T) {
	for recorded, want := range map[string]string{"": "black", "gray 0": "black", "gray 0.5": "grey", "gray 0.9": "light grey", "gray 1": "white",
		"rgb 1,0,0": "red", "rgb 0.8,0.8,1": "light blue", "rgb 0,0.5,0": "green", "rgb 0.75,0.5,0.25": "orange", "rgb 0.4,0.2,0": "brown",
		"rgb 1,0,1": "magenta", "cmyk 0,1,1,0": "red", "cmyk 0,0,0,1": "black", "hsb 1,1": "coloured", "rgb 0,0,0.3": "dark blue"} {
		if got := colourName(recorded); got != want {
			t.Errorf("%q: %q, want %q", recorded, got, want)
		}
	}
}

func TestADrawingIsFoundByItsPlace(t *testing.T) {
	records := recorded(t, "tikz.jsonl")
	book := NewBook(append(records, records[1]))
	if words, err := book.Describe("tikz.tex", records[0].Line); err != nil || !strings.HasPrefix(words.Alt, "A diagram of 4 objects") {
		t.Errorf("%v %v", words, err)
	}
	for _, line := range []int{1, records[1].Line} {
		if words, err := book.Describe("tikz.tex", line); err == nil {
			t.Errorf("line %d: %v", line, words)
		}
	}
}

// A damaged record is refused, whatever it holds.
func TestADamagedRecordIsRefused(t *testing.T) {
	node := func(name string, x float64) Node {
		return Node{Name: name, Centre: &Point{x, 0}, Words: []Piece{{Text: name}}}
	}
	for _, after := range []int{-1, 7} {
		record := Record{Kind: "pgf", Nodes: []Node{node("a", 0), node("b", 50)}, Paths: []Path{{After: after}, {Parts: []Part{{Kind: "moveto"}}}}}
		if _, err := Describe(&record); err == nil || err.Error() != "the record is damaged" {
			t.Errorf("after %d: %v", after, err)
		}
	}
	for _, recorded := range []string{"rgb NaN,0,0", "rgb 2,0,0", "cmyk -1,0,0,0", "gray Inf"} {
		if got := colourName(recorded); got != "coloured" {
			t.Errorf("%s: %s", recorded, got)
		}
	}
}

// Many objects with long names leave a short text in the long description, never none: the sidecar refuses details without one.
func TestDetailsNeverStandAlone(t *testing.T) {
	record := Record{Kind: "xy"}
	for index := range 9 {
		x := float64(index * 60)
		record.Entries = append(record.Entries, Entry{At: Point{x, 0}, Words: []Piece{{Text: string(rune('A' + index))}, {Sub: []Piece{{Text: "1+1+1+1"}}}}})
		if index > 0 {
			record.Arrows = append(record.Arrows, Arrow{Stem: "-", Head: ">", Ends: []Point{{x - 60, 0}, {x, 0}}})
		}
	}
	words, err := Describe(&record)
	if err != nil || words.Details == "" || words.Long != "A diagram of 9 objects, joined by 8 arrows. The details name them one by one." {
		t.Errorf("%+v, %v", words, err)
	}
}

func TestATripleArrowIsNoDoubleOne(t *testing.T) {
	if _, _, err := xyStyle(&Arrow{Stem: "3{-}", Head: ">"}); err == nil {
		t.Error("taken for a double arrow")
	}
}
