package tablemodel

import "testing"

// A colortbl cell fill is an area leader of running height and depth (as tall as its row); a soul
// \hl highlight is an area leader of fixed height and depth behind a word, so it stays rule paint.
func TestCellFillIsAnAreaLeaderOfRunningHeight(t *testing.T) {
	call := &NativeRule{InRow: true, NativeLeader: true, RectSP: []any{int64(0), int64(0), int64(6_000_000), int64(870_000)},
		Height: int64(runningDimension), Depth: int64(runningDimension)}
	highlight := &NativeRule{InRow: true, NativeLeader: true, RectSP: []any{int64(0), int64(0), int64(1_500_000), int64(464_485)},
		Height: int64(464_485), Depth: int64(199_065)}
	border := &NativeRule{InRow: false, NativeLeader: true, RectSP: []any{int64(0), int64(0), int64(6_000_000), int64(26_214)},
		Height: int64(runningDimension), Depth: int64(runningDimension)}

	if fill, err := CellFillRule(call); err != nil || !fill {
		t.Fatalf("cell fill: %v, %v", fill, err)
	}
	if fill, err := CellFillRule(highlight); err != nil || fill {
		t.Fatalf("soul highlight: %v, %v", fill, err)
	}
	if fill, err := CellFillRule(border); err != nil || fill {
		t.Fatalf("border: %v, %v", fill, err)
	}
	if fill, err := AreaFillRule(highlight); err != nil || !fill {
		t.Fatalf("highlight is still an area: %v, %v", fill, err)
	}
}
