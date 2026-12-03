package figscan

import (
	"math"
	"testing"
)

// marksOf builds a panel's markers, each drawn once.
func marksOf(points []Point) panelMarks {
	weights := make([]int, len(points))
	for i := range weights {
		weights[i] = 1
	}
	return panelMarks{marks: points, weights: weights}
}

// checkCounts: the markers in the fit and off it add up to all markers, and off splits into its two sides.
func checkCounts(t *testing.T, fit Fit) {
	t.Helper()
	if fit.In+fit.Off != fit.Markers || fit.Above+fit.Below != fit.Off {
		t.Fatalf("counts do not add up: %+v", fit)
	}
}

// TestFitLineWithOutliers: 40 markers on a rising line and 4 far off it: the line holds, the 4
// are counted off it on their sides, and the far markers do not bend the fit.
func TestFitLineWithOutliers(t *testing.T) {
	var points []Point
	for i := range 40 {
		x := 10 + float64(i)*2
		points = append(points, Point{x, 20 + 0.5*x + 0.3*math.Sin(float64(i))})
	}
	points = append(points, Point{30, 60}, Point{50, 70}, Point{70, 10}, Point{60, 80})
	fit, ok := fitPanel(marksOf(points))
	if !ok || fit.Curve != "line" || fit.Trend != "rising" {
		t.Fatalf("fit %+v", fit)
	}
	checkCounts(t, fit)
	if fit.Off != 4 || fit.Above != 3 || fit.Below != 1 || len(fit.Farthest) != farthestShown {
		t.Fatalf("off %d above %d below %d farthest %v", fit.Off, fit.Above, fit.Below, fit.Farthest)
	}
}

// TestFitQuadraticTurn: markers on a parabola open downward read as a quadratic rising then falling.
func TestFitQuadraticTurn(t *testing.T) {
	var points []Point
	for i := range 30 {
		x := float64(i) * 3
		points = append(points, Point{x, 60 - 0.05*(x-45)*(x-45)})
	}
	fit, _ := fitPanel(marksOf(points))
	if fit.Curve != "quadratic" || fit.Trend != "rising then falling" || len(fit.Path) != 3 {
		t.Fatalf("fit %+v", fit)
	}
	checkCounts(t, fit)
}

// TestFitCircle: markers around a circle (no polynomial holds) fit a circle with its centre and radius.
func TestFitCircle(t *testing.T) {
	var points []Point
	for i := range 36 {
		angle := float64(i) * math.Pi / 18
		points = append(points, Point{50 + 20*math.Cos(angle), 40 + 20*math.Sin(angle)})
	}
	fit, _ := fitPanel(marksOf(points))
	if fit.Curve != "circle" || *fit.Center != (Point{50, 40}) || fit.Radius != 20 {
		t.Fatalf("fit %+v", fit)
	}
	checkCounts(t, fit)
}

// TestFitSequence: a wave no cubic follows still reads left to right as one curve with its turns.
func TestFitSequence(t *testing.T) {
	var points []Point
	for i := range 120 {
		x := float64(i) * 0.8
		points = append(points, Point{x, 30 + 20*math.Sin(x/96*4*math.Pi)})
	}
	fit, _ := fitPanel(marksOf(points))
	if fit.Curve != "sequence" || fit.Trend != "rising then falling then rising then falling then rising" {
		t.Fatalf("fit %+v", fit)
	}
}

// TestFitScattered: markers spread with no curve are reported scattered with their extent.
func TestFitScattered(t *testing.T) {
	var points []Point
	for i := range 60 {
		points = append(points, Point{float64(i*37%97) + 1, float64(i*53%89) + 1})
	}
	fit, _ := fitPanel(marksOf(points))
	if fit.Curve != "scattered" || fit.Box == nil {
		t.Fatalf("fit %+v", fit)
	}
}

// TestFitTooFew: fewer than minFit markers get no fit; copies count toward it.
func TestFitTooFew(t *testing.T) {
	points := []Point{{1, 1}, {2, 2}, {3, 3}, {4, 4}}
	if _, ok := fitPanel(marksOf(points)); ok {
		t.Fatal("4 markers fitted")
	}
	pm := marksOf(points)
	pm.weights = []int{2, 2, 2, 2}
	if fit, ok := fitPanel(pm); !ok || fit.Markers != 8 || fit.In != 8 {
		t.Fatalf("8 copies: %+v %v", fit, ok)
	}
}

// TestByPanel: markers split by the smallest frame holding them (a marker on the frame's edge
// belongs to it); the rest split into clusters apart by more than clusterGap.
func TestByPanel(t *testing.T) {
	frames := [][4]float64{{0, 0, 40, 40}, {50, 0, 90, 40}, {0, 0, 100, 100}}
	marks := []Point{{10, 10}, {39.5, 41}, {60, 10}, {20, 70}, {22, 72}, {80, 90}}
	panels := byPanel(marks, []int{1, 1, 1, 1, 1, 1}, frames)
	got := map[[4]float64]int{}
	for _, pm := range panels {
		if pm.panel == nil {
			t.Fatalf("markers outside every frame: %v", pm.marks)
		}
		got[*pm.panel] = len(pm.marks)
	}
	want := map[[4]float64]int{frames[0]: 2, frames[1]: 1, frames[2]: 3}
	for frame, count := range want {
		if got[frame] != count {
			t.Fatalf("frame %v: %d markers, want %d (all %v)", frame, got[frame], count, got)
		}
	}
	outside := byPanel([]Point{{5, 5}, {9, 9}, {60, 60}}, []int{1, 1, 1}, nil)
	if len(outside) != 2 || len(outside[0].marks) != 2 {
		t.Fatalf("clusters %+v", outside)
	}
}

// TestFitTwoColumns: two lines of dots stacked above each other (a cube's dotted edges) are not one
// curve read left to right: the reading's stretches are too narrow, so the markers are scattered.
func TestFitTwoColumns(t *testing.T) {
	var points []Point
	for i := range 20 {
		points = append(points, Point{40 + float64(i)*0.3, 10 + float64(i)*2}, Point{40.1 + float64(i)*0.3, 80 - float64(i)*2})
	}
	if fit, _ := fitPanel(marksOf(points)); fit.Curve != "scattered" {
		t.Fatalf("fit %+v", fit)
	}
}
