package frontpage

import (
	"cmp"
	"slices"
)

// RoleLayoutPage holds the observed shipout bounding boxes of role-marked glyphs on one page.
type RoleLayoutPage struct {
	Page  int64
	Boxes []RoleLayoutBox
}

// RoleLayoutBox is one (role, inst, call?) bounding box in scaled points (y-down from top of page).
type RoleLayoutBox struct {
	Role      string
	Inst      int64
	Call      *int64
	X0        int64
	Y0        int64
	X1        int64
	Y1        int64
	BaselineY int64
}

// CloneRoleLayout deep-copies role layout pages; empty input returns nil.
func CloneRoleLayout(pages []RoleLayoutPage) []RoleLayoutPage {
	if len(pages) == 0 {
		return nil
	}
	out := make([]RoleLayoutPage, len(pages))
	for i, page := range pages {
		boxes := make([]RoleLayoutBox, len(page.Boxes))
		for j, box := range page.Boxes {
			if box.Call != nil {
				call := *box.Call
				box.Call = &call
			}
			boxes[j] = box
		}
		out[i] = RoleLayoutPage{Page: page.Page, Boxes: boxes}
	}
	return out
}

// DecodeRoleLayout reads kind=="role_layout" records emitted by the collector into typed pages
// sorted by page number. Returns nil when absent or no valid pages are present.
func DecodeRoleLayout(typedRows []map[string]any) []RoleLayoutPage {
	var pages []RoleLayoutPage
	for _, row := range typedRows {
		if row["kind"] != "role_layout" {
			continue
		}
		page, ok := decodeRoleLayoutPage(row)
		if !ok {
			return nil
		}
		pages = append(pages, page)
	}
	if len(pages) == 0 {
		return nil
	}
	slices.SortStableFunc(pages, func(a, b RoleLayoutPage) int {
		return cmp.Compare(a.Page, b.Page)
	})
	return pages
}

// DecodeRoleLayoutJSON reads the stored document.json "role_layout" array. Returns (nil, false)
// when the value is invalid so callers can leave it in Extra for lossless round-tripping.
func DecodeRoleLayoutJSON(raw any) ([]RoleLayoutPage, bool) {
	items, ok := raw.([]any)
	if !ok || len(items) == 0 {
		return nil, false
	}
	pages := make([]RoleLayoutPage, 0, len(items))
	for _, item := range items {
		row, isMap := item.(map[string]any)
		if !isMap || !hasOnlyRoleLayoutPageKeys(row) {
			return nil, false
		}
		page, valid := decodeRoleLayoutPage(row)
		if !valid {
			return nil, false
		}
		pages = append(pages, page)
	}
	return pages, true
}

// EncodeRoleLayout serializes typed role layout pages into document.json's array form.
func EncodeRoleLayout(pages []RoleLayoutPage) []any {
	out := make([]any, len(pages))
	for i, page := range pages {
		boxes := make([]any, len(page.Boxes))
		for j, box := range page.Boxes {
			entry := map[string]any{
				"role":       box.Role,
				"inst":       box.Inst,
				"x0":         box.X0,
				"y0":         box.Y0,
				"x1":         box.X1,
				"y1":         box.Y1,
				"baseline_y": box.BaselineY,
			}
			if box.Call != nil {
				entry["call"] = *box.Call
			}
			boxes[j] = entry
		}
		out[i] = map[string]any{"page": page.Page, "boxes": boxes}
	}
	return out
}

// RoleMarkFormulas collects formula IDs marked role_mark: true in collector "math" records.
// Returns nil when no math record carries role_mark.
func RoleMarkFormulas(mathRows []map[string]any) map[int64]bool {
	var marks map[int64]bool
	for _, row := range mathRows {
		flag, isBool := row["role_mark"].(bool)
		if !isBool || !flag {
			continue
		}
		formula, ok := roleInt(row["formula"])
		if !ok {
			continue
		}
		if marks == nil {
			marks = map[int64]bool{}
		}
		marks[formula] = true
	}
	return marks
}

func decodeRoleLayoutPage(row map[string]any) (RoleLayoutPage, bool) {
	page, ok := roleInt(row["page"])
	if !ok || page < 1 {
		return RoleLayoutPage{}, false
	}
	rawBoxes, isList := row["boxes"].([]any)
	if !isList {
		return RoleLayoutPage{}, false
	}
	boxes := make([]RoleLayoutBox, 0, len(rawBoxes))
	for _, item := range rawBoxes {
		boxMap, isMap := item.(map[string]any)
		if !isMap || !hasOnlyRoleLayoutBoxKeys(boxMap) {
			return RoleLayoutPage{}, false
		}
		box, valid := decodeRoleLayoutBox(boxMap)
		if !valid {
			return RoleLayoutPage{}, false
		}
		boxes = append(boxes, box)
	}
	return RoleLayoutPage{Page: page, Boxes: boxes}, true
}

func decodeRoleLayoutBox(m map[string]any) (RoleLayoutBox, bool) {
	role, roleOK := m["role"].(string)
	inst, instOK := roleInt(m["inst"])
	x0, x0OK := roleInt(m["x0"])
	y0, y0OK := roleInt(m["y0"])
	x1, x1OK := roleInt(m["x1"])
	y1, y1OK := roleInt(m["y1"])
	baseY, baseOK := roleInt(m["baseline_y"])
	if !roleOK || role == "" || !instOK || inst < 0 || !x0OK || !y0OK || !x1OK || !y1OK || !baseOK {
		return RoleLayoutBox{}, false
	}
	box := RoleLayoutBox{Role: role, Inst: inst, X0: x0, Y0: y0, X1: x1, Y1: y1, BaselineY: baseY}
	if rawCall, present := m["call"]; present {
		call, callOK := roleInt(rawCall)
		if !callOK || call < 1 {
			return RoleLayoutBox{}, false
		}
		box.Call = &call
	}
	return box, true
}

func roleInt(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	default:
		return 0, false
	}
}

func hasOnlyRoleLayoutPageKeys(m map[string]any) bool {
	for key := range m {
		if key != "page" && key != "boxes" {
			return false
		}
	}
	return true
}

func hasOnlyRoleLayoutBoxKeys(m map[string]any) bool {
	for key := range m {
		switch key {
		case "role", "inst", "call", "x0", "y0", "x1", "y1", "baseline_y":
		default:
			return false
		}
	}
	return true
}
