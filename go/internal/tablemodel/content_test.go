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

func TestAreaFillRulePropagatesToRuleSegmentWithoutChangingDigest(t *testing.T) {
	grid := &Grid{
		SchemaVersion:     Version,
		RowCount:          1,
		ColumnCount:       1,
		HasRowCount:       true,
		HasColumnCount:    true,
		WidthSP:           int64(2_000_000),
		HasWidthSP:        true,
		ColumnWidthsSP:    []any{int64(2_000_000)},
		HasColumnWidthsSP: true,
		Cells: []*Cell{{
			ID: "c0-0", Row: 0, Column: 0, Rowspan: 1, Colspan: 1,
			RowValid: true, ColumnValid: true, RowspanValid: true, ColspanValid: true,
			ContentValid: true, SourceCell: int64(1), HasSourceCell: true,
			WidthSP: int64(2_000_000), HasWidthSP: true,
			HeightSP: int64(500_000), HasHeightSP: true,
			DepthSP: int64(200_000), HasDepthSP: true,
		}},
		NativeFragments: []*NativeFragment{{
			Page: int64(1),
			Rows: []*NativeRow{{
				Row: 0, RowValid: true,
				OriginSP: []any{int64(1_000_000), int64(10_000_000)}, OriginValid: true,
				Height: int64(500_000), Depth: int64(200_000),
				Cells: []NativeCellEntry{{Cell: int64(1), Left: int64(0)}},
			}},
			Rules: []*NativeRule{
				{RectSP: []any{int64(1_000_000), int64(10_000_000 - 13_107), int64(2_000_000), int64(26_214)}, RectValid: true},
				{
					RectSP: []any{int64(1_000_000), int64(10_100_000), int64(1_500_000), int64(400_000)}, RectValid: true,
					InRow: true, NativeLeader: true, Height: int64(400_000), Depth: int64(100_000), Color: "#ffff00",
				},
			},
		}},
	}
	table, err := NewTable(grid, nil)
	if err != nil {
		t.Fatal(err)
	}
	layout, err := NewLayout(table)
	if err != nil {
		t.Fatal(err)
	}
	segments := layout.RulesFor(grid.Cells[0])
	if len(segments) != 2 {
		t.Fatalf("got %d segments, want 2: %+v", len(segments), segments)
	}
	if segments[0].AreaFill {
		t.Errorf("border rule marked as area fill: %+v", segments[0])
	}
	if !segments[1].AreaFill {
		t.Errorf("area highlight rule not marked as area fill: %+v", segments[1])
	}
	if _, leaked := segments[1].BrowserRecord()["area_fill"]; leaked {
		t.Errorf("BrowserRecord leaked area_fill: %v", segments[1].BrowserRecord())
	}
}
