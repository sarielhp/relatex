// Package drawings puts into words what TeX said of a drawing while it set it (extensions/drawings): the objects, the arrows and
// the labels of a diagram. Nothing is read from the picture. A drawing with one part that is not explained is refused with the
// reason, never half described.
package drawings

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
)

// lineLimit bounds one recorded drawing; a plot with thousands of points is longer and no diagram.
const lineLimit = 4 << 20

// Piece is a part of a drawing's words: letters as printed, or a built-up part of a formula.
type Piece struct {
	Text    string // letters, when the piece is no built-up part
	Unknown string // a sign of a font whose characters are not known, as font:slot

	Sub, Sup    []Piece
	Top, Bottom []Piece
	Root        []Piece
	Degree      []Piece
	Accent      []Piece
	Below       []Piece
	On          []Piece
	Over        []Piece
	Under       []Piece
	Rows        [][]Piece // the rows of a matrix
}

// UnmarshalJSON reads a piece: a string of letters, or an object.
func (p *Piece) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		return json.Unmarshal(data, &p.Text)
	}
	type built Piece
	return json.Unmarshal(data, (*built)(p))
}

// Point is a place in the picture, in points, the second number growing upwards.
type Point [2]float64

// Node is a node of a pgf picture.
type Node struct {
	Name   string
	Shape  string
	At     Point
	Centre *Point
	Border []Point
	Words  []Piece
	Drawn  string // how its border is painted: "draw,", "fill,draw,"
	Stroke string
	Fill   string
	Inner  float64 // the width of the gap in a doubled border
	Faint  bool    // its words are transparent
}

// Path is a painted path of a pgf picture.
type Path struct {
	Parts  []Part
	How    string
	First  string
	Last   string
	Dash   string
	Inner  float64
	Width  float64
	Stroke string
	After  int        // how many nodes were set before the path was painted
	Extra  string     // "pre" or "post": painted once more below or above the path itself
	Marked bool       // something was painted above it
	Faint  bool       // it is transparent
	Short  [2]float64 // by how much its two ends are drawn shorter than recorded
}

// Part is one step of a path: what it is and where it goes.
type Part struct {
	Kind string
	At   Point
}

// UnmarshalJSON reads a step as it is recorded, ["lineto", x, y].
func (p *Part) UnmarshalJSON(data []byte) error {
	return json.Unmarshal(data, &[]any{&p.Kind, &p.At[0], &p.At[1]})
}

// Entry is an object or a label of an xy-pic diagram: its reference point, how far it reaches left, right, down and up, its words.
type Entry struct {
	At    Point
	Reach [4]float64
	Words []Piece
	Sign  bool // it prints something that is no words
}

// Arrow is an arrow of an xy-pic diagram, with its parts as the author typed them.
type Arrow struct {
	Tail, Stem, Head string
	Ends             []Point
	Labels           []Entry
	Signs            int // how many signs stand on it that are no words, its own head and tail among them
}

// Record is one drawing as TeX said it.
type Record struct {
	Number int
	Kind   string // "pgf" or "xy"
	File   string
	Line   int

	Nodes  []Node
	Paths  []Path
	Canvas bool    // the driver moved a part of it: the recorded places are not those on the page
	Shift  float64 // how far the driver moved an arrow, at most

	Entries []Entry
	Arrows  []Arrow
	Others  []Entry
	ByHand  bool // lines are drawn that are no arrows
}

// Read reads the drawings of one run. An unreadable line is an error: the file is the module's own.
func Read(from io.Reader) ([]Record, error) {
	lines := bufio.NewScanner(from)
	lines.Buffer(make([]byte, 0, 64<<10), lineLimit)
	var records []Record
	for lines.Scan() {
		var record Record
		if err := json.Unmarshal(lines.Bytes(), &record); err != nil {
			return nil, fmt.Errorf("drawing %d: %w", len(records)+1, err)
		}
		records = append(records, record)
	}
	return records, lines.Err()
}
