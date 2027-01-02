package drawings

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

const (
	maxObjects = 30
	maxArrows  = 45
	// slide is how far an arrow may stand beside the line between its two objects (two arrows side by side), in points.
	slide = 16.0
	// rowGap parts two rows, or two columns, of objects.
	rowGap = 6.0
)

var (
	errNoDiagram = errors.New("it is no diagram of objects and arrows")
	errLooseEnd  = errors.New("an arrow does not go from one object to another")
)

// object is an object of a diagram; row and column count from 1 at the top left.
type object struct {
	words       []Piece
	at          Point
	name        string // its words, as they are read aloud
	called      string // the name in a sentence: "the second 0"
	row, column int
	look        look
}

// style is how an arrow is drawn, as far as it means something.
type style struct {
	colour string // where the arrows differ in it
	weight string // "thick" or "thin", where they differ in it
	line   string // "", "dashed", "dotted", "wavy"
	double bool
	hooked bool
	tailed bool // a small tail, as of an injection
	barred bool // starts at a bar, as "maps to"
	heads  int
	back   int // heads at the start
}

// join is an arrow or a line from one object to another.
type join struct {
	from, to int
	style    style
	labels   [][]Piece
	names    []string // the labels, as they are read aloud
	colour   string   // as recorded
	width    float64
}

// diagram is a drawing understood as objects and arrows.
type diagram struct {
	free    bool // the objects stand in no rows
	objects []object
	joins   []join
}

// understand reads a record as a diagram of objects and arrows.
func understand(record *Record) (*diagram, error) {
	var (
		found *diagram
		err   error
	)
	switch {
	case record.Canvas:
		return nil, errors.New("a part of it is moved or turned as a picture")
	case record.ByHand:
		return nil, errors.New("it draws lines that are no arrows")
	}
	switch record.Kind {
	case "xy":
		found, err = xyDiagram(record)
	case "pgf":
		found, err = tikzDiagram(record)
	default:
		err = errNoDiagram
	}
	if err != nil {
		return nil, err
	}
	switch {
	case len(found.objects) < 2 || len(found.joins) == 0:
		return nil, errNoDiagram
	case len(found.objects) > maxObjects || len(found.joins) > maxArrows:
		return nil, fmt.Errorf("it is too large to hear: %d objects and %d arrows", len(found.objects), len(found.joins))
	}
	found.arrange()
	found.standOut()
	return found, nil
}

// arrange gives the objects their rows and columns and puts them in reading order.
func (d *diagram) arrange() {
	rows := lanes(d.objects, func(o *object) float64 { return -o.at[1] })
	columns := lanes(d.objects, func(o *object) float64 { return o.at[0] })
	order := make([]int, len(d.objects))
	for index := range d.objects {
		order[index] = index
		d.objects[index].row, d.objects[index].column = rows[index], columns[index]
	}
	slices.SortStableFunc(order, func(a, b int) int {
		first, second := &d.objects[a], &d.objects[b]
		if first.row != second.row {
			return first.row - second.row
		}
		return first.column - second.column
	})
	place := make([]int, len(order))
	sorted := make([]object, len(order))
	for to, from := range order {
		place[from], sorted[to] = to, d.objects[from]
	}
	d.objects = sorted
	for index := range d.joins {
		d.joins[index].from, d.joins[index].to = place[d.joins[index].from], place[d.joins[index].to]
	}
}

// lanes numbers the rows (or columns) of the objects: a gap in their places starts a new one.
func lanes(objects []object, place func(*object) float64) []int {
	order := make([]int, len(objects))
	for index := range order {
		order[index] = index
	}
	slices.SortFunc(order, func(a, b int) int {
		if place(&objects[a]) < place(&objects[b]) {
			return -1
		}
		return 1
	})
	lane, last := 0, math.Inf(-1)
	numbers := make([]int, len(objects))
	for _, index := range order {
		if at := place(&objects[index]); at-last > rowGap {
			lane++
			last = at
		}
		numbers[index] = lane
	}
	return numbers
}

func distance(a, b Point) float64 { return math.Hypot(a[0]-b[0], a[1]-b[1]) }
