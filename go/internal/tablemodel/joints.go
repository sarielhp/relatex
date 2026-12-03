package tablemodel

// jointTolerance is how far apart (sp) a joint's edge and a cell's edge may be and still touch:
// the 2 sp a horizontal rule's coverage is judged by.
const jointTolerance = 2.0

// JointCover is how much of a horizontal rule's extent [from, to] (row coordinates, clipped to the
// table's columns; the row's left edge is at left on the page) the joints of vertical rules cover
// outside the owners' cells.
// tabularray leaves a horizontal rule out through a cell spanning rows and starts the next segment
// one rule width early, over the vertical rule at the span's edge (papers6/0290, Table 2: 26214 sp).
// A joint is a vertical rule of the fragment that crosses the horizontal rule's centre, overlaps no
// owner and touches an owner's edge: that sliver is the vertical rule's, not the spanned cell's.
func JointCover(rules []*NativeRule, left, from, to, center float64, owners [][2]float64) (float64, error) {
	seen := map[[2]float64]bool{}
	covered := 0.0
	for _, rule := range rules {
		x0, x1, ok, err := crossingVertical(rule, left, center)
		if err != nil {
			return 0, err
		}
		if !ok || seen[[2]float64{x0, x1}] || !jointOf(x0, x1, owners) {
			continue
		}
		seen[[2]float64{x0, x1}] = true
		if first, last := max(from, x0), min(to, x1); first < last {
			covered += last - first
		}
	}
	return covered, nil
}

// crossingVertical is a drawn vertical rule's extent in row coordinates when it crosses the
// horizontal line at center.
func crossingVertical(rule *NativeRule, left, center float64) (float64, float64, bool, error) {
	if rule.Math {
		return 0, 0, false, nil
	}
	fill, err := AreaFillRule(rule)
	if err != nil || fill || len(rule.RectSP) < 4 {
		return 0, 0, false, err
	}
	var rect [4]float64
	for i, value := range rule.RectSP[:4] {
		coordinate, err := ruleCoordinate(value)
		if err != nil {
			return 0, 0, false, err
		}
		rect[i] = coordinate
	}
	x, y, width, height := rect[0], rect[1], rect[2], rect[3]
	if width >= height || center < y || center > y+height {
		return 0, 0, false, nil
	}
	return x - left, x + width - left, true, nil
}

// jointOf reports whether the extent [x0, x1] overlaps no owner and touches one owner's edge.
func jointOf(x0, x1 float64, owners [][2]float64) bool {
	touches := false
	for _, owner := range owners {
		if min(x1, owner[1])-max(x0, owner[0]) > jointTolerance {
			return false
		}
		if abs(x1-owner[0]) <= jointTolerance || abs(x0-owner[1]) <= jointTolerance {
			touches = true
		}
	}
	return touches
}
