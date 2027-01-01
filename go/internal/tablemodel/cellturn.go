package tablemodel

import (
	"math"
	"reflect"
)

// A heading set with \rotatebox stands upright or slanted over its column. The document holds the words, and with each printed glyph the
// transformations it was painted under; the page set the words level, and long headings of narrow columns ran over each other
// (papers5/1187, 21 headings).

const (
	// turnSlack is how far a printed matrix may be from a pure rotation, and leastTurn the least angle that counts, in radians.
	turnSlack = 0.01
	leastTurn = 0.02
	// textAscent is the part of a line of text, one em high, above its baseline.
	textAscent = 0.75
)

// CellTurn is the box of a cell's text before it was turned about a point of its baseline, in sp: Start and Above are its left edge and its
// top, seen from that point (Start to the right, Above upwards), Width and Height its size, and Line the distance of its lines.
type CellTurn struct {
	Angle         float64 // counterclockwise, in radians
	Start, Above  float64
	Width, Height float64
	Line          float64
	Lines         int
}

// Turned is whether the text is turned at all.
func (t CellTurn) Turned() bool { return t.Angle != 0 }

// Bounds is the box around the turned text, seen from the point it was turned about, y upwards.
func (t CellTurn) Bounds() (left, bottom, right, top float64) {
	left, bottom, right, top = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	sin, cos := math.Sincos(t.Angle)
	for _, x := range []float64{t.Start, t.Start + t.Width} {
		for _, y := range []float64{t.Above, t.Above - t.Height} {
			atX, atY := float64(x*cos)-float64(y*sin), float64(x*sin)+float64(y*cos)
			left, right, bottom, top = min(left, atX), max(right, atX), min(bottom, atY), max(top, atY)
		}
	}
	return left, bottom, right, top
}

// TurnOf is how the print turned the text of a cell; the zero value for a level one, and for a cell with a picture or a table.
func (r *TableRecords) TurnOf(cell map[string]any) CellTurn {
	if !wordsAlone(cell) {
		return CellTurn{}
	}
	if r.turns == nil {
		r.turns = readTurns(r.Grid)
	}
	return r.turns[cell["source_cell"]]
}

// readTurns reads the turned cells of a grid from their first print, by source cell. A glyph records its transformations where they are
// more than those of its row, which come first: they scale or turn the whole table, and the page sets that level.
func readTurns(grid map[string]any) map[any]CellTurn {
	turns := map[any]CellTurn{}
	for fragment := range records(grid["native_fragments"]) {
		whole := map[any]int{}
		for row := range records(fragment["rows"]) {
			shared, _ := row["transform"].([]any)
			for entry := range records(row["cells"]) {
				whole[entry["cell"]] = len(shared)
			}
		}
		glyphs := map[any][]map[string]any{}
		for glyph := range records(fragment["glyphs"]) {
			glyphs[glyph["cell"]] = append(glyphs[glyph["cell"]], glyph)
		}
		for cell, own := range glyphs {
			if _, known := turns[cell]; !known {
				turns[cell] = turnOf(own, whole[cell])
			}
		}
	}
	return turns
}

// turnOf is the turn all glyphs of a cell share behind the transformations of its row, the first ones; none where they differ.
func turnOf(glyphs []map[string]any, whole int) CellTurn {
	own, _ := glyphs[0]["transform"].([]any)
	if len(own) <= whole {
		return CellTurn{}
	}
	angle := 0.0
	for _, matrix := range own[whole:] {
		part, rotation := rotationOf(matrix)
		if !rotation {
			return CellTurn{}
		}
		angle += part
	}
	last, _ := own[len(own)-1].([]any)
	box := textBox{pivotX: number(last[4]), pivotY: number(last[5]), left: math.Inf(1), right: math.Inf(-1)}
	for _, glyph := range glyphs {
		transform, _ := glyph["transform"].([]any)
		if !reflect.DeepEqual(transform, own) || !box.add(glyph) {
			return CellTurn{}
		}
	}
	if math.Abs(math.Remainder(angle, 2*math.Pi)) < leastTurn {
		return CellTurn{}
	}
	return box.turned(angle)
}

// rotationOf is the angle of a printed matrix that turns or scales and nothing else. The page shows a scaled table at the size of its
// letters.
func rotationOf(matrix any) (angle float64, rotation bool) {
	fields, _ := matrix.([]any)
	if len(fields) != 6 {
		return 0, false
	}
	a, b, c, d := number(fields[0]), number(fields[1]), number(fields[2]), number(fields[3])
	if b == 0 && c == 0 && a > 0 && d > 0 {
		return 0, true
	}
	if math.Abs(a-d) > turnSlack || math.Abs(b+c) > turnSlack || math.Abs(float64(a*d)-float64(b*c)-1) > turnSlack {
		return 0, false
	}
	return math.Atan2(b, a), true
}

// textBox is the text of a cell as TeX set it before the turn: its ends, the size of its largest sign and its baselines.
type textBox struct {
	pivotX, pivotY, left, right, size float64
	lines                             []float64
}

func (b *textBox) add(glyph map[string]any) bool {
	at, _ := glyph["baseline_sp"].([]any)
	if len(at) != 2 || glyph["width_sp"] == nil || glyph["size_sp"] == nil {
		return false
	}
	x, y := number(at[0]), number(at[1])
	b.left, b.right = min(b.left, x), max(b.right, x+number(glyph["width_sp"]))
	b.size = max(b.size, number(glyph["size_sp"]))
	if len(b.lines) == 0 || y >= b.lines[len(b.lines)-1]+float64(lineStep*b.size) {
		b.lines = append(b.lines, y)
	}
	return true
}

func (b *textBox) turned(angle float64) CellTurn {
	line := b.size
	if len(b.lines) > 1 {
		line = (b.lines[len(b.lines)-1] - b.lines[0]) / float64(len(b.lines)-1)
	}
	top := b.lines[0] - float64(textAscent*b.size) - float64((line-b.size)/2)
	return CellTurn{Angle: angle, Start: b.left - b.pivotX, Above: b.pivotY - top, Width: b.right - b.left,
		Height: line * float64(len(b.lines)), Line: line, Lines: len(b.lines)}
}
