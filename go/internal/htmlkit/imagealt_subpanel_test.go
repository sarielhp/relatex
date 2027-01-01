package htmlkit

import "testing"

func TestPanelAltSpanSub(t *testing.T) {
	tests := []struct {
		label   string
		panel   Panel
		english bool
		want    string
	}{
		{"Figure 1", Panel{Index: 1, Count: 2, Sub: "(a): Left circle"}, true, "Figure 1(a): Left circle"},
		{"Figure 1", Panel{Sub: ": Left"}, true, "Figure 1: Left"},
		{"Abbildung 3", Panel{Index: 2, Count: 3, Sub: "(b): Rechts"}, false, "Abbildung 3(b): Rechts"},
		{"", Panel{Sub: "(a): x"}, true, "Undescribed image"},
		{"Figure 1", Panel{Index: 2, Count: 3}, true, "Figure 1, panel 2 of 3"},
	}
	for _, tt := range tests {
		if got := PanelAltSpan(tt.label, tt.panel, tt.english); got != tt.want {
			t.Errorf("PanelAltSpan(%q, %+v, %t) = %q, want %q", tt.label, tt.panel, tt.english, got, tt.want)
		}
	}
}
