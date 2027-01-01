package html

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The description of a picture in a grid stands closed under its picture, in the picture's columns. All of them stood below the figure's caption
// before, nine lines "Description of the figure" (papers3/0789), and Orca, which goes by the lines it sees, left the caption out: in the file it
// comes after them. Opened, a description has a row of its own across the figure.
const describedGridCSS = `@media (min-width: 30.01rem) { figure[data-pictures="grid"] > details[open] { grid-column: 1 / -1 !important; grid-row: var(--open-row) !important; justify-self: stretch !important; } }
`

// detailsStyles stands between the place of a grid's child and those of the descriptions of its pictures.
const detailsStyles = "|"

var (
	gridRow     = regexp.MustCompile(`grid-row:(\d+)`)
	gridColumns = regexp.MustCompile(`^grid-column:[^;]*;`)
)

// describedPlaces makes room in the rows of a grid for the descriptions of its pictures: under each row one for those that are closed, and one
// for each that is opened.
func (g *figureGrid) describedPlaces(float *paperdoc.Node, nodes map[string]*paperdoc.Node) {
	described, total := map[string]int{}, 0
	for _, child := range float.Children {
		described[child] = descriptionsOf(nodes[child])
		total += described[child]
	}
	if g.style == "" || total == 0 {
		return
	}
	next := 0
	for _, child := range float.Children {
		at := gridRow.FindStringSubmatch(g.children[child])
		if at == nil {
			continue
		}
		number, _ := strconv.Atoi(at[1])
		row := (number-1)*(total+2) + 1
		columns := gridColumns.FindString(g.children[child])
		styles := []string{strings.Replace(g.children[child], at[0], fmt.Sprintf("grid-row:%d", row), 1)}
		for range described[child] {
			opened := row + 2 + next
			next++
			place := fmt.Sprintf("grid-row:%d;", opened)
			if described[child] == 1 && columns != "" {
				place = fmt.Sprintf("%sgrid-row:%d;justify-self:center;", columns, row+1)
			}
			styles = append(styles, place+"--open-row:"+strconv.Itoa(opened))
		}
		g.children[child] = strings.Join(styles, detailsStyles)
	}
}

// descriptionLabel is the visible label of a description or of its details, with its number among those of its paragraph.
var descriptionLabel = regexp.MustCompile(`>(` + htmlkit.LongDescriptionSummary + `|` + htmlkit.MoreSummary + `)(?: \(\d+ of \d+\))?</summary>`)

// numberDescriptions numbers the descriptions of a figure's pictures through the figure: those of two rows of pictures were called "1 of 2,
// 2 of 2, 1 of 4" under one caption (books/0003, Figure 17.3). Panels with captions of their own keep theirs.
func numberDescriptions(content string) string {
	total := strings.Count(content, `data-kind="long-description"`)
	if total < 2 || strings.Contains(content, "<figure ") {
		return content
	}
	number := 0
	return descriptionLabel.ReplaceAllStringFunc(content, func(label string) string {
		words := descriptionLabel.FindStringSubmatch(label)[1]
		if words == htmlkit.LongDescriptionSummary {
			number++
		}
		return fmt.Sprintf(">%s (%d of %d)</summary>", words, number, total)
	})
}

func descriptionsOf(node *paperdoc.Node) int {
	count := 0
	if node == nil || node.Type != "paragraph" {
		return 0
	}
	for _, span := range node.Content {
		if _, described := htmlkit.LongDescriptionSpan(span); described && span.Type == "image" {
			count++
		}
	}
	return count
}

// placedDescriptions gives the descriptions behind a paragraph their places.
func placedDescriptions(markup string, styles []string) string {
	const details = `<details id="`
	at := strings.Index(markup, "</p>"+details)
	if at < 0 {
		return markup
	}
	at += len("</p>")
	block, rest := markup[:at], markup[at:]
	for _, style := range styles {
		rest = strings.Replace(rest, details, `<details style="`+style+`" id="`, 1)
	}
	return block + rest
}
