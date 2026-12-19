package html

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// listStyle is a list's or list item's style attribute. A list prints its markers as its items'
// text, so it has no list style; an item whose marker a beamer theme draws (decision 127: a square,
// a ball) has none in its text and shows it as its own list style, in the theme's colour
// (data-marker-color, painted by itemMarkerCSS).
func listStyle(node *paperdoc.Node) string {
	if node == nil || node.Marker == nil {
		return ` style="list-style:none"`
	}
	attributes := ` style="list-style-type:` + htmlkit.Escape(sanitizeCSSIdent(node.Marker.Shape)) + `"`
	if node.Marker.Color != nil {
		attributes += ` data-marker-color="` + htmlkit.Escape(*node.Marker.Color) + `"`
	}
	return attributes
}

func sanitizeCSSIdent(value string) string {
	var out strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			out.WriteRune(r)
		}
	}
	if out.Len() == 0 {
		return "none"
	}
	return out.String()
}

func sanitizeCSSColor(value string) string {
	var out strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == '#' || r == '(' || r == ')' || r == ',' || r == '.' || r == '%' || r == '-' || r == ' ' {
			out.WriteRune(r)
		}
	}
	if out.Len() == 0 {
		return "currentColor"
	}
	return out.String()
}

// itemMarkerCSS paints each drawn list marker's colour: one ::marker rule per colour.
func itemMarkerCSS(doc *paperdoc.Document) string {
	if doc == nil {
		return ""
	}
	colors := []string{}
	for _, node := range doc.Nodes {
		if node != nil && node.Marker != nil && node.Marker.Color != nil && !slices.Contains(colors, *node.Marker.Color) {
			colors = append(colors, *node.Marker.Color)
		}
	}
	slices.Sort(colors)
	var css strings.Builder
	for _, color := range colors {
		css.WriteString(`li[data-marker-color="` + htmlkit.EscapeCSSString(color) + `"]::marker{color:` + sanitizeCSSColor(color) + `}`)
	}
	return css.String()
}
