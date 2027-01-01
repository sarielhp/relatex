package pagetext

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A slanted line that TeX draws outside a graphic (\diagbox, a struck sign) is drawn on the page too
// (diagonals.rb).

// How far a line goes both across and down to be slanted, in bp.
const slant = 3.0

// aroundLine is how much around the start of a slanted line is looked at, in bp.
const aroundLine = 60.0

var stroke = regexp.MustCompile(`<stroke_path[^>]*transform="([^"]+)"[^>]*>\s*<moveto x="([^"]+)" y="([^"]+)"/>\s*` +
	`<lineto x="([^"]+)" y="([^"]+)"/>\s*</stroke_path>`)

var pageStart = regexp.MustCompile(`<page number="(\d+)"`)

type matrix [6]float64

func readMatrix(text string) (matrix, bool) {
	var found matrix
	fields := strings.Fields(text)
	if len(fields) != len(found) {
		return found, false
	}
	for index, field := range fields {
		value, err := strconv.ParseFloat(field, 64)
		if err != nil {
			return found, false
		}
		found[index] = value
	}
	return found, true
}

// apply maps a point through a PDF matrix.
func (m matrix) apply(x, y float64) (across, down float64) {
	return float64(m[0]*x) + float64(m[2]*y) + m[4], float64(m[1]*x) + float64(m[3]*y) + m[5]
}

func number(text string) float64 {
	value, _ := strconv.ParseFloat(text, 64)
	return value
}

// SlantedLine is where a slanted line starts: page, across and down.
type SlantedLine [3]float64

// SlantedLines are those of mutool's trace that are no line of a graphic.
func SlantedLines(trace string, drawings Drawings) []SlantedLine {
	var found []SlantedLine
	starts := pageStart.FindAllStringSubmatchIndex(trace, -1)
	for index, start := range starts {
		end := len(trace)
		if index+1 < len(starts) {
			end = starts[index+1][0]
		}
		page, _ := strconv.Atoi(trace[start[2]:start[3]])
		text := trace[start[0]:end]
		clips := clippings(text)
		for _, at := range stroke.FindAllStringSubmatchIndex(text, -1) {
			line := make([]string, len(at)/2)
			for group := range line {
				line[group] = text[at[2*group]:at[2*group+1]]
			}
			if across, down, ok := slanted(line, seenAt(clips, at[0])); ok && !framed(drawings[page], across, down) {
				found = append(found, SlantedLine{float64(page), across, down})
			}
		}
	}
	return found
}

// slanted is where the part of a line that is seen starts, when it goes both across and down.
func slanted(line []string, seen box) (across, down float64, ok bool) {
	m, ok := readMatrix(line[1])
	if !ok {
		return 0, 0, false
	}
	x, y := m.apply(number(line[2]), number(line[3]))
	u, v := m.apply(number(line[4]), number(line[5]))
	part, ok := within([4]float64{x, y, u, v}, seen)
	return part[0], part[1], ok && math.Abs(part[0]-part[2]) >= slant && math.Abs(part[1]-part[3]) >= slant
}

func framed(boxes [][4]float64, x, y float64) bool {
	return slices.ContainsFunc(boxes, func(own [4]float64) bool {
		return x >= own[0]-2 && x <= own[2]+2 && y >= own[1]-2 && y <= own[3]+2
	})
}

// diagonalFindings: shown is how many slanted lines the page draws.
func diagonalFindings(lines []SlantedLine, shown int) []finding {
	if len(lines) <= shown {
		return nil
	}
	first := int(lines[0][0])
	at := lines[0]
	return []finding{{kind: "rule", text: fmt.Sprintf("%d slanted lines are printed outside the graphics, %d on the page (first on page %d)",
		len(lines), shown, first), page: first, printed: &Spot{first, at[1] - aroundLine, at[2] - aroundLine, at[1] + aroundLine, at[2] + aroundLine}}}
}
