package htmlkit

import (
	"reflect"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestPanelSuffix(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"(a) Left circle", "(a): Left circle"},
		{"  (b)   Right box ", "(b): Right box"},
		{"a) one", "a): one"},
		{"A. two", "A.: two"},
		{"Left", ": Left"},
		{"A plot", ": A plot"},
		{"", ""},
		{"(a)", "(a)"},
		{"(c)", "(c)"},
		{"No.", ": No."},
		{"  (c) ", "(c)"},
	}
	for _, tc := range cases {
		if got := panelSuffix(tc.text); got != tc.want {
			t.Errorf("panelSuffix(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestPanelSubNames(t *testing.T) {
	left := "(a) Left circle"
	right := "Right"
	empty := ""
	nodes := map[string]*paperdoc.Node{
		"c1": {Content: []*paperdoc.Span{{Type: "text", Text: &left}}},
		"c2": {Content: []*paperdoc.Span{{Type: "text", Text: &right}}},
		"c3": {Content: []*paperdoc.Span{{Type: "text", Text: &empty}}},
	}
	float := &paperdoc.Node{
		Semantics: &paperdoc.Semantics{
			Panels: []paperdoc.PanelRef{
				{Sub: 1, Caption: "c1", Images: []string{"i1"}},
				{Sub: 2, Caption: "c2", Images: []string{"i2", "i3"}},
				{Sub: 3, Caption: "c3", Images: []string{"i4"}},
			},
		},
	}
	got := panelSubNames(float, nodes)
	want := map[string]string{
		"i1": "(a): Left circle",
		"i2": ": Right",
		"i3": ": Right",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("panelSubNames() = %v, want %v", got, want)
	}
	if got := panelSubNames(&paperdoc.Node{}, nodes); got != nil {
		t.Errorf("panelSubNames(nil Semantics) = %v, want nil", got)
	}
}

func TestPanelLabelOnly(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"(b) Grid:", "(b)"},
		{"(b)", "(b)"},
		{"b) Grid:", "b)"},
		{"Grid:", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := panelLabelOnly(tc.text); got != tc.want {
			t.Errorf("panelLabelOnly(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestPanelSubNamesMath(t *testing.T) {
	left := "(a) Left circle"
	grid := "(b) Grid: "
	labelOnly := "(c)"
	part := "(d) Part "
	mathID := "m1"
	nodes := map[string]*paperdoc.Node{
		"c1": {Content: []*paperdoc.Span{{Type: "text", Text: &left}}},
		"c2": {Content: []*paperdoc.Span{{Type: "text", Text: &grid}, {Type: "math", Node: &mathID}}},
		"c3": {Content: []*paperdoc.Span{{Type: "text", Text: &labelOnly}}},
		"c4": {Content: []*paperdoc.Span{{Type: "math", Node: &mathID}}},
		"c5": {Content: []*paperdoc.Span{{Type: "text", Text: &part}}, Children: []string{"c6"}},
		"c6": {Content: []*paperdoc.Span{{Type: "math", Node: &mathID}}},
	}
	float := &paperdoc.Node{
		Semantics: &paperdoc.Semantics{
			Panels: []paperdoc.PanelRef{
				{Sub: 1, Caption: "c1", Images: []string{"i1"}},
				{Sub: 2, Caption: "c2", Images: []string{"i2"}},
				{Sub: 3, Caption: "c3", Images: []string{"i3"}},
				{Sub: 4, Caption: "c4", Images: []string{"i4"}},
				{Sub: 5, Caption: "c5", Images: []string{"i5"}},
			},
		},
	}
	got := panelSubNames(float, nodes)
	want := map[string]string{
		"i1": "(a): Left circle",
		"i2": "(b)",
		"i3": "(c)",
		"i5": "(d)",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("panelSubNames() = %v, want %v", got, want)
	}
}
