package figscan

import "testing"

func runOf(points []Point) *Node {
	var members []*Node
	for _, p := range points {
		members = append(members, &Node{Kind: KindMark, Point: &p})
	}
	return collapsed(members)
}

func label(text string, x, y float64) *Node {
	return &Node{Kind: KindText, Text: text, Point: &Point{x, y}}
}

// TestSplitLegend: markers just left of a column of worded labels are legend swatches, counted
// apart; a marker beside a lone label, or left of a column of numbers (tick labels), stays data.
func TestSplitLegend(t *testing.T) {
	run := runOf([]Point{{10, 10}, {20, 20}, {30, 30}, {65.4, 17.8}, {66.9, 17.9}, {68.4, 17.6}, {40, 50.2}, {60, 70}})
	texts := []*Node{label("Transit", 70.7, 20.9), label("Microlensing", 70.7, 17.7),
		label("annotated", 43, 50), label("0.5", 63, 70), label("1.0", 63, 75)}
	splitLegend([]*Node{run}, texts)
	if run.Count != 5 || run.Legend != 3 || len(run.marks) != 5 {
		t.Fatalf("count %d legend %d marks %v", run.Count, run.Legend, run.marks)
	}
	if run.Box[2] != 60 {
		t.Fatalf("box %v still holds the swatches", *run.Box)
	}
}

// TestDropOutside: a marker drawn outside the figure's box is clipped away and not counted.
func TestDropOutside(t *testing.T) {
	run := runOf([]Point{{10, 10}, {20, 20}, {-324.3, 40}, {30, 30}})
	dropOutside([]*Node{run}, [2]float64{100, 62})
	if run.Count != 3 || run.Box[0] != 10 {
		t.Fatalf("count %d box %v", run.Count, *run.Box)
	}
}

// TestUniformCopies: when every mark is drawn twice, the run counts places and says so; when only
// some coincide (scatter data), every mark counts.
func TestUniformCopies(t *testing.T) {
	twice := []*Node{
		{Kind: KindMark, Point: &Point{1, 1}, Repeats: 2}, {Kind: KindMark, Point: &Point{2, 2}, Repeats: 2},
		{Kind: KindMark, Point: &Point{3, 3}, Repeats: 2},
	}
	if run := collapsed(twice); run.Count != 3 || run.Copies != 2 || run.Positions != 0 {
		t.Fatalf("uniform: count %d copies %d positions %d", run.Count, run.Copies, run.Positions)
	}
	twice[0].Repeats = 1
	if run := collapsed(twice); run.Count != 5 || run.Copies != 0 || run.Positions != 3 {
		t.Fatalf("mixed: count %d copies %d positions %d", run.Count, run.Copies, run.Positions)
	}
}
