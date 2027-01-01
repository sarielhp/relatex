package figscan

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// A run of many alike markers is usually data: the describer is told, per panel, which low-degree
// curve the markers follow and how many lie off it, so it need not count or trace them by eye
// (author, 2026-11-30). Coordinates are the box's normalized units, not the plot's data units.
const (
	// minFit is the fewest markers in a panel that get a fit.
	minFit = 8
	// fitShare is the tolerance as a share of the panel's height (of the markers' extent outside a frame).
	fitShare = 0.05
	// inShare is the share of markers a curve must hold within the tolerance.
	inShare = 0.9
	// maxDegree is the highest polynomial degree tried.
	maxDegree = 3
	// minFrame is the least width and height (normalized units) of a rectangle read as a panel frame.
	minFrame = 10.0
	// frameMargin is how far (a share of the frame's shorter side) a marker may lie outside its frame.
	frameMargin = 0.05
	// farthestShown is how many of the markers off the fit are named.
	farthestShown = 3
	// clusterGap is the least distance (normalized units) between two groups of markers outside every frame.
	clusterGap = 8.0
	// maxTurns is the most turns a left-to-right reading of markers may take to count as one curve.
	maxTurns = 5
	// minStretch is the least share of the x range a stretch between turns spans.
	minStretch = 0.02
	// marksPerTurn is how many markers a left-to-right reading needs per turn it claims.
	marksPerTurn = 6
	// trendSamples is how many points along the curve its trend is read from.
	trendSamples = 64
)

// Fit says where one panel's markers of a run lie.
type Fit struct {
	// Panel is the frame holding the markers; nil outside every frame.
	Panel   *[4]float64 `json:"panel,omitempty"`
	Markers int         `json:"markers"`
	// Curve is "line", "quadratic", "cubic" or "circle" (holding inShare of the markers), "sequence"
	// (none holds, but read left to right they make one curve) or "scattered".
	Curve     string  `json:"curve"`
	Tolerance float64 `json:"tolerance"`
	In        int     `json:"in,omitempty"`
	Off       int     `json:"off,omitempty"`
	// Above and Below split the markers off a polynomial (Outside and Inside for a circle).
	Above int `json:"above,omitempty"`
	Below int `json:"below,omitempty"`
	// Trend reads a polynomial left to right: "rising", "falling", "flat" or a sequence with turns.
	Trend  string  `json:"trend,omitempty"`
	Path   []Point `json:"path,omitempty"`
	Center *Point  `json:"center,omitempty"`
	Radius float64 `json:"radius,omitempty"`
	// Farthest are the markers farthest off the curve; Box the markers' extent when scattered.
	Farthest []Point     `json:"farthest,omitempty"`
	Box      *[4]float64 `json:"box,omitempty"`
}

// fitRuns attaches the fits to every collapsed run of the forest, splitting each by panel.
func fitRuns(nodes []*Node, frames [][4]float64) {
	for _, n := range nodes {
		fitRuns(n.Children, frames)
		if n.Count == 0 || len(n.marks) == 0 {
			continue
		}
		for _, panel := range byPanel(n.marks, n.weights, frames) {
			if fit, ok := fitPanel(panel); ok {
				n.Fits = append(n.Fits, fit)
			}
		}
	}
}

// frames are the axis-aligned rectangles large enough to be a plot's panel, smaller than the box.
func frames(nodes []*Node, figureExtent [2]float64) [][4]float64 {
	var out [][4]float64
	for _, n := range nodes {
		if n.Kind != KindPath || len(n.Parts) != 1 {
			continue
		}
		box, ok := rectangle(n.Parts[0])
		width, height := box[2]-box[0], box[3]-box[1]
		if !ok || width < minFrame || height < minFrame || width*height > 0.9*figureExtent[0]*figureExtent[1] {
			continue
		}
		if !slices.Contains(out, box) {
			out = append(out, box)
		}
	}
	return out
}

// rectangle is a part's box when the part is a closed axis-aligned rectangle.
func rectangle(p Part) ([4]float64, bool) {
	points := p.Points
	if len(points) == 5 && points[4] == points[0] {
		points = points[:4]
	}
	if !p.Closed || p.Shape != ShapePolygon || len(points) != 4 {
		return [4]float64{}, false
	}
	box := extent(points)
	for _, q := range points {
		if (q[0] != box[0] && q[0] != box[2]) || (q[1] != box[1] && q[1] != box[3]) {
			return [4]float64{}, false
		}
	}
	return box, true
}

// panelMarks are one panel's markers of a run.
type panelMarks struct {
	panel   *[4]float64
	marks   []Point
	weights []int
}

// byPanel splits markers by the smallest frame holding each; the ones outside every frame split
// into clusters apart by more than clusterGap.
func byPanel(marks []Point, weights []int, frames [][4]float64) []panelMarks {
	index := map[int]int{}
	var out []panelMarks
	for i, p := range marks {
		frame := smallestFrame(p, frames)
		at, ok := index[frame]
		if !ok {
			at = len(out)
			index[frame] = at
			out = append(out, panelMarks{})
			if frame >= 0 {
				box := frames[frame]
				out[at].panel = &box
			}
		}
		out[at].marks = append(out[at].marks, p)
		out[at].weights = append(out[at].weights, weights[i])
	}
	for i, pm := range out {
		if pm.panel == nil {
			return append(append(out[:i:i], out[i+1:]...), clusters(pm)...)
		}
	}
	return out
}

func smallestFrame(p Point, frames [][4]float64) int {
	best, area := -1, math.Inf(1)
	for i, f := range frames {
		// A marker on the frame's edge (a value at the axis limit) spills over it by up to its radius.
		margin := float64(frameMargin * math.Min(f[2]-f[0], f[3]-f[1]))
		if p[0] < f[0]-margin || p[0] > f[2]+margin || p[1] < f[1]-margin || p[1] > f[3]+margin {
			continue
		}
		if a := (f[2] - f[0]) * (f[3] - f[1]); a < area {
			best, area = i, a
		}
	}
	return best
}

// fitPanel fits the lowest-degree polynomial, then a circle, that holds inShare of the markers,
// then reads them left to right as one curve; false when the panel has too few markers. The
// tolerance is a share of the panel's height, of the markers' longer side outside every frame.
func fitPanel(pm panelMarks) (Fit, bool) {
	total := 0
	for _, w := range pm.weights {
		total += w
	}
	if total < minFit || len(pm.marks) < 2 {
		return Fit{}, false
	}
	box := extent(pm.marks)
	height := math.Max(box[2]-box[0], box[3]-box[1])
	if pm.panel != nil {
		height = pm.panel[3] - pm.panel[1]
	}
	tol := round1(math.Max(fitShare*height, 0.1))
	fit := Fit{Panel: pm.panel, Markers: total, Tolerance: tol}
	for degree := 1; degree <= maxDegree; degree++ {
		if coef, ok := robustPoly(pm, degree, tol); ok && held(pm, polyResiduals(pm.marks, coef), tol, total) {
			fit.Curve = curveNames[degree]
			fill(&fit, pm, polyResiduals(pm.marks, coef))
			fit.Trend, fit.Path = trend(coef, box, tol)
			return fit, true
		}
	}
	if center, radius, ok := robustCircle(pm, tol); ok && radius <= math.Max(box[2]-box[0], box[3]-box[1]) && held(pm, circleResiduals(pm.marks, center, radius), tol, total) {
		fit.Curve, fit.Center, fit.Radius = "circle", &center, round1(radius)
		fill(&fit, pm, circleResiduals(pm.marks, center, radius))
		return fit, true
	}
	if words, path, ok := sequence(pm.marks, tol); ok {
		fit.Curve, fit.Trend, fit.Path = "sequence", words, path
		return fit, true
	}
	fit.Curve, fit.Box = "scattered", &box
	return fit, true
}

// sequence reads the markers left to right as one curve when it turns at most maxTurns times and
// once per marksPerTurn markers (turns smaller than the tolerance ignored): its trend and turns.
func sequence(marks []Point, tol float64) (string, []Point, bool) {
	sorted := slices.Clone(marks)
	slices.SortStableFunc(sorted, func(a, b Point) int { return compareFloat(a[0], b[0]) })
	path := zigzag(sorted, tol)
	if len(path)-2 > min(maxTurns, len(marks)/marksPerTurn) || !wide(path) {
		return "", nil, false
	}
	return words(path, tol), path, true
}

// wide reports whether every stretch between a reading's turns spans minStretch of its x range: a
// narrower one is markers stacked above each other (two curves, or a column), not one curve.
func wide(path []Point) bool {
	span := path[len(path)-1][0] - path[0][0]
	for i := 1; i < len(path); i++ {
		if path[i][0]-path[i-1][0] < minStretch*span {
			return false
		}
	}
	return true
}

var curveNames = map[int]string{1: "line", 2: "quadratic", 3: "cubic"}

// held reports whether the curve holds inShare of the markers (counting copies).
func held(pm panelMarks, residuals []float64, tol float64, total int) bool {
	in := 0
	for i, r := range residuals {
		if math.Abs(r) <= tol {
			in += pm.weights[i]
		}
	}
	return float64(in) >= inShare*float64(total)
}

// fill counts the markers in and off the curve, which side, and names the farthest.
func fill(fit *Fit, pm panelMarks, residuals []float64) {
	var off []int
	for i, r := range residuals {
		switch {
		case math.Abs(r) <= fit.Tolerance:
			fit.In += pm.weights[i]
			continue
		case r > 0:
			fit.Above += pm.weights[i]
		default:
			fit.Below += pm.weights[i]
		}
		fit.Off += pm.weights[i]
		off = append(off, i)
	}
	slices.SortStableFunc(off, func(a, b int) int { return compareFloat(math.Abs(residuals[b]), math.Abs(residuals[a])) })
	for _, i := range off[:min(farthestShown, len(off))] {
		fit.Farthest = append(fit.Farthest, pm.marks[i])
	}
}

// robustPoly fits y = p(x) by weighted least squares, then refits on the markers within a
// shrinking band (4, 2, 1 tolerance) so a few far markers do not bend the curve.
func robustPoly(pm panelMarks, degree int, tol float64) ([]float64, bool) {
	keep := make([]bool, len(pm.marks))
	for i := range keep {
		keep[i] = true
	}
	var coef []float64
	for _, band := range []float64{4, 2, 1, 1} {
		var ok bool
		if coef, ok = polyLeastSquares(pm, keep, degree); !ok {
			return nil, false
		}
		for i, r := range polyResiduals(pm.marks, coef) {
			keep[i] = math.Abs(r) <= band*tol
		}
	}
	return coef, true
}

// polyLeastSquares solves the weighted normal equations of y = Σ c_k x^k over the kept markers.
func polyLeastSquares(pm panelMarks, keep []bool, degree int) ([]float64, bool) {
	size := degree + 1
	matrix := make([][]float64, size)
	for row := range matrix {
		matrix[row] = make([]float64, size+1)
	}
	count := 0
	for i, p := range pm.marks {
		if !keep[i] {
			continue
		}
		count++
		w := float64(pm.weights[i])
		powers := make([]float64, 2*size)
		powers[0] = 1
		for k := 1; k < len(powers); k++ {
			powers[k] = powers[k-1] * p[0]
		}
		for row := range size {
			for col := range size {
				matrix[row][col] += float64(w * powers[row+col])
			}
			matrix[row][size] += float64(w * powers[row] * p[1])
		}
	}
	if count <= degree {
		return nil, false
	}
	return solve(matrix)
}

// solve is Gaussian elimination with partial pivoting on an augmented matrix.
func solve(m [][]float64) ([]float64, bool) {
	size := len(m)
	for col := range size {
		pivot := col
		for row := col + 1; row < size; row++ {
			if math.Abs(m[row][col]) > math.Abs(m[pivot][col]) {
				pivot = row
			}
		}
		if math.Abs(m[pivot][col]) < 1e-12 {
			return nil, false
		}
		m[col], m[pivot] = m[pivot], m[col]
		for row := col + 1; row < size; row++ {
			factor := m[row][col] / m[col][col]
			for k := col; k <= size; k++ {
				m[row][k] -= float64(factor * m[col][k])
			}
		}
	}
	out := make([]float64, size)
	for row := size - 1; row >= 0; row-- {
		sum := m[row][size]
		for k := row + 1; k < size; k++ {
			sum -= float64(m[row][k] * out[k])
		}
		out[row] = sum / m[row][row]
	}
	return out, true
}

func polyAt(coef []float64, x float64) float64 {
	y := 0.0
	for k := range slices.Backward(coef) {
		y = float64(y*x) + coef[k]
	}
	return y
}

// polyResiduals are each marker's height above the curve (negative below).
func polyResiduals(marks []Point, coef []float64) []float64 {
	out := make([]float64, len(marks))
	for i, p := range marks {
		out[i] = p[1] - polyAt(coef, p[0])
	}
	return out
}

// robustCircle fits a circle algebraically (fitPanel takes it only when its radius is at most the
// markers' longer side: a far larger circle is a nearly straight arc, which says nothing) (x² + y² + Dx + Ey + F = 0)
// with the same shrinking band.
func robustCircle(pm panelMarks, tol float64) (Point, float64, bool) {
	keep := make([]bool, len(pm.marks))
	for i := range keep {
		keep[i] = true
	}
	var center Point
	var radius float64
	for _, band := range []float64{4, 2, 1, 1} {
		var ok bool
		if center, radius, ok = circleLeastSquares(pm, keep); !ok {
			return Point{}, 0, false
		}
		for i, r := range circleResiduals(pm.marks, center, radius) {
			keep[i] = math.Abs(r) <= band*tol
		}
	}
	return roundPoint(center), radius, radius > 2*tol
}

func circleLeastSquares(pm panelMarks, keep []bool) (Point, float64, bool) {
	matrix := [][]float64{make([]float64, 4), make([]float64, 4), make([]float64, 4)}
	count := 0
	for i, p := range pm.marks {
		if !keep[i] {
			continue
		}
		count++
		w := float64(pm.weights[i])
		row := []float64{p[0], p[1], 1}
		rhs := -(float64(p[0]*p[0]) + float64(p[1]*p[1]))
		for r := range 3 {
			for c := range 3 {
				matrix[r][c] += float64(w * row[r] * row[c])
			}
			matrix[r][3] += float64(w * row[r] * rhs)
		}
	}
	if count < 3 {
		return Point{}, 0, false
	}
	s, ok := solve(matrix)
	if !ok {
		return Point{}, 0, false
	}
	center := Point{-s[0] / 2, -s[1] / 2}
	square := float64(center[0]*center[0]) + float64(center[1]*center[1]) - s[2]
	if square <= 0 {
		return Point{}, 0, false
	}
	return center, math.Sqrt(square), true
}

// circleResiduals are each marker's distance outside the circle (negative inside).
func circleResiduals(marks []Point, center Point, radius float64) []float64 {
	out := make([]float64, len(marks))
	for i, p := range marks {
		out[i] = math.Hypot(p[0]-center[0], p[1]-center[1]) - radius
	}
	return out
}

// trend reads the curve left to right over the markers' x range (see zigzag).
func trend(coef []float64, box [4]float64, tol float64) (string, []Point) {
	samples := make([]Point, trendSamples+1)
	for i := range samples {
		x := box[0] + float64((box[2]-box[0])*float64(i)/trendSamples)
		samples[i] = Point{x, polyAt(coef, x)}
	}
	path := zigzag(samples, tol)
	return words(path, tol), path
}

// words names the stretches between a path's points, rising, falling or flat, merging repeats.
func words(path []Point, tol float64) string {
	var out []string
	for i := 1; i < len(path); i++ {
		if word := direction(path[i][1]-path[i-1][1], tol); len(out) == 0 || out[len(out)-1] != word {
			out = append(out, word)
		}
	}
	return strings.Join(out, " then ")
}

// zigzag is a left-to-right sequence's first point, its turning points and its end: a turn
// counts once the sequence has come back the tolerance from its extreme, so wiggles smaller than
// the tolerance and plateaus of equal values are not turns. The end is the last extreme, or the
// last point when the sequence never moved the tolerance.
func zigzag(sorted []Point, tol float64) []Point {
	path := []Point{roundPoint(sorted[0])}
	dir, extreme := 0, sorted[0]
	for _, p := range sorted[1:] {
		rise := p[1] - extreme[1]
		switch {
		case dir == 0 && math.Abs(rise) >= tol:
			dir, extreme = sign(rise), p
		case dir != 0 && float64(dir)*rise > 0:
			extreme = p
		case dir != 0 && float64(dir)*rise <= -tol:
			path = append(path, roundPoint(extreme))
			dir, extreme = -dir, p
		}
	}
	if dir == 0 {
		extreme = sorted[len(sorted)-1]
	}
	return append(path, roundPoint(extreme))
}

func sign(v float64) int {
	if v < 0 {
		return -1
	}
	return 1
}

func direction(dy, tol float64) string {
	switch {
	case dy >= tol:
		return "rising"
	case dy <= -tol:
		return "falling"
	}
	return "flat"
}

// fitLine is a fit's line in the text form.
func fitLine(f Fit) string {
	where := "outside every frame"
	if f.Panel != nil {
		where = "in panel " + boxText(f.Panel)
	}
	head := fmt.Sprintf("fit %s: %d markers", where, f.Markers)
	switch f.Curve {
	case "scattered":
		return fmt.Sprintf("%s over %s, not on one curve: no line, quadratic, cubic or circle holds %.0f%% of them within %s, and read left to right they turn more than %d times",
			head, boxText(f.Box), inShare*100, num(f.Tolerance), maxTurns)
	case "sequence":
		return fmt.Sprintf("%s; read left to right they follow one curve, %s, through %s (no line, quadratic, cubic or circle holds %.0f%% within %s)",
			head, f.Trend, points(f.Path), inShare*100, num(f.Tolerance))
	}
	var shape string
	sides := [2]string{"above", "below"}
	switch f.Curve {
	case "circle":
		shape, sides = fmt.Sprintf("a circle center %s radius %s", point(*f.Center), num(f.Radius)), [2]string{"outside", "inside"}
	default:
		shape = fmt.Sprintf("a %s %s, through %s", f.Curve, f.Trend, points(f.Path))
	}
	line := fmt.Sprintf("%s; %d within %s of %s", head, f.In, num(f.Tolerance), shape)
	if f.Off == 0 {
		return line + "; none off it"
	}
	return fmt.Sprintf("%s; %d off it: %d %s, %d %s; farthest %s", line, f.Off, f.Above, sides[0], f.Below, sides[1], points(f.Farthest))
}

func points(list []Point) string {
	texts := make([]string, len(list))
	for i, p := range list {
		texts[i] = point(p)
	}
	return strings.Join(texts, " ")
}

// clusters splits markers into groups whose members are within clusterGap of another member
// (single linkage on a grid of clusterGap cells).
func clusters(pm panelMarks) []panelMarks {
	parent := make([]int, len(pm.marks))
	for i := range parent {
		parent[i] = i
	}
	root := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	cells := map[[2]int][]int{}
	for i, p := range pm.marks {
		cell := [2]int{int(math.Floor(p[0] / clusterGap)), int(math.Floor(p[1] / clusterGap))}
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				linkNear(pm.marks, i, cells[[2]int{cell[0] + dx, cell[1] + dy}], parent, root)
			}
		}
		cells[cell] = append(cells[cell], i)
	}
	index := map[int]int{}
	var out []panelMarks
	for i, p := range pm.marks {
		at, ok := index[root(i)]
		if !ok {
			at = len(out)
			index[root(i)] = at
			out = append(out, panelMarks{})
		}
		out[at].marks = append(out[at].marks, p)
		out[at].weights = append(out[at].weights, pm.weights[i])
	}
	return out
}

func linkNear(marks []Point, i int, others []int, parent []int, root func(int) int) {
	for _, j := range others {
		if math.Hypot(marks[i][0]-marks[j][0], marks[i][1]-marks[j][1]) <= clusterGap {
			parent[root(i)] = root(j)
		}
	}
}
