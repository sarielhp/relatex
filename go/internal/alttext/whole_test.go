package alttext

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/figdesc"
)

func TestPrintedBoxOfAWholeFigure(t *testing.T) {
	const bp = 65781.76
	at := func(value float64) int64 { return int64(value * bp) }
	document := func(width float64) map[string]any {
		return map[string]any{"nodes": map[string]any{"f": map[string]any{"semantics": map[string]any{
			"places_at": map[string]any{"page": int64(4), "x_sp": at(100), "y_sp": at(20)},
			"places": []any{
				map[string]any{"x_sp": at(0), "y_sp": at(0), "width_sp": at(50), "height_sp": at(40)},
				map[string]any{"x_sp": at(width - 50), "y_sp": at(60), "width_sp": at(50), "height_sp": at(40)},
			},
		}}}}
	}
	figure := &figdesc.Figure{Floats: []string{"f"}}
	for width, want := range map[float64][4]float64{200: {72, 0, 328, 148}, 400: {40, 0, 560, 148}} {
		page, box, ok := printedBox(document(width), figure)
		if !ok || page != 4 {
			t.Fatalf("page %d, found %v", page, ok)
		}
		for index, value := range want {
			if diff := box[index] - value; diff < -0.1 || diff > 0.1 {
				t.Errorf("width %v: box %v, want %v", width, box, want)
				break
			}
		}
	}
	if _, _, ok := printedBox(map[string]any{}, figure); ok {
		t.Error("a figure without a printed place has a box")
	}
}

func TestProductPDF(t *testing.T) {
	directory := t.TempDir()
	write := func(name string) {
		if err := os.WriteFile(filepath.Join(directory, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("paper.pdf")
	write("paper-tagged.pdf")
	if found := productPDF(directory); filepath.Base(found) != "paper.pdf" {
		t.Errorf("found %q", found)
	}
	write("other.pdf")
	if found := productPDF(directory); found != "" {
		t.Errorf("two PDFs: found %q", found)
	}
}
