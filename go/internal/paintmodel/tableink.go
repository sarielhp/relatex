package paintmodel

import (
	"fmt"
	"strconv"
)

func tableInkOfCells(cells []gridInkCell) string {
	inks := map[string]bool{}
	for _, cell := range cells {
		for _, color := range cell.colors {
			inks[color] = true
		}
	}
	if len(inks) != 1 {
		return ""
	}
	for ink := range inks {
		return ink
	}
	return ""
}

// tableColorFromInk turns a #rrggbb table ink ("" for black) into the browser computed CSS colour.
func tableColorFromInk(ink string) (string, error) {
	if ink == "" {
		return Color, nil
	}
	return CSSRGB(ink)
}

// CSSRGB is a #rrggbb colour as the browser reports a computed one, "rgb(r, g, b)".
func CSSRGB(hex string) (string, error) {
	if len(hex) != 7 || hex[0] != '#' {
		return "", refusal("Invalid table ink %q", hex)
	}
	channels := [3]int64{}
	for index := range channels {
		value, err := strconv.ParseUint(hex[1+2*index:3+2*index], 16, 8)
		if err != nil {
			return "", refusal("Invalid table ink %q", hex)
		}
		channels[index] = int64(value)
	}
	return fmt.Sprintf("rgb(%d, %d, %d)", channels[0], channels[1], channels[2]), nil
}
