package front

import (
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
