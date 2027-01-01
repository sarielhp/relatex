package pagetext

import (
	"math"
	"regexp"
	"slices"
	"strings"
)

// What of a line is seen: a graphic draws beyond its box and shows the part within its clip (the axes of papers4/1063), and nothing is printed beside
// the paper (papers/0116).

var (
	paper     = regexp.MustCompile(`mediabox="(\S+) (\S+) (\S+) (\S+)"`)
	clipEvent = regexp.MustCompile(`(?s)<clip_path\b[^>]*transform="([^"]+)"[^>]*>(.*?)</clip_path>|<clip_(?:text|stroke_text|stroke_path|image_mask)\b|</mask>|<pop_clip`)
	clipPoint = regexp.MustCompile(`\bx(\d?)="([^"]+)" y\d?="([^"]+)"`)
)

// everywhere is the box of a page without a clip.
var everywhere = box{math.Inf(-1), math.Inf(-1), math.Inf(1), math.Inf(1)}

// clipping is the box within which a page is painted from a place in its trace on.
type clipping struct {
	from int
	seen box
}

// clippings are those of a page of mutool's trace, by their places.
func clippings(page string) []clipping {
	first := everywhere
	if found := paper.FindStringSubmatch(page); found != nil {
		first = box{0, 0, number(found[3]) - number(found[1]), number(found[4]) - number(found[2])}
	}
	stack, found := []box{first}, []clipping{{0, first}}
	for _, at := range clipEvent.FindAllStringSubmatchIndex(page, -1) {
		text, last := page[at[0]:at[1]], len(stack)-1
		switch {
		case strings.HasPrefix(text, "<pop_clip"):
			if last > 0 {
				stack = stack[:last]
			}
		case at[2] >= 0:
			stack = append(stack, common(stack[last], clipBox(page[at[2]:at[3]], page[at[4]:at[5]])))
		default:
			// The letters or the picture that clip here say no box.
			stack = append(stack, stack[last])
		}
		found = append(found, clipping{at[1], stack[len(stack)-1]})
	}
	return found
}

// clipBox is the box of the path of a clip.
func clipBox(transform, path string) box {
	m, ok := readMatrix(transform)
	points := clipPoint.FindAllStringSubmatch(path, -1)
	if !ok || len(points) == 0 {
		return everywhere
	}
	found := box{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	for _, own := range points {
		x, y := m.apply(number(own[2]), number(own[3]))
		found = box{min(found[0], x), min(found[1], y), max(found[2], x), max(found[3], y)}
	}
	return found
}

func common(one, other box) box {
	return box{max(one[0], other[0]), max(one[1], other[1]), min(one[2], other[2]), min(one[3], other[3])}
}

// seenAt is the box within which a page is painted at a place in its trace.
func seenAt(clips []clipping, place int) box {
	for _, own := range slices.Backward(clips) {
		if own.from <= place {
			return own.seen
		}
	}
	return everywhere
}

// within is the part of the line from one point to another that is in a box; false when none is.
func within(line [4]float64, seen box) ([4]float64, bool) {
	across, down := line[2]-line[0], line[3]-line[1]
	from, to := 0.0, 1.0
	for _, side := range [4][2]float64{{-across, line[0] - seen[0]}, {across, seen[2] - line[0]}, {-down, line[1] - seen[1]}, {down, seen[3] - line[1]}} {
		switch step, room := side[0], side[1]; {
		case step == 0 && room < 0:
			return line, false
		case step < 0:
			from = max(from, room/step)
		case step > 0:
			to = min(to, room/step)
		}
	}
	part := [4]float64{line[0] + float64(from*across), line[1] + float64(from*down), line[0] + float64(to*across), line[1] + float64(to*down)}
	return part, from < to
}
