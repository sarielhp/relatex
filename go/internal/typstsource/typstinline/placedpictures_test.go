package typstinline

import (
	"testing"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A row's pictures recorded on different lines stand at their printed heights; those on one line keep it.
func TestLevelRow(t *testing.T) {
	const pt = int64(65536)
	picture := func(id string, depth int64) *paperdoc.Span {
		return &paperdoc.Span{Type: "image", ID: &id, DepthSP: &depth}
	}
	places := map[string]htmlkit.Place{"turned": {Left: 0, Top: 10 * pt, Right: 30 * pt, Bottom: 60 * pt}, "high": {Left: 40 * pt, Top: 0, Right: 90 * pt, Bottom: 70 * pt}, "low": {Left: 40 * pt, Top: 0, Right: 90 * pt, Bottom: 60 * pt}}
	row := []*paperdoc.Span{picture("turned", 50*pt), picture("high", 0)}
	levelRow(row, []int{0, 1}, places)
	if *row[0].DepthSP != -10*pt || *row[1].DepthSP != 0 {
		t.Errorf("depths %d and %d", *row[0].DepthSP/pt, *row[1].DepthSP/pt)
	}
	line := []*paperdoc.Span{picture("turned", 2*pt), picture("low", 2*pt)}
	levelRow(line, []int{0, 1}, places)
	if *line[0].DepthSP != 2*pt {
		t.Errorf("a picture on the row's line was moved: %d", *line[0].DepthSP/pt)
	}
}
