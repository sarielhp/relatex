package front

import (
	"slices"

	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// readRoleLayout builds an authorLayout directly from the collector's passive shipout
// role_layout boxes when every author (1..N) appears on a single frontmatter page.
// Returns (nil, false) when role_layout is absent, incomplete, or spans multiple pages so
// callers fall back to word-box scraping.
func readRoleLayout(ctx *core.Ctx) (*authorLayout, bool) {
	doc := ctx.Doc.Document
	authors := fm(ctx).authors
	if doc == nil || len(doc.RoleLayout) == 0 || len(authors) < 2 {
		return nil, false
	}
	page, authorBoxes, otherBoxes, ok := collectAuthorRoleBoxes(doc.RoleLayout, len(authors))
	if !ok {
		return nil, false
	}
	boxes := make([]authorNameBox, len(authors))
	for i := range authors {
		boxes[i] = authorBoxes[i+1]
	}
	layout := &authorLayout{
		boxes:     boxes,
		fromRoles: true,
		rolePage:  page,
		roleBoxes: otherBoxes,
	}
	finalizeAuthorLayout(layout)
	return layout, true
}

func collectAuthorRoleBoxes(pages []frontpage.RoleLayoutPage, count int) (int64, map[int]authorNameBox, [][4]float64, bool) {
	authorBoxes := make(map[int]authorNameBox, count)
	var foundPage int64
	var otherBoxes [][4]float64
	for _, page := range pages {
		pageHasAuthor := false
		for _, box := range page.Boxes {
			rect := roleBoxRect(box)
			if box.Role != "authors" {
				if foundPage == 0 || page.Page == foundPage {
					otherBoxes = append(otherBoxes, rect)
				}
				continue
			}
			inst := int(box.Inst)
			if inst < 1 || inst > count {
				return 0, nil, nil, false
			}
			if foundPage != 0 && page.Page != foundPage {
				return 0, nil, nil, false
			}
			foundPage = page.Page
			pageHasAuthor = true
			authorBoxes[inst] = mergeAuthorRoleBox(authorBoxes[inst], rect, geometry.SPToBP(float64(box.BaselineY)))
		}
		if pageHasAuthor && len(authorBoxes) == count {
			return foundPage, authorBoxes, otherBoxes, true
		}
	}
	return 0, nil, nil, false
}

func roleBoxRect(box frontpage.RoleLayoutBox) [4]float64 {
	return [4]float64{
		geometry.SPToBP(float64(box.X0)),
		geometry.SPToBP(float64(box.Y0)),
		geometry.SPToBP(float64(box.X1)),
		geometry.SPToBP(float64(box.Y1)),
	}
}

func mergeAuthorRoleBox(existing authorNameBox, rect [4]float64, baselineY float64) authorNameBox {
	if !existing.hasBaseline {
		return authorNameBox{
			first:       rect,
			full:        rect,
			centre:      (rect[0] + rect[2]) / 2,
			baselineY:   baselineY,
			hasBaseline: true,
			start:       -1,
			end:         -1,
		}
	}
	full := [4]float64{
		min(existing.full[0], rect[0]),
		min(existing.full[1], rect[1]),
		max(existing.full[2], rect[2]),
		max(existing.full[3], rect[3]),
	}
	first := existing.first
	firstBase := existing.baselineY
	if baselineY < firstBase-4 || (absFloat(baselineY-firstBase) <= 4 && rect[0] < first[0]) {
		first = rect
		firstBase = baselineY
	}
	return authorNameBox{
		first:       first,
		full:        full,
		centre:      (full[0] + full[2]) / 2,
		baselineY:   firstBase,
		hasBaseline: true,
		start:       -1,
		end:         -1,
	}
}

func roleBoxesBetweenLines(boxes [][4]float64, aboveBottom, belowTop float64) bool {
	for _, box := range boxes {
		if box[2]-box[0] <= 0 {
			continue
		}
		if centre := (box[1] + box[3]) / 2; centre > aboveBottom && centre < belowTop {
			return true
		}
	}
	return false
}

const (
	sameEdge    = 2 * 65_536  // the first letters of two lines at one edge begin this near to each other
	otherEnds   = 36 * 65_536 // lines of centred text that begin at one place end at one place
	withoutNote = 60 * 65_536 // a higher box holds the authors' notes at the foot of the page too
)

// BlockSide is where the title block stands: at the left when its title and all its authors begin at one edge and end at
// different ones (LIPIcs, papers4/1021), else in the middle. An author's box with a note at the foot of the page begins at the edge
// in any case; it tells the side only when it ends before the middle of the page (JHEP, papers5/1352, not IEEEtran, papers6/0238).
func BlockSide(ctx *core.Ctx) string {
	const middle, left = "center", "left"
	doc := ctx.Doc.Document
	if doc == nil || doc.PageGeometry == nil || doc.PageGeometry.PaperWidthSP == nil {
		return middle
	}
	seen := map[string]bool{}
	var begin, end []int64
	for _, page := range doc.RoleLayout {
		for _, box := range page.Boxes {
			if box.Role != "title" && box.Role != "authors" {
				continue
			}
			if box.Role == "authors" && box.Y1-box.Y0 > withoutNote && 2*box.X1 >= *doc.PageGeometry.PaperWidthSP {
				return middle
			}
			seen[box.Role] = true
			begin, end = append(begin, box.X0), append(end, box.X1)
		}
	}
	if len(seen) == 2 && slices.Max(begin)-slices.Min(begin) <= sameEdge && slices.Max(end)-slices.Min(end) >= otherEnds {
		return left
	}
	return middle
}

// InTitleBlock sets lines where the title block stands; at the left they are no paragraphs with an indent.
func InTitleBlock(ctx *core.Ctx, lines string) string {
	side := BlockSide(ctx)
	if side == "left" {
		lines = "#set par(first-line-indent: 0pt); " + lines
	}
	return "#align(" + side + ")[" + lines + "]"
}

// AbstractAtEdge reports whether the abstract under a title block at the left begins at the same edge, not set in from it.
func AbstractAtEdge(ctx *core.Ctx) bool {
	if BlockSide(ctx) != "left" {
		return false
	}
	for _, page := range ctx.Doc.Document.RoleLayout {
		title := slices.IndexFunc(page.Boxes, func(box frontpage.RoleLayoutBox) bool { return box.Role == "title" })
		abstract := slices.IndexFunc(page.Boxes, func(box frontpage.RoleLayoutBox) bool { return box.Role == "abstract" })
		if title >= 0 && abstract >= 0 {
			return max(page.Boxes[abstract].X0-page.Boxes[title].X0, page.Boxes[title].X0-page.Boxes[abstract].X0) <= sameEdge
		}
	}
	return false
}
