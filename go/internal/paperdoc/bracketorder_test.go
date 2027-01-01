package paperdoc

import (
	"slices"
	"testing"
)

func TestReversedBrackets(t *testing.T) {
	for text, want := range map[string]bool{
		"שלום עולם )123(.":                               true,
		"שלום )א( עולם ]ב[":                              true,
		"שלום עולם (123).":                               false,
		"א) טקסט (הערה) ועוד":                            false,
		"א) טקסט":                                        false,
		"a half-open interval ]0,1[":                     false,
		"plain )123( text":                               false,
		"The phrase שלום )123( appears here (see note).": true,
		"The phrase שלום (123) appears here (see note).": false,
		"(a) שלום (b)":                                   false,
		"(a) שלום )ב( (b)":                               true,
		"שלום )abc( עולם [1]":                            true,
		"1) שלום 2) עולם":                                false,
		"مرحبا )١٢٣(":                                    true,
	} {
		if got := reversedBrackets(text); got != want {
			t.Errorf("reversedBrackets(%q) = %v, want %v", text, got, want)
		}
	}
}

// The cells of a table are texts of their own.
func TestSeparateTexts(t *testing.T) {
	text := func(words string) []*Span { return []*Span{{Type: "text", Text: &words}} }
	grid := &Grid{Cells: []*Cell{{Content: text("mass (kg)")}, {Content: text("שלום )123(")}}}
	content := append(text("Table "), &Span{Type: "table_grid", Grid: grid}, text("1")[0])
	if got, want := separateTexts(content, nil), []string{"mass (kg)", "שלום )123(", "Table 1"}; !slices.Equal(got, want) {
		t.Errorf("texts = %q, want %q", got, want)
	}
}
