package panels

import (
	"cmp"
	"slices"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// overlapShare is the part of the smaller of two pictures that may reach over the other without their standing in one row, or in
// one column: pictures over one another may be drawn together a little.
const overlapShare = 0.25

// placedRows are the rows in which LaTeX printed the pictures of a float, each from left to right, by the places the document
// records. Two pictures under one another stay so however narrow they are, and four that were set in two columns stand in the
// same two rows. ok is false without a place for each of them, and where they form no rows (one high picture beside two).
func placedRows(ctx *core.Ctx, facts *Facts, node *paperdoc.Node, images []*paperdoc.Span) (rows [][]int, ok bool) {
	float := enclosingFloat(ctx, facts, node.ID)
	if float == nil || len(images) < 2 {
		return nil, false
	}
	recorded := htmlkit.PicturePlaces(float)
	places := make([]htmlkit.Place, len(images))
	order := make([]int, len(images))
	for index, image := range images {
		if image == nil || image.ID == nil {
			return nil, false
		}
		if places[index], ok = recorded[*image.ID]; !ok {
			return nil, false
		}
		order[index] = index
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(places[a].Top, places[b].Top) })
	for _, index := range order {
		last := len(rows) - 1
		if last < 0 || !slices.ContainsFunc(rows[last], func(other int) bool { return sharesHeight(places[index], places[other]) }) {
			rows = append(rows, []int{index})
			continue
		}
		rows[last] = append(rows[last], index)
	}
	for _, row := range rows {
		slices.SortStableFunc(row, func(a, b int) int { return cmp.Compare(places[a].Left, places[b].Left) })
		if !cleanRow(row, places) {
			return nil, false
		}
	}
	return rows, true
}

// cleanRow is whether every two pictures of a row share its height and none stands over another.
func cleanRow(row []int, places []htmlkit.Place) bool {
	for at, index := range row {
		for _, other := range row[at+1:] {
			if !sharesHeight(places[index], places[other]) || sharesWidth(places[index], places[other]) {
				return false
			}
		}
	}
	return true
}

func sharesHeight(a, b htmlkit.Place) bool { return overlap(a.Top, a.Bottom, b.Top, b.Bottom) }

func sharesWidth(a, b htmlkit.Place) bool { return overlap(a.Left, a.Right, b.Left, b.Right) }

func overlap(from, to, otherFrom, otherTo int64) bool {
	shared := min(to, otherTo) - max(from, otherFrom)
	return float64(shared) > overlapShare*float64(min(to-from, otherTo-otherFrom))
}

// placedPanels are a float's panels in the rows LaTeX printed them in; ok as of placedRows.
func placedPanels(ctx *core.Ctx, facts *Facts, panels []*FloatPanel) ([][]*FloatPanel, bool) {
	images := make([]*paperdoc.Span, len(panels))
	for index, panel := range panels {
		images[index] = panel.image()
	}
	rows, ok := placedRows(ctx, facts, panels[0].node, images)
	return inRows(panels, rows), ok
}

// placeMiniRows sets the panels of a group in the rows LaTeX printed them in, where the document records their places.
func placeMiniRows(ctx *core.Ctx, facts *Facts, group *miniGroup) {
	panels := slices.Concat(group.rows...)
	images := make([]*paperdoc.Span, len(panels))
	for index, panel := range panels {
		images[index] = panel.image
	}
	if len(panels) == 0 {
		return
	}
	if rows, ok := placedRows(ctx, facts, panels[0].node, images); ok {
		group.rows = inRows(panels, rows)
	}
}

func inRows[P any](panels []P, rows [][]int) [][]P {
	placed := make([][]P, len(rows))
	for number, row := range rows {
		for _, index := range row {
			placed[number] = append(placed[number], panels[index])
		}
	}
	return placed
}

// panelChunks are the rows of a model row's pictures: those LaTeX printed, or, where the document does not tell, those the recorded widths come to.
func panelChunks(ctx *core.Ctx, facts *Facts, node *paperdoc.Node, images []*paperdoc.Span, widths []float64, ref float64) [][]int {
	if rows, ok := placedRows(ctx, facts, node, images); ok {
		return rows
	}
	return printedRows(ctx, facts, node, images, panelRowChunks(widths, ref))
}
