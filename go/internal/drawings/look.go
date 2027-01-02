package drawings

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

// A colour, a thick line or the shape around an object is said where it tells parts of the drawing apart, and only there.

// lineRatio is how much thicker a line is than the usual one of its drawing when it stands out.
const lineRatio = 1.4

// maxLooks is how many kinds of objects are told apart by name.
const maxLooks = 4

// standOut names the colours and the widths of the arrows where they are not all alike. Black and the usual width need no name.
func (d *diagram) standOut() {
	colours, widths := map[string]int{}, map[float64]int{}
	for _, joined := range d.joins {
		colours[joined.colour]++
		if !joined.style.double { // its width is that of both lines and the gap
			widths[joined.width]++
		}
	}
	usual, most := 0.0, 0
	for width, count := range widths {
		if count > most || count == most && width < usual {
			usual, most = width, count
		}
	}
	for index := range d.joins {
		joined := &d.joins[index]
		if name := colourName(joined.colour); len(colours) > 1 && name != "black" {
			joined.style.colour = name
		}
		switch {
		case joined.style.double:
		case joined.width > usual*lineRatio:
			joined.style.weight = "thick"
		case joined.width*lineRatio < usual:
			joined.style.weight = "thin"
		}
	}
}

// look is what is drawn around an object.
type look struct {
	shape, outline, fill string
	double               bool
}

func lookOf(node *Node) look {
	painted := look{}
	if strings.Contains(node.Drawn, "draw") {
		painted.double = node.Inner > 0
		painted.outline = colourName(node.Stroke)
	}
	if strings.Contains(node.Drawn, "fill") {
		if painted.fill = colourName(node.Fill); painted.fill == "white" {
			painted.fill = ""
		}
	}
	if painted.fill == "" && (painted.outline == "" || painted.outline == "white") {
		return look{} // nothing to see
	}
	if painted.outline == "black" {
		painted.outline = ""
	}
	switch node.Shape {
	case "circle", "rectangle", "ellipse", "diamond":
		painted.shape = node.Shape
		if node.Shape == "circle" && stretched(node.Border) {
			painted.shape = "ellipse"
		}
	default:
		painted.shape = "frame"
	}
	return painted
}

// stretched tells that a border is wider than high, or higher than wide.
func stretched(border []Point) bool {
	if len(border) == 0 {
		return false
	}
	least, most := border[0], border[0]
	for _, at := range border {
		for axis := range at {
			least[axis], most[axis] = math.Min(least[axis], at[axis]), math.Max(most[axis], at[axis])
		}
	}
	wide, high := most[0]-least[0], most[1]-least[1]
	return math.Abs(wide-high) > 0.05*math.Max(wide, high)
}

// phrase is where the objects of this look stand: "in red circles filled light blue".
func (l look) phrase(many bool) string {
	var words []string
	if l.double {
		words = append(words, "double")
	}
	if l.outline != "" {
		words = append(words, l.outline)
	}
	shape := l.shape
	if many {
		shape += "s"
	}
	words = append(words, shape)
	if l.fill != "" {
		words = append(words, "filled", l.fill)
	}
	phrase := strings.Join(words, " ")
	switch {
	case many:
		return "In " + phrase
	case strings.ContainsRune("aeiou", rune(phrase[0])):
		return "In an " + phrase
	}
	return "In a " + phrase
}

// looks says which objects stand in which shapes, when they are not all alike.
func (d *diagram) looks() string {
	var order []look
	groups := map[look][]string{}
	for _, object := range d.objects {
		if groups[object.look] == nil {
			order = append(order, object.look)
		}
		groups[object.look] = append(groups[object.look], object.called)
	}
	if len(order) < 2 {
		return ""
	}
	if len(order) > maxLooks {
		return " The shapes or colours around the objects differ."
	}
	var text strings.Builder
	for _, one := range order {
		if one != (look{}) {
			text.WriteString(" " + one.phrase(len(groups[one]) > 1) + ": " + strings.Join(groups[one], "; ") + ".")
		}
	}
	return text.String()
}

// colourName is the common name nearest to a recorded colour, "rgb 1,0,0" or "gray 0.5"; "coloured" when it cannot be read.
func colourName(recorded string) string {
	if recorded == "" {
		return "black"
	}
	model, list, _ := strings.Cut(recorded, " ")
	var values []float64
	for text := range strings.SplitSeq(list, ",") {
		value, err := strconv.ParseFloat(text, 64)
		if err != nil || !(value >= 0 && value <= 1) {
			return "coloured"
		}
		values = append(values, value)
	}
	switch {
	case model == "gray" && len(values) == 1:
		return greyName(values[0])
	case model == "rgb" && len(values) == 3:
		return mixedName(values[0], values[1], values[2])
	case model == "cmyk" && len(values) == 4:
		light := 1 - values[3]
		return mixedName(float64((1-values[0])*light), float64((1-values[1])*light), float64((1-values[2])*light))
	}
	return "coloured"
}

func greyName(light float64) string {
	switch {
	case light < 0.15:
		return "black"
	case light < 0.4:
		return "dark grey"
	case light < 0.75:
		return "grey"
	case light < 0.97:
		return "light grey"
	}
	return "white"
}

// hues are the names of the colours around the circle, each up to an angle.
var hues = []struct {
	to   float64
	name string
}{{15, "red"}, {45, "orange"}, {70, "yellow"}, {165, "green"}, {195, "turquoise"}, {255, "blue"}, {290, "purple"}, {345, "magenta"}, {361, "red"}}

func mixedName(red, green, blue float64) string {
	high, low := max(red, green, blue), min(red, green, blue)
	light := (high + low) / 2
	if high-low < 0.08 {
		return greyName(light)
	}
	var angle float64
	switch high {
	case red:
		angle = math.Mod((green-blue)/(high-low)+6, 6)
	case green:
		angle = (blue-red)/(high-low) + 2
	default:
		angle = (red-green)/(high-low) + 4
	}
	at := slices.IndexFunc(hues, func(hue struct {
		to   float64
		name string
	}) bool {
		return float64(angle*60) < hue.to
	})
	name := hues[at].name
	switch {
	case name == "orange" && light < 0.35:
		return "brown"
	case light > 0.75:
		return "light " + name
	case light < 0.25:
		return "dark " + name
	}
	return name
}
