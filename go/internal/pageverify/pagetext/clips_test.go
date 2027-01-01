package pagetext

import (
	"strings"
	"testing"
)

// A line counts where it is seen: the axis of a graphic begins far from its box and shows only the part within the clip (papers4/1063), and lines
// beside the paper are not printed (papers/0116).
func TestASlantedLineIsSeenWithinItsClip(t *testing.T) {
	stroke := func(points string) string {
		at := strings.Fields(points)
		return `<stroke_path linewidth=".4" transform="1 0 0 1 0 0">` + "\n" + `<moveto x="` + at[0] + `" y="` + at[1] + `"/>` + "\n" +
			`<lineto x="` + at[2] + `" y="` + at[3] + `"/>` + "\n</stroke_path>\n"
	}
	const clip = `<clip_path winding="nonzero" transform="1 0 0 1 0 0">` + "\n" + `<moveto x="100" y="100"/><lineto x="200" y="100"/><lineto x="200" y="200"/>` + "\n</clip_path>\n"
	graphic := Drawings{3: {{100, 100, 200, 200}}}
	for name, one := range map[string]struct {
		drawn string
		want  int
	}{
		"in the graphic, begun outside": {clip + stroke("-900 50 190 180") + "<pop_clip/>\n", 0},
		"after the graphic":             {clip + "<pop_clip/>\n" + stroke("50 250 90 280"), 1},
		"a clip within a clip":          {clip + clip + "<pop_clip/>\n" + stroke("50 50 190 180") + "<pop_clip/>\n", 0},
		"outside, not clipped":          {stroke("50 250 90 280"), 1},
		"clipped to nothing":            {clip + stroke("50 250 90 280") + "<pop_clip/>\n", 0},
		"beside the paper":              {stroke("614 40 622 49"), 0},
		"over the edge of the paper":    {stroke("580 40 640 90"), 1},
	} {
		lines := SlantedLines(`<page number="3" mediabox="0 0 612 792">`+"\n"+one.drawn+"</page>\n", graphic)
		if len(lines) != one.want {
			t.Errorf("%s: %v", name, lines)
		}
	}
}
