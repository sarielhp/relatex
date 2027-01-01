package panels

import (
	"reflect"
	"testing"

	"github.com/sarielhp/relatex/internal/htmlkit"
)

func TestCleanRow(t *testing.T) {
	left, right := htmlkit.Place{Right: 100, Bottom: 80}, htmlkit.Place{Left: 110, Right: 210, Bottom: 60}
	below := htmlkit.Place{Top: 70, Right: 100, Bottom: 150}
	for _, test := range []struct {
		name   string
		places []htmlkit.Place
		want   bool
	}{
		{"side by side", []htmlkit.Place{left, right}, true},
		{"one over the other, drawn together a little", []htmlkit.Place{left, below}, false},
		{"one high picture beside two", []htmlkit.Place{{Right: 100, Bottom: 200}, right, {Left: 110, Top: 70, Right: 210, Bottom: 150}}, false},
	} {
		row := make([]int, len(test.places))
		for index := range row {
			row[index] = index
		}
		if got := cleanRow(row, test.places); got != test.want {
			t.Errorf("%s: %v, want %v", test.name, got, test.want)
		}
	}
}

func TestInRows(t *testing.T) {
	got := inRows([]string{"a", "b", "c", "d"}, [][]int{{0, 2}, {1, 3}})
	if want := [][]string{{"a", "c"}, {"b", "d"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("two columns of two pictures are %v, want %v", got, want)
	}
}
